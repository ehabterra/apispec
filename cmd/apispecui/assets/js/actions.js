// actions.js — app-level actions and the browse-dialog controller.
// Lives in its own module so both app.js (shell) and config.js can
// trigger them without an import cycle.
import { getState, setState, setConfig, setStatus } from "/assets/js/store.js";
import { api, getJSON } from "/assets/js/api.js";

/* ---- browse dialog controller -------------------------------------- */

let browse = { open: false, mode: "project", title: "Open project", onPick: () => {} };

export function getBrowse() {
  return browse;
}
export function openBrowse(opts) {
  browse = {
    open: true,
    mode: "project",
    title: "Open project",
    onPick: () => {},
    start: getState().project || "",
    ...opts,
  };
  setState({});
}
export function closeBrowse() {
  browse = { ...browse, open: false };
  setState({});
}

/* ---- config <-> store mapping -------------------------------------- */

// Map the shared config sections (same camelCase keys in /api/detect,
// /api/load-config and /api/generate) into state.config.
function applyConfigSections(o) {
  if (!o) return;
  const c = getState().config;
  setConfig({
    info: o.info || c.info,
    servers: o.servers || [],
    security: o.security || [],
    securitySchemes: o.securitySchemes || {},
    securityMappings: o.securityMappings || [],
    tags: o.tags || [],
    externalDocs: o.externalDocs || null,
    defaults: o.defaults || {},
    typeMapping: o.typeMapping || [],
    externalTypes: o.externalTypes || [],
    include: o.include || {},
    exclude: o.exclude || {},
    overrides: o.overrides || [],
    // Option-style settings take what the incoming config STATES and keep the
    // rest: a project's apispec.yaml usually has no naming or schema block,
    // and replacing wholesale wiped a choice made just before "Use it" — the
    // run then came out fully qualified with nothing on screen saying why.
    // Same rule as the CLI, where --schema-names short plus a config with no
    // naming block gives short names.
    naming: { ...(c.naming || {}), ...(o.naming || {}) },
    hosts: o.hosts || [],
    excludeTypeComments: o.excludeTypeComments || c.excludeTypeComments || false,
    schema: { ...(c.schema || {}), ...(o.schema || {}) },
  });
  // A new config context invalidates middleware detected for the previous one.
  setState({ unresolvedSecurity: [] });
}

export function applyDetect(d) {
  if (!d) return;
  setState({
    project: d.inputDir || d.moduleRoot || getState().project,
    moduleRoot: d.moduleRoot || "",
    modulePath: d.modulePath || "",
    framework: d.detectedFramework || getState().framework,
    supportedFrameworks: d.supportedFrameworks || getState().supportedFrameworks,
    trackerDefaults: d.trackerDefaults || getState().trackerDefaults,
    strictCategories: d.strictCategories || getState().strictCategories,
    openapiVersion: d.openapiVersion || getState().openapiVersion,
    frameworkConfig: d.frameworkConfig || null,
    detected: d,
    suggestedConfigPath: d.suggestedConfigPath || "",
    ready: true,
  });
  applyConfigSections(d);
}

export async function detectInitial() {
  try {
    const [detected, health] = await Promise.all([api.detect(), api.health()]);
    applyDetect(detected);
    if (health && health.version)
      setState({
        apispecVersion: health.version,
        apispecCommit: health.commit || "",
        apispecBuildTime: health.buildTime || "",
      });
    // Reconnect to whatever the server already has: a run still in flight, or
    // the last completed spec/result. A refresh shouldn't lose progress.
    await restoreFromServer();
    if (!getState().generating) {
      setStatus(getState().hasSpec ? "restored last generation" : "ready", "ok");
    }
  } catch (e) {
    setStatus(e.message, "err");
    setState({ ready: true });
  }
}

