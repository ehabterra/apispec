// store.js — a tiny hook-based global store. No external state library:
// components call useStore() to subscribe and re-render on setState().
import { useState, useEffect } from "/assets/js/preact.js";

const state = {
  mode: "start", // start | configure | insight | docs   (callgraph opens a tab)
  ready: false, // detect() finished
  project: "", // absolute project dir
  moduleRoot: "",
  modulePath: "",
  framework: "net/http",
  supportedFrameworks: ["gin", "chi", "echo", "fiber", "mux", "httprouter", "net/http"],
  openapiVersion: "3.1.0",
  // Tree-expansion limits. Empty means "use the engine default" — the server
  // fills any unset field, so the UI never has to hardcode a number that would
  // then drift from Go (issue #233).
  limits: {},
  // trackerDefaults is what the server reports those defaults to be, shown as
  // placeholders so a user can see what they are changing.
  trackerDefaults: {},
  // truncated/nodeLimit record that the last run stopped at the node budget, so
  // the routes simply end — the failure that used to look like a clean result.
  truncated: false,
  nodeLimit: 0,
  // Full structured config edited by Configure mode. Seeded from
  // /api/detect and sent (structured) to /api/generate.
  config: {
    info: { title: "Generated API", version: "1.0.0", description: "" },
    servers: [],
    security: [],
    securitySchemes: {},
    securityMappings: [], // [{functionNameRegex,pkgRegex,recvTypeRegex,schemes:[{name:[]}]}]
    tags: [],
    externalDocs: null,
    defaults: {},
    typeMapping: [],
    externalTypes: [],
    include: {},
    exclude: {},
    overrides: [],
    naming: {},
    hosts: [],
    excludeTypeComments: false,
    schema: {}, // {requiredFromJSONTags, nullableWhenNil}
  },
  // Run options that are CLI flags rather than config-file fields, so they
  // persist per browser (like limits) instead of in a saved apispec.yaml.
  strict: [], // strict categories the run is gated on; empty = no gate
  analysis: {}, // package-selection switches; an unset switch stays on
  strictCategories: [], // the engine's category names, from /api/detect
  strictFindings: [], // [{category,count,detail}] from the last run
  strictFailed: false, // a finding fell in a gated category
  configFocus: "", // a Configure group id to scroll to once Configure opens
  frameworkConfig: null, // full pattern config when loaded/edited via YAML
  detected: null, // raw /api/detect response (used by legacy advanced editor)
  apispecVersion: "",
  apispecCommit: "",
  apispecBuildTime: "",
  status: { kind: "", text: "" }, // kind: "" | ok | warn | err
  generating: false,
  genPhase: "",
  genElapsed: 0, // ms since the current generation started (live ticker)
  genBlocked: false, // last generate hit a 409 (a prior run is in flight / stuck stopping) — offer Force
  genStuckStopping: false, // a Stop the engine hasn't honoured for a while — escalate to Force
  hasSpec: false,
  lastPaths: 0,
  skipped: [], // [{package, reason}] dropped due to type errors (project didn't build)
  unresolvedSecurity: [], // [{functionName,pkg,recvType,position}] auth middleware not mapped to a scheme
  specView: "swagger", // swagger | redoc | scalar
  panelCollapsed: false,
  suggestedConfigPath: "", // apispec.yaml found in the project — offer to load it
  configLoading: false, // a config load is in flight; block edits until it settles
};

// View prefs persisted across refreshes so a reload lands the user back where
// they were (which tab, which spec viewer, panel layout).
const PERSIST_KEYS = ["mode", "specView", "panelCollapsed", "limits", "strict", "analysis"];
const PERSIST_LS_KEY = "apispecui.view";

function loadPersistedView() {
  try {
    const raw = localStorage.getItem(PERSIST_LS_KEY);
    if (!raw) return;
    const saved = JSON.parse(raw);
    for (const k of PERSIST_KEYS) {
      if (saved[k] !== undefined) state[k] = saved[k];
    }
  } catch {
    /* ignore malformed / unavailable storage */
  }
}
loadPersistedView();

function persistView() {
  try {
    const out = {};
    for (const k of PERSIST_KEYS) out[k] = state[k];
    localStorage.setItem(PERSIST_LS_KEY, JSON.stringify(out));
  } catch {
    /* ignore */
  }
}

const listeners = new Set();

export function getState() {
  return state;
}

export function setState(patch) {
  Object.assign(state, patch);
  // Persist view prefs only when one of them changed (setState runs often).
  for (const k of PERSIST_KEYS) {
    if (k in patch) {
      persistView();
      break;
    }
  }
  listeners.forEach((fn) => fn());
}

// gatedCategories is the set of strict categories a run is held to. "all" stands
// for every one of them, as it does for the server and for --strict, so whoever
// shows the gate has to expand it or a failing gate reads as passing (#1065).
export function gatedCategories(strict, categories) {
  const picked = strict || [];
  return new Set(picked.includes("all") ? categories : picked);
}

export function setStatus(text, kind = "") {
  setState({ status: { text, kind } });
}

// Merge a patch into state.config and notify subscribers.
export function setConfig(patch) {
  Object.assign(state.config, patch);
  setState({});
}

// Subscribe a component to store changes.
export function useStore() {
  const [, force] = useState(0);
  useEffect(() => {
    const fn = () => force((n) => (n + 1) % 1e9);
    listeners.add(fn);
    return () => listeners.delete(fn);
  }, []);
  return state;
}