// applyStatusResult restores the last completed generation's result into the
// store (so the spec viewer / insight / banners come back after a refresh).
function applyStatusResult(st) {
  // The engine's own limits, so a blank field can say what it defaults to.
  if (st && st.trackerDefaults) setState({ trackerDefaults: st.trackerDefaults });
  const r = st && st.result;
  if (r && r.ok) {
    setState({
      hasSpec: true,
      lastPaths: r.pathCount || 0,
      skipped: r.skippedPackages || [],
      unresolvedSecurity: r.unresolvedSecurity || [],
      truncated: !!r.truncated,
      nodeLimit: r.nodeLimit || 0,
      strictFindings: r.strictFindings || [],
      strictFailed: !!r.strictFailed,
      lastGenTick: Date.now(),
    });
  } else if (st && st.hasSpec) {
    setState({ hasSpec: true, lastGenTick: Date.now() });
  }
}

// restoreFromServer pulls the server-side generation state and reattaches the
// UI to it: restores the last result, and resumes live tracking if a run is
// still in flight (the engine keeps running across a page refresh).
export async function restoreFromServer() {
  let st;
  try {
    st = await api.status();
  } catch {
    return;
  }
  if (!st) return;
  applyStatusResult(st);
  if (st.running) attachRun(); // fire-and-forget; updates state as it polls
}

// attachRun resumes live progress tracking for a generation already running on
// the server (e.g. after a refresh), then restores its result when it finishes.
async function attachRun() {
  if (getState().generating) return; // already tracking
  const myRun = ++activeRun;
  setState({ generating: true, genPhase: "reconnecting…", genElapsed: 0, genBlocked: false });
  setStatus("reconnecting to a running generation…", "warn");
  const start = Date.now();
  const tick = setInterval(() => {
    if (myRun !== activeRun) return;
    setState({ genElapsed: Date.now() - start });
  }, 200);
  try {
    // Don't let a flaky progress endpoint strand the UI in "reconnecting…":
    // on each progress failure fall back to /api/status, and give up after a
    // few consecutive failures so the finally clause can clear the run.
    let progressErrors = 0;
    await new Promise((resolve) => {
      const poll = setInterval(async () => {
        // Superseded (e.g. a Force restart took over) — stop tracking.
        if (myRun !== activeRun) {
          clearInterval(poll);
          resolve();
          return;
        }
        let p;
        try {
          p = await api.progress();
        } catch {
          progressErrors += 1;
          try {
            const st = await api.status();
            progressErrors = 0;
            if (!st || !st.running) {
              clearInterval(poll);
              resolve();
            }
          } catch {
            if (progressErrors >= 3) {
              clearInterval(poll);
              resolve();
            }
          }
          return;
        }
        progressErrors = 0;
        if (myRun !== activeRun || !p) return;
        if (p.phase) setState({ genPhase: p.phase });
        setState({ genStuckStopping: !!p.stopping && (p.stoppingMs || 0) > STUCK_STOP_MS });
        if (!p.inFlight) {
          clearInterval(poll);
          resolve();
        }
      }, 600);
    });
    if (myRun !== activeRun) return; // a newer run owns the state now
    let st;
    try {
      st = await api.status();
    } catch {
      st = null;
    }
    if (myRun !== activeRun) return;
    if (st) {
      applyStatusResult(st);
      const r = st.result;
      if (r && r.ok) setStatus(`generated ${r.pathCount || 0} paths`, "ok");
      else if (st.lastError) setStatus("generation failed: " + st.lastError, "err");
      else setStatus("generation stopped", "warn");
    }
  } finally {
    clearInterval(tick);
    if (myRun === activeRun) setState({ generating: false, genPhase: "", genElapsed: 0 });
  }
}

// Open the project picker wired to pickProject. (openBrowse alone
// defaults onPick to a no-op, so callers must use this for project mode.)
export function openProject() {
  openBrowse({ mode: "project", title: "Open project", onPick: pickProject });
}

export async function pickProject(dir) {
  closeBrowse();
  if (!dir) return;
  // A config load still pending belongs to the previous project; drop it so it
  // cannot overwrite the settings the new project is about to apply.
  cancelConfigLoad();
  setStatus("loading project…");
  try {
    applyDetect(await api.project(dir));
    // The server drops the previous project's spec on switch; clear the UI's
    // copy too, then reconnect in case the new project already has output.
    setState({ hasSpec: false, lastPaths: 0, skipped: [] });
    await restoreFromServer();
    if (!getState().generating) setStatus("project loaded", "ok");
  } catch (e) {
    setStatus(e.message, "err");
  }
}

/* ---- generate ------------------------------------------------------- */

function fullGenerateRequest() {
  const s = getState();
  const c = s.config;
  return {
    framework: s.framework,
    dir: s.project,
    openAPIVersion: s.openapiVersion,
    info: c.info,
    servers: c.servers,
    security: c.security,
    securitySchemes: c.securitySchemes,
    securityMappings: c.securityMappings,
    tags: c.tags,
    externalDocs: c.externalDocs,
    defaults: c.defaults,
    typeMapping: c.typeMapping,
    externalTypes: c.externalTypes,
    include: c.include,
    exclude: c.exclude,
    overrides: c.overrides,
    naming: c.naming,
    hosts: c.hosts,
    excludeTypeComments: c.excludeTypeComments,
    schema: c.schema,
    strict: s.strict || [],
    analysis: s.analysis || {},
    frameworkConfig: s.frameworkConfig || undefined,
    limits: s.limits || {},
  };
}

// THRESHOLD after which a pending Stop the engine hasn't honoured escalates to
// offering a Force restart in the UI.
const STUCK_STOP_MS = 4000;

// activeRun tags the currently-tracked generation on the client. A new run
// (including a Force restart) bumps it; older trackers (generate/attachRun) see
// the mismatch and bow out without clobbering the newer run's state. This is
// what lets Force supersede an attached, stuck-stopping run cleanly.
let activeRun = 0;

export async function generate(opts = {}) {
  // A config load that has read its file but still waits for the framework
  // preset is part of the configuration Generate must use. Wait for it so a
  // run cannot publish the old security sections while the load commits.
  if (pendingConfigLoad) await pendingConfigLoad;
  const s = getState();
  if (s.configLoading) return;
  const force = !!opts.force;
  // Force bypasses the in-progress guard so it can supersede a run that's
  // already being tracked (e.g. a stuck-stopping attached run).
  if (!s.project || (s.generating && !force)) return;
  const myRun = ++activeRun;
  const start = Date.now();
  setState({ generating: true, genPhase: "starting…", genElapsed: 0, unresolvedSecurity: [], genBlocked: false, genStuckStopping: false });
  setStatus(force ? "force-restarting…" : "generating…");
  // Live elapsed ticker — reassures the run is alive and makes a stall obvious
  // (a counter climbing on one phase reads as "stuck" where a static label hides it).
  const tick = setInterval(() => {
    if (myRun !== activeRun) return;
    setState({ genElapsed: Date.now() - start });
  }, 200);
  const poll = setInterval(async () => {
    if (myRun !== activeRun) {
      clearInterval(poll);
      return;
    }
    try {
      const p = await api.progress();
      if (myRun !== activeRun) return;
      if (p && p.phase) setState({ genPhase: p.phase });
      // A Stop the engine hasn't acted on yet — let the UI escalate to Force.
      if (p) setState({ genStuckStopping: !!p.stopping && (p.stoppingMs || 0) > STUCK_STOP_MS });
    } catch {
      /* ignore */
    }
  }, 600);
  try {
    const res = await api.generate(fullGenerateRequest(), { force });
    if (myRun !== activeRun) return; // superseded by a newer run — drop this result
    if (res && res.cancelled) {
      setStatus(`generation stopped · ${fmtDur(Date.now() - start)}`, "warn");
    } else {
      const skipped = res.skippedPackages || [];
      const took = fmtDur(Date.now() - start);
      setState({
        hasSpec: true,
        lastPaths: res.pathCount || 0,
        lastGenTick: Date.now(),
        mode: "start",
        specView: "swagger",
        skipped,
        unresolvedSecurity: res.unresolvedSecurity || [],
        truncated: !!res.truncated,
        nothingMatched: !!res.nothingMatched,
        nodeLimit: res.nodeLimit || 0,
        strictFindings: res.strictFindings || [],
        strictFailed: !!res.strictFailed,
        genBlocked: false,
      });
      // The strict verdict rides along with whichever status leads, so a gated
      // run never reads like an ungated one — including when a truncation or
      // skipped-package warning takes the headline.
      const gated = res.strictGated || [];
      const strictNote = gated.length ? ` · strict check passed (${gated.join(", ")})` : "";
      if (res.strictFailed) {
        // Name each gated category with its own count: the counts are in
        // different units (middleware, registrations, packages), so one sum
        // would read as a number of something that does not exist.
        const failing = (res.strictFindings || [])
          .filter((f) => gated.includes(f.category))
          .map((f) => `${f.category} (${f.count})`)
          .join(", ");
        setStatus(`generated ${res.pathCount || 0} paths · strict check failed: ${failing} · ${took}`, "err");
      } else if (res.nothingMatched) {
        setStatus(
          `generated 0 paths · no route registration matched — the router may be unsupported, wired in a style no pattern covers, or excluded by the package filters${strictNote} · ${took}`,
          "warn",
        );
      } else if (res.truncated) {
        setStatus(`generated ${res.pathCount || 0} paths · expansion hit the ${res.nodeLimit}-node limit, so routes are missing${strictNote} · ${took}`, "warn");
      } else if (skipped.length) {
        setStatus(`generated ${res.pathCount || 0} paths · ${skipped.length} package(s) skipped${strictNote} · ${took}`, "warn");
      } else if (gated.length) {
        setStatus(`generated ${res.pathCount || 0} paths${strictNote} · ${took}`, "ok");
      } else {
        setStatus(`generated ${res.pathCount || 0} paths in ${took}`, "ok");
      }
    }
  } catch (e) {
    if (myRun !== activeRun) return;
    // A rerun attempted while a prior run is in flight (or a stopped run is
    // still winding down) returns 409 with {error, stopping, canForce}. Show a
    // friendly message and flag genBlocked so the UI offers a Force restart —
    // instead of dumping the raw JSON body the user used to see.
    const info = parseErrBody(e.message);
    if (info && info.canForce) {
      setState({ genBlocked: true });
      setStatus(
        info.stopping
          ? "the previous run is still stopping — use Force restart to start now"
          : "a generation is already running — use Force restart to replace it",
        "warn",
      );
    } else {
      setStatus("generation failed: " + ((info && info.error) || e.message), "err");
    }
  } finally {
    clearInterval(tick);
    clearInterval(poll);
    if (myRun === activeRun) setState({ generating: false, genPhase: "", genElapsed: 0 });
  }
}

// forceGenerate supersedes an in-flight or stuck-stopping run and starts fresh.
export function forceGenerate() {
  return generate({ force: true });
}

// parseErrBody best-effort parses a thrown error message that may be a JSON
// error body ({error, stopping, canForce}). Returns null when it isn't JSON.
function parseErrBody(msg) {
  if (!msg || typeof msg !== "string") return null;
  const t = msg.trim();
  if (t[0] !== "{") return null;
  try {
    return JSON.parse(t);
  } catch {
    return null;
  }
}

// fmtDur renders an elapsed millisecond span compactly: seconds with one
// decimal under a minute (e.g. "3.2s"), m:ss beyond (e.g. "1:23"). Empty for
// zero/negative so the live counter doesn't flash "0.0s" before the first tick.
export function fmtDur(ms) {
  if (!ms || ms < 0) return "";
  if (ms < 60000) return (ms / 1000).toFixed(1) + "s";
  const sec = Math.round(ms / 1000);
  return Math.floor(sec / 60) + ":" + String(sec % 60).padStart(2, "0");
}

// stopGenerate cancels the in-flight generation. The generate() call
// then resolves with {cancelled:true} and clears the generating flag, so
// the user can immediately rerun.
export async function stopGenerate() {
  setStatus("stopping…", "warn");
  try {
    await fetch("/api/generate/cancel", { method: "POST" });
  } catch (e) {
    setStatus("stop failed: " + e.message, "err");
  }
}

export function openCallGraph() {
  window.open("/diagram", "_blank", "noopener");
}

// Reload the detection patterns to the selected framework's defaults
// (handy after editing, to revert).
export async function resetFrameworkDefaults() {
  const fw = getState().framework || "net/http";
  setStatus("loading " + fw + " defaults…");
  try {
    const d = await getJSON("/api/default-framework?framework=" + encodeURIComponent(fw));
    setState({ frameworkConfig: d.frameworkConfig || null });
    setStatus("loaded " + fw + " detection defaults", "ok");
  } catch (e) {
    setStatus(e.message, "err");
  }
}

/* ---- config file: load / save -------------------------------------- */

export function openLoadConfig() {
  openBrowse({
    mode: "open-file",
    title: "Load config file",
    onPick: loadConfigFile,
  });
}

export function openSaveConfig() {
  openBrowse({
    mode: "save-file",
    title: "Save config as",
    onPick: saveConfigFile,
  });
}

// A loaded config normally omits credentialReads unless the user wrote that
// block. The server replaces the whole credentialReads block when the editor
// submits one, so keep the framework preset's lists as the base; lists the
// file states (including an explicit empty one) still win. Without this,
// editing nameRegexes on a loaded config sends a block with only nameRegexes
// and drops the preset accessors, named reads and refusal statuses.
// Callers pass the selected framework's defaults fetched from the server, not
// the editable frameworkConfig state: an earlier edit or a framework change
// must not leak into the loaded file.
function withCredentialReadsPreset(framework, preset) {
  const defaults = (preset && preset.credentialReads) || {};
  if (!preset || !preset.credentialReads) return framework;
  const loaded = framework.credentialReads || {};
  return {
    ...framework,
    credentialReads: { ...defaults, ...loaded },
  };
}

// Each config load gets a sequence number so a slower earlier load cannot
// overwrite the result of a newer one that already committed.
let configLoadSeq = 0;
// A load settles when its file read and preset lookup finish (or fail); a
// Generate started meanwhile waits for it instead of using the older config.
let pendingConfigLoad = null;

// cancelConfigLoad discards any config load still in flight (its result is
// ignored when it arrives) and releases the editors it locked.
function cancelConfigLoad() {
  configLoadSeq++;
  pendingConfigLoad = null;
  setState({ configLoading: false });
}

// getJSONWithTimeout bounds a preset lookup and other load requests, so a
// pending request can always be recovered from.
async function getJSONWithTimeout(url, ms) {
  if (typeof AbortController === "undefined") return getJSON(url);
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), ms);
  try {
    const r = await fetch(url, { signal: ctl.signal });
    if (!r.ok) throw new Error((await r.text()) || r.status);
    return await r.json();
  } finally {
    clearTimeout(timer);
  }
}

async function loadConfigNow(path, seq) {
  const project = getState().project;
  try {
    const d = await getJSON("/api/load-config?path=" + encodeURIComponent(path));
    if (seq !== configLoadSeq || getState().project !== project) return false;
    let preset = null;
    let presetWarning = "";
    if (d.config && d.config.framework) {
      // The preset must belong to the selection that is current when the load
      // commits. If the framework selector changes while a request is pending,
      // restart the lookup for the new selection. A failed or timed-out lookup
      // does not block a valid file: the loaded block is applied without the
      // preset fill (missing lists stay omitted, never empty).
      for (;;) {
        const fw = getState().framework || "net/http";
        try {
          const defaults = await getJSONWithTimeout(
            "/api/default-framework?framework=" + encodeURIComponent(fw),
            15000,
          );
          if (seq !== configLoadSeq || getState().project !== project) return false;
          if ((getState().framework || "net/http") === fw) {
            preset = defaults && defaults.frameworkConfig;
            break;
          }
        } catch (e) {
          if (seq !== configLoadSeq || getState().project !== project) return false;
          if ((getState().framework || "net/http") === fw) {
            presetWarning = ` (preset unavailable: ${e.message}; file loaded without preset merge)`;
            break;
          }
        }
      }
    }
    if (seq !== configLoadSeq || getState().project !== project) return false;
    applyConfigSections(d.config);
    if (d.config && d.config.framework) {
      setState({ frameworkConfig: withCredentialReadsPreset(d.config.framework, preset) });
    }
    setStatus("config loaded from " + path + presetWarning, presetWarning ? "warn" : "ok");
    return true;
  } catch (e) {
    if (seq !== configLoadSeq || getState().project !== project) return false;
    setStatus("load failed: " + e.message, "err");
    return false;
  }
}

async function loadConfigFile(path) {
  closeBrowse();
  if (!path) return false;
  const seq = ++configLoadSeq;
  // Stop any focused editor from accepting changes while the load is pending;
  // ConfigMode also marks the editor inert until configLoading clears.
  if (typeof document !== "undefined" && document.activeElement && document.activeElement.blur) {
    document.activeElement.blur();
  }
  setState({ configLoading: true });
  setStatus("loading config…");
  const run = loadConfigNow(path, seq);
  pendingConfigLoad = run;
  try {
    return await run;
  } finally {
    if (pendingConfigLoad === run) pendingConfigLoad = null;
    if (seq === configLoadSeq) setState({ configLoading: false });
  }
}

async function saveConfigFile(path) {
  closeBrowse();
  if (!path) return;
  await doSave(path, false);
}

// useSuggestedConfig loads the apispec.yaml the server found in the project and
// clears the suggestion only when the load succeeded, so a failed load leaves
// the banner available for a retry. dismissSuggestedConfig hides it for the session.
export async function useSuggestedConfig() {
  const path = getState().suggestedConfigPath;
  const project = getState().project;
  if (!path) return;
  const ok = await loadConfigFile(path);
  // Clear only the suggestion this load was started for; a successor project's
  // suggestion must survive a superseded load.
  if (ok && getState().project === project && getState().suggestedConfigPath === path) {
    setState({ suggestedConfigPath: "" });
  }
}

// selectFramework switches the framework and refreshes the detection block so
// Generate never sends a frameworkConfig inherited from the previous framework.
// The old block is dropped at once; the new framework's preset arrives from
// the server and is applied only if that framework is still selected.
export async function selectFramework(fw) {
  if (!fw || fw === (getState().framework || "net/http")) return;
  setState({ framework: fw, frameworkConfig: null });
  setStatus("loading " + fw + " defaults…");
  try {
    const d = await getJSONWithTimeout(
      "/api/default-framework?framework=" + encodeURIComponent(fw),
      15000,
    );
    if ((getState().framework || "net/http") !== fw) return;
    setState({ frameworkConfig: d.frameworkConfig || null });
    setStatus("loaded " + fw + " detection defaults", "ok");
  } catch (e) {
    if ((getState().framework || "net/http") !== fw) return;
    setStatus(e.message, "err");
  }
}

export function dismissSuggestedConfig() {
  setState({ suggestedConfigPath: "" });
}

async function doSave(path, overwrite) {
  setStatus("saving config…");
  try {
    const body = { ...fullGenerateRequest(), savePath: path, overwrite };
    const r = await fetch("/api/save-config", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    if (r.status === 409) {
      if (confirm("File already exists:\n" + path + "\n\nOverwrite?")) {
        return doSave(path, true);
      }
      setStatus("save cancelled");
      return;
    }
    if (!r.ok) throw new Error((await r.text()) || r.status);
    const res = await r.json();
    setStatus(`saved config → ${res.path} (${res.bytes} bytes)`, "ok");
  } catch (e) {
    setStatus("save failed: " + e.message, "err");
  }
}

// openConfigGroup switches to Configure and scrolls to one of its groups, so a
// "fix it" button elsewhere lands on the setting that fixes it rather than at
// the top of a long editor.
export function openConfigGroup(id) {
  setState({ mode: "configure", configFocus: id || "" });
}
