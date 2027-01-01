// config.js — Configure mode. Native Preact editors for the full config:
// API info/servers/security/tags/defaults/filters/type-mappings/overrides
// AND the framework detection patterns (routes / request body / responses
// / parameters / mounts / request context). Everything is bound to the
// store and sent (structured) to /api/generate — no legacy editor.
import { html, useState, useEffect, createContext, useContext } from "/assets/js/preact.js";
import { useStore, setConfig, setState, getState, gatedCategories } from "/assets/js/store.js";
import { openLoadConfig, openSaveConfig, resetFrameworkDefaults, generate } from "/assets/js/actions.js";
import { Info } from "/assets/js/components/charts.js";

// Shares the config toolbar's filter query and expand/collapse signal with
// every Section without threading props through each one.
const ConfigUI = createContext({ query: "", bulk: { n: 0, open: false } });

/* ---- small field helpers ------------------------------------------- */
const txt = (label, value, onInput, ph = "") => html`
  <div class="field">
    <label>${label}</label>
    <input class="input" value=${value || ""} placeholder=${ph} onInput=${onInput} />
  </div>
`;
const sel = (label, value, options, onChange, help = "") => html`
  <div class="field">
    <label>${label}</label>
    <select class="input" onChange=${onChange}>
      ${options.map(
        (o) => html`<option value=${o.value} selected=${(value || options[0].value) === o.value}>${o.label}</option>`,
      )}
    </select>
    ${help ? html`<div class="hint">${help}</div>` : null}
  </div>
`;
const area = (label, value, onInput, ph = "") => html`
  <div class="field">
    <label>${label}</label>
    <textarea class="input" style="min-height:70px" placeholder=${ph} onInput=${onInput}>
${value || ""}</textarea
    >
  </div>
`;
const lines = (arr) => (arr || []).join("\n");
const toLines = (v) =>
  v
    .split("\n")
    .map((s) => s.trim())
    .filter(Boolean);

// applySchemaPatch merges a patch into an OpenAPI Schema (a type mapping's
// `openapiType`), dropping keys that become empty so the YAML stays clean
// (no `pattern: ""`). Empty objects are KEPT — `additionalProperties: {}` and
// `items: {}` are meaningful ("any").
function applySchemaPatch(schema, patch) {
  const next = { ...(schema || {}) };
  for (const [k, v] of Object.entries(patch)) {
    const empty =
      v === "" || v === null || v === undefined || (typeof v === "number" && Number.isNaN(v)) || (Array.isArray(v) && v.length === 0);
    if (empty) delete next[k];
    else next[k] = v;
  }
  return next;
}

const SCHEMA_TYPES = ["", "string", "integer", "number", "boolean", "array", "object"];
// coerce enum/example text to the schema's declared type so the spec is typed.
const coerceVal = (t, raw) =>
  t === "integer" ? parseInt(raw, 10) : t === "number" ? parseFloat(raw) : t === "boolean" ? raw === "true" : raw;

// SchemaEditor edits an OpenAPI Schema (the `openapiType` of a type mapping or
// external type). Type/format/$ref are always shown; the rest of the OpenAPI
// vocabulary lives under a disclosure so simple cases stay one line.
function SchemaEditor({ schema, onPatch }) {
  const sc = schema || {};
  const [adv, setAdv] = useState(false);
  const t = sc.type || "";

  const numF = (label, key, val, ph) => html`<div class="field">
    <label>${label}</label>
    <input class="input" type="number" value=${val ?? ""} placeholder=${ph || ""}
      onInput=${(e) => onPatch({ [key]: e.target.value === "" ? "" : Number(e.target.value) })} />
  </div>`;
  const chk = (label, key, val, on) => html`<label class="row" style="cursor:pointer;gap:6px;margin:0 0 6px">
    <input type="checkbox" checked=${!!val} onChange=${(e) => onPatch({ [key]: on ? on(e.target.checked) : e.target.checked || "" })} />
    <span>${label}</span>
  </label>`;
  const setItems = (p) => onPatch({ items: applySchemaPatch(sc.items, p) });

  return html`
    <div class="row">
      <div class="field">
        <label>OpenAPI type</label>
        <select class="input" value=${t} onChange=${(e) => onPatch({ type: e.target.value })}>
          ${SCHEMA_TYPES.map((o) => html`<option value=${o}>${o || "—"}</option>`)}
        </select>
      </div>
      ${txt("Format", sc.format, (e) => onPatch({ format: e.target.value }), "uuid, date-time, int64…")}
    </div>
    ${txt("$ref (reference a component instead)", sc["$ref"], (e) => onPatch({ ["$ref"]: e.target.value }), "#/components/schemas/Money")}

    <div class="schema-adv-toggle" onClick=${() => setAdv((v) => !v)}>
      <span class="chev">${adv ? "▾" : "▸"}</span> OpenAPI features (enum, pattern, ranges, items…)
    </div>
    ${adv &&
    html`<div class="schema-adv">
      ${txt("Description", sc.description, (e) => onPatch({ description: e.target.value }))}
      ${txt("Example", sc.example, (e) => onPatch({ example: e.target.value === "" ? "" : coerceVal(t, e.target.value) }))}
      ${txt("Enum (comma-separated)", (sc.enum || []).join(", "), (e) =>
        onPatch({
          enum: e.target.value
            .split(",")
            .map((x) => x.trim())
            .filter(Boolean)
            .map((x) => coerceVal(t, x)),
        }),
        "active, inactive, pending",
      )}
      ${t === "string"
        ? html`${txt("Pattern (regex)", sc.pattern, (e) => onPatch({ pattern: e.target.value }), "^[a-z]+$")}
            <div class="row">${numF("Min length", "minLength", sc.minLength)}${numF("Max length", "maxLength", sc.maxLength)}</div>`
        : ""}
      ${t === "integer" || t === "number"
        ? html`<div class="row">${numF("Minimum", "minimum", sc.minimum)}${numF("Maximum", "maximum", sc.maximum)}${numF("Multiple of", "multipleOf", sc.multipleOf)}</div>
            <div class="row">${chk("Exclusive min", "exclusiveMinimum", sc.exclusiveMinimum)}${chk("Exclusive max", "exclusiveMaximum", sc.exclusiveMaximum)}</div>`
        : ""}
      ${t === "array"
        ? html`<div class="schema-items">
            <div class="schema-adv-label">Items</div>
            <div class="row">
              <div class="field">
                <label>Item type</label>
                <select class="input" value=${sc.items?.type || ""} onChange=${(e) => setItems({ type: e.target.value })}>
                  ${SCHEMA_TYPES.map((o) => html`<option value=${o}>${o || "—"}</option>`)}
                </select>
              </div>
              ${txt("Item format", sc.items?.format, (e) => setItems({ format: e.target.value }))}
            </div>
            ${txt("Item $ref", sc.items?.["$ref"], (e) => setItems({ ["$ref"]: e.target.value }), "#/components/schemas/Tag")}
            <div class="row">${numF("Min items", "minItems", sc.minItems)}${numF("Max items", "maxItems", sc.maxItems)}</div>
            ${chk("Unique items", "uniqueItems", sc.uniqueItems)}
          </div>`
        : ""}
      ${t === "object" ? PropsEditor(sc, onPatch) : ""}
      <div class="row">${chk("Deprecated", "deprecated", sc.deprecated)}${chk("Read only", "readOnly", sc.readOnly)}${chk("Write only", "writeOnly", sc.writeOnly)}</div>
    </div>`}
  `;
}

// PropsEditor edits an object schema's named `properties` (each itself a full
// schema, so objects/arrays nest) plus the `required` list and
// `additionalProperties`. Rendered inside SchemaEditor's object branch.
function PropsEditor(sc, onPatch) {
  const props = sc.properties || {};
  const required = sc.required || [];
  const addProp = () => {
    let name = "field",
      n = 1;
    while (props[name]) name = `field${++n}`;
    onPatch({ properties: { ...props, [name]: { type: "string" } } });
  };
  const renameProp = (oldK, raw) => {
    const newK = (raw || "").trim();
    if (!newK || newK === oldK || props[newK]) return; // ignore empty / dup
    const next = {};
    for (const [k, v] of Object.entries(props)) next[k === oldK ? newK : k] = v;
    onPatch({ properties: next, required: required.map((r) => (r === oldK ? newK : r)) });
  };
  const setPropSchema = (k, v) => onPatch({ properties: { ...props, [k]: v } });
  const delProp = (k) => {
    const next = { ...props };
    delete next[k];
    onPatch({ properties: Object.keys(next).length ? next : "", required: required.filter((r) => r !== k) });
  };
  const toggleReq = (k, on) => onPatch({ required: on ? [...new Set([...required, k])] : required.filter((r) => r !== k) });
  const numF = (label, key, val) => html`<div class="field">
    <label>${label}</label>
    <input class="input" type="number" value=${val ?? ""} onInput=${(e) => onPatch({ [key]: e.target.value === "" ? "" : Number(e.target.value) })} />
  </div>`;

  return html`<div class="schema-items">
    <div class="schema-adv-label">Properties</div>
    ${Object.entries(props).map(
      ([name, ps]) => html`
        <div class="card" style="margin:6px 0">
          <div class="row">
            <div class="field" style="flex:1">
              <label>Property name</label>
              <input class="input" value=${name} placeholder="fieldName" onChange=${(e) => renameProp(name, e.target.value)} />
            </div>
            <label class="row" style="cursor:pointer;gap:4px;align-self:flex-end;margin-bottom:8px;white-space:nowrap">
              <input type="checkbox" checked=${required.includes(name)} onChange=${(e) => toggleReq(name, e.target.checked)} /><span>required</span>
            </label>
            ${RowDelete(() => delProp(name))}
          </div>
          <${SchemaEditor} schema=${ps} onPatch=${(p) => setPropSchema(name, applySchemaPatch(ps, p))} />
        </div>
      `,
    )}
    <button class="btn ghost sm" onClick=${addProp}>+ Add property</button>
    <label class="row" style="cursor:pointer;gap:6px;margin:8px 0 0">
      <input type="checkbox" checked=${!!sc.additionalProperties} onChange=${(e) => onPatch({ additionalProperties: e.target.checked ? {} : "" })} />
      <span>Allow additional properties</span>
    </label>
    <div class="row">${numF("Min properties", "minProperties", sc.minProperties)}${numF("Max properties", "maxProperties", sc.maxProperties)}</div>
  </div>`;
}

// CONFIG_GROUPS orders the editor by the question a section answers, so a
// first-time user meets what the document says before how detection works.
// The ids are the anchors the left-panel jump list scrolls to.
const CONFIG_GROUPS = [
  { id: "document", title: "Document", note: "what the spec says about itself — title, servers, tags, defaults" },
  { id: "types", title: "Types, naming & overrides", note: "how Go types and symbols render, and per-handler corrections" },
  { id: "security", title: "Security", note: "auth schemes, and which middleware applies them" },
  { id: "analysis", title: "Analysis & scope", note: "what is loaded, how far the walk goes, and when a run fails" },
  { id: "detection", title: "Detection (advanced)", note: "how routes, bodies and params are recognised — framework presets fill these" },
];

// GroupHead titles one CONFIG_GROUPS group. It hides while the filter is
// active: the matches are then a flat list, and a heading over sections that
// were all filtered away would read as an empty group.
function GroupHead({ id }) {
  const { query } = useContext(ConfigUI);
  const g = CONFIG_GROUPS.find((x) => x.id === id);
  if (!g || (query || "").trim()) return "";
  return html`<div class="section-group" id=${"cfg-" + id}>
    <span>${g.title}</span><span class="sg-note">— ${g.note}</span>
  </div>`;
}

const jumpTo = (id) => {
  const el = document.getElementById("cfg-" + id);
  if (el) el.scrollIntoView({ block: "start" });
};

function Section({ title, hint, help, desc, children, openDefault = false }) {
  const { query, bulk } = useContext(ConfigUI);
  const [open, setOpen] = useState(openDefault);

  // Apply an Expand-all / Collapse-all signal (bump bulk.n to broadcast).
  useEffect(() => {
    if (bulk && bulk.n > 0) setOpen(bulk.open);
  }, [bulk && bulk.n]);

  // Filtering: hide non-matching sections and auto-expand matches so the
  // result is immediately readable. Matches title, help and description.
  const q = (query || "").trim().toLowerCase();
  if (q && !(title + " " + (help || "") + " " + (desc || "")).toLowerCase().includes(q)) return "";
  const isOpen = q ? true : open;

  const hasCount = hint !== undefined && hint !== null && hint !== "";
  return html`
    <div class=${"section" + (isOpen ? " open" : "")}>
      <div class="section-head" onClick=${() => setOpen((o) => !o)}>
        <span class="chev">▸</span><span>${title}</span>
        ${help && html`<${Info} text=${help} />`}
        <span class="spacer"></span>
        ${hasCount ? html`<span class="sec-count">${hint}</span>` : ""}
      </div>
      ${isOpen &&
      html`<div class="section-body">
        ${desc && html`<p class="muted" style="font-size:var(--fs-sm);margin:0 0 var(--sp-3)">${desc}</p>`}
        ${children}
      </div>`}
    </div>
  `;
}

const RowDelete = (onClick) =>
  html`<button class="btn ghost sm" title="remove" onClick=${onClick}>✕</button>`;

export function ConfigMode() {
  const s = useStore();
  const c = s.config;

  // Config toolbar: live filter + expand/collapse-all (shared via ConfigUI).
  const [query, setQuery] = useState("");
  const [bulk, setBulk] = useState({ n: 0, open: false });
  const expandAll = (open) => setBulk((b) => ({ n: b.n + 1, open }));

  // generic list ops bound to a config key
  const setKey = (k, v) => setConfig({ [k]: v });
  const updAt = (k, i, patch) => {
    const a = [...(c[k] || [])];
    a[i] = { ...a[i], ...patch };
    setKey(k, a);
  };
  const addTo = (k, item) => setKey(k, [...(c[k] || []), item]);
  const delAt = (k, i) =>
    setKey(
      k,
      (c[k] || []).filter((_, j) => j !== i),
    );

  const setInfo = (patch) => setConfig({ info: { ...c.info, ...patch } });
  const setDefaults = (patch) => setConfig({ defaults: { ...c.defaults, ...patch } });
  const setNaming = (patch) => setConfig({ naming: { ...c.naming, ...patch } });
  const setFilter = (which, field, value) =>
    setConfig({ [which]: { ...(c[which] || {}), [field]: value } });
  const setExtDocs = (patch) =>
    setConfig({ externalDocs: { ...(c.externalDocs || {}), ...patch } });

  // Framework detection patterns live on state.frameworkConfig (seeded
  // from /api/detect). setFC replaces one pattern list / the request
  // context.
  const fc = s.frameworkConfig || {};
  const setFC = (key, value) => setState({ frameworkConfig: { ...fc, [key]: value } });

  // Another view asked to land on a group (openConfigGroup). Scroll once the
  // editor has rendered, then clear it so returning here later starts at the top.
  useEffect(() => {
    if (!s.configFocus) return;
    const id = s.configFocus;
    requestAnimationFrame(() => jumpTo(id));
    setState({ configFocus: "" });
  }, [s.configFocus]);

  return html`
    <${ConfigUI.Provider} value=${{ query, bulk }}>
    ${s.configLoading &&
    html`<div class="pad" role="status" aria-live="polite" style="border-bottom:1px solid var(--border);background:var(--info-bg,#06283a);font-size:var(--fs-sm)">
      Loading config… editing is paused until the load finishes.
    </div>`}
    <div class="mode-split" inert=${s.configLoading} aria-busy=${s.configLoading ? "true" : "false"} style=${s.configLoading ? "pointer-events:none;opacity:0.6" : ""}>
      <div class="leftpanel">
        <div class="pad" style="border-bottom:1px solid var(--border)">
          <strong>Configure</strong>
          <div class="muted" style="font-size:var(--fs-sm)">
            Everything here feeds Generate directly. Detection patterns
            control how routes and types are discovered.
          </div>
        </div>
        <div class="stack pad">
          <button class="btn ghost" onClick=${openLoadConfig}>⤓ Load config file…</button>
          <button class="btn ghost" onClick=${openSaveConfig}>↧ Save config as…</button>
          <a class="btn ghost" href="/api/config.yaml" target="_blank">↧ Download config.yaml</a>
        </div>
        <nav class="cfg-nav pad" aria-label="Configuration groups">
          <div class="muted" style="font-size:var(--fs-xs);text-transform:uppercase;letter-spacing:0.06em;margin-bottom:6px">Jump to</div>
          ${CONFIG_GROUPS.map((g) => html`<button class="cfg-nav-item" disabled=${!!query.trim()} title=${g.note} onClick=${() => jumpTo(g.id)}>${g.title}</button>`)}
        </nav>
        <div class="spacer"></div>
        <div class="pad" style="border-top:1px solid var(--border)">
          <div class="muted" style="font-size:var(--fs-sm);margin-bottom:6px">
            Edited the detection patterns and want to start over?
          </div>
          <button class="btn ghost sm" onClick=${resetFrameworkDefaults}>↺ Reset to framework defaults</button>
        </div>
      </div>

      <div class="content">
        <div class="config-toolbar pad">
          <span class="ct-search">
            <span class="ct-ico">⌕</span>
            <input class="input" placeholder="Filter settings…" value=${query} onInput=${(e) => setQuery(e.target.value)} />
            ${query && html`<button class="ct-clear" title="Clear filter" onClick=${() => setQuery("")}>✕</button>`}
          </span>
          <span class="spacer"></span>
          <button class="btn ghost sm" title="Expand all sections" onClick=${() => expandAll(true)}>⊞ Expand all</button>
          <button class="btn ghost sm" title="Collapse all sections" onClick=${() => expandAll(false)}>⊟ Collapse all</button>
        </div>
        <div style="width:100%">
          <${GroupHead} id="document" />

          <${Section} title="API information" help="Document metadata shown at the top of the spec and docs UI — the API title, version and description. Example: title 'User Service API', version '1.0.0'. The description supports Markdown (headings, lists, links)." openDefault=${true}>
            ${txt("Title", c.info?.title, (e) => setInfo({ title: e.target.value }))}
            ${txt("Version", c.info?.version, (e) => setInfo({ version: e.target.value }))}
            ${area("Description", c.info?.description, (e) => setInfo({ description: e.target.value }))}
          <//>

          <${Section} title="External docs" help="An optional link to documentation hosted elsewhere (e.g. your developer portal or a guide). Renders as a 'Find out more' link in Swagger/Redoc. Example: URL https://docs.example.com, description 'Full developer guide'.">

            ${txt("URL", c.externalDocs?.url, (e) => setExtDocs({ url: e.target.value }), "https://…")}
            ${txt("Description", c.externalDocs?.description, (e) => setExtDocs({ description: e.target.value }))}
          <//>

          <${Section} title="Servers" help="Base URLs the API is served from, shown in the Servers dropdown of Swagger/Redoc/Scalar. List one per environment, e.g. https://api.example.com (Production) and http://localhost:8080 (Local). URLs may use variables like https://{host}:{port}/v1." hint=${`${(c.servers || []).length}`}>
            ${(c.servers || []).map(
              (sv, i) => html`
                <div class="card">
                  <div class="row">
                    <strong style="font-size:var(--fs-sm)">Server ${i + 1}</strong>
                    <span class="spacer"></span>${RowDelete(() => delAt("servers", i))}
                  </div>
                  ${txt("URL", sv.url, (e) => updAt("servers", i, { url: e.target.value }), "https://api.example.com")}
                  ${txt("Description", sv.description, (e) => updAt("servers", i, { description: e.target.value }))}
                </div>
              `,
            )}
            <button class="btn secondary sm" onClick=${() => addTo("servers", { url: "", description: "" })}>+ Add server</button>
          <//>

          <${Section} title="Tags" help="Named groups that organise operations into sections in the docs UI. Routes are usually tagged automatically from their mount/group prefix; add tags here to give them an order and a description. Example: name 'Users', description 'Account and profile endpoints'." hint=${`${(c.tags || []).length}`}>
            ${(c.tags || []).map(
              (t, i) => html`
                <div class="card">
                  <div class="row">
                    <strong style="font-size:var(--fs-sm)">Tag ${i + 1}</strong>
                    <span class="spacer"></span>${RowDelete(() => delAt("tags", i))}
                  </div>
                  ${txt("Name", t.name, (e) => updAt("tags", i, { name: e.target.value }))}
                  ${txt("Description", t.description, (e) => updAt("tags", i, { description: e.target.value }))}
                </div>
              `,
            )}
            <button class="btn secondary sm" onClick=${() => addTo("tags", { name: "", description: "" })}>+ Add tag</button>
          <//>

          <${Section} title="Defaults" help="Fallback content-types and status code used when a handler doesn't make them explicit in code. Typical values: request & response content-type application/json, default response status 200. A per-pattern 'Default content-type' or an override can still take precedence.">

            ${txt("Request content-type", c.defaults?.requestContentType, (e) => setDefaults({ requestContentType: e.target.value }), "application/json")}
            ${txt("Response content-type", c.defaults?.responseContentType, (e) => setDefaults({ responseContentType: e.target.value }), "application/json")}
            ${txt("Default response status", c.defaults?.responseStatus, (e) => setDefaults({ responseStatus: parseInt(e.target.value, 10) || 0 }), "200")}
          <//>

          <${GroupHead} id="types" />

          <${Section} title="Naming" help="How operationIds and component names are spelled. The default, 'full', is the fully-qualified Go symbol: collision-free and reproducible, but it puts your module path, package layout and unexported handler names into a document you may serve publicly, and it makes very long identifiers in a generated client. Short names are qualified only where they would collide, and then every member of the colliding group is qualified — so no name wins for invisible reasons.">
            ${sel(
              "operationId",
              c.naming?.operationId,
              [
                { value: "full", label: "full — github.com/acme/api/internal/httpapi.handler.update" },
                { value: "receiver-method", label: "receiver-method — handler.update" },
                { value: "method-path", label: "method-path — putEstimatesByIdLine" },
              ],
              (e) => setNaming({ operationId: e.target.value }),
            )}
            ${sel(
              "schemaNames",
              c.naming?.schemaNames,
              [
                { value: "full", label: "full — github_com_acme_api_internal_estimate_LineInput" },
                { value: "short", label: "short — LineInput" },
              ],
              (e) => setNaming({ schemaNames: e.target.value }),
            )}
          <//>

          <${Section} title="Schema descriptions" help="Go doc comments on your types and struct fields become the 'description' of the matching schema and property. Turn this off if internal comments should stay out of a published spec.">
            <label class="row" style="cursor:pointer;gap:6px;margin:0 0 6px">
              <input type="checkbox" checked=${!c.excludeTypeComments}
                onChange=${(e) => setKey("excludeTypeComments", !e.target.checked)} />
              <span>Document schemas from Go doc comments</span>
            </label>
          <//>

          <${Section} title="Schema shape" help="Opt-in rules that make schemas say what encoding/json actually does. 'Required from JSON tags' marks a field required when it has no omitempty/omitzero, because it is then always on the wire — right for responses, an over-claim for request bodies (validate:'required' still marks request fields). 'Nullable when nil' admits null for a pointer, slice, map or interface field without omitempty, since a nil one is written as null. Turn both on together: required without nullable is the one combination worse than neither.">
            <label class="row" style="cursor:pointer;gap:6px;margin:0 0 6px">
              <input type="checkbox" checked=${!!c.schema?.requiredFromJSONTags}
                onChange=${(e) => setConfig({ schema: { ...(c.schema || {}), requiredFromJSONTags: e.target.checked } })} />
              <span>Required from JSON tags</span>
            </label>
            <label class="row" style="cursor:pointer;gap:6px;margin:0 0 6px">
              <input type="checkbox" checked=${!!c.schema?.nullableWhenNil}
                onChange=${(e) => setConfig({ schema: { ...(c.schema || {}), nullableWhenNil: e.target.checked } })} />
              <span>Nullable when nil</span>
            </label>
          <//>

          <${Section} title="Type mappings" help="Map a Go type to an explicit OpenAPI schema for every occurrence. Use when apispec CAN see the type but you want a specific representation. The editor exposes the full OpenAPI vocabulary — type/format, enum, pattern, min/max & length, array items, additionalProperties, $ref, example, deprecated. Examples: time.Time → string/date-time · uuid.UUID → string/uuid · domain.UserStatus → string with enum [active, inactive, pending] · Money → $ref #/components/schemas/Money." hint=${`${(c.typeMapping || []).length}`}>
            ${(c.typeMapping || []).map(
              (m, i) => html`
                <div class="card">
                  <div class="row">
                    <strong style="font-size:var(--fs-sm)">Mapping ${i + 1}</strong>
                    <span class="spacer"></span>${RowDelete(() => delAt("typeMapping", i))}
                  </div>
                  ${txt("Go type", m.goType, (e) => updAt("typeMapping", i, { goType: e.target.value }), "uuid.UUID")}
                  <${SchemaEditor} schema=${m.openapiType} onPatch=${(p) => updAt("typeMapping", i, { openapiType: applySchemaPatch(m.openapiType, p) })} />
                </div>
              `,
            )}
            <button class="btn secondary sm" onClick=${() => addTo("typeMapping", { goType: "", openapiType: { type: "string" } })}>+ Add mapping</button>
          <//>

          <${Section} title="External types" help="Like type mappings, but for types apispec can't see the source of (third-party / opaque). The fix for an 'unresolved/external placeholder type' on a NON-module type — in-module types should resolve automatically, so investigate those instead. Examples: gin.H → object (additionalProperties: true) · primitive.ObjectID → string · shared.Response → object with properties {code: integer, message: string, data: object}." hint=${`${(c.externalTypes || []).length}`}>
            ${(c.externalTypes || []).map(
              (m, i) => html`
                <div class="card">
                  <div class="row">
                    <strong style="font-size:var(--fs-sm)">Type ${i + 1}</strong>
                    <span class="spacer"></span>${RowDelete(() => delAt("externalTypes", i))}
                  </div>
                  ${txt("Name", m.name, (e) => updAt("externalTypes", i, { name: e.target.value }), "primitive.ObjectID")}
                  <${SchemaEditor} schema=${m.openapiType} onPatch=${(p) => updAt("externalTypes", i, { openapiType: applySchemaPatch(m.openapiType, p) })} />
                </div>
              `,
            )}
            <button class="btn secondary sm" onClick=${() => addTo("externalTypes", { name: "", openapiType: { type: "string" } })}>+ Add external type</button>
          <//>

          <${Section} title="Overrides" help="Per-handler escape hatch when inference is wrong or incomplete: force a summary, description, response status/type or tags. Matched by bare handler name (GetUser), pkg.GetUser, Type.Method, or full import path. Example: function GetUser → summary 'Fetch a user by ID', response status 401, tags Users." hint=${`${(c.overrides || []).length}`}>
            ${(c.overrides || []).map(
              (o, i) => html`
                <div class="card">
                  <div class="row">
                    <strong style="font-size:var(--fs-sm)">Override ${i + 1}</strong>
                    <span class="spacer"></span>${RowDelete(() => delAt("overrides", i))}
                  </div>
                  ${txt("Function name", o.functionName, (e) => updAt("overrides", i, { functionName: e.target.value }), "GetUser or pkg.GetUser")}
                  ${txt("Summary", o.summary, (e) => updAt("overrides", i, { summary: e.target.value }))}
                  ${txt("Description", o.description, (e) => updAt("overrides", i, { description: e.target.value }))}
                  <div class="row">
                    ${txt("Response status", o.responseStatus, (e) => updAt("overrides", i, { responseStatus: parseInt(e.target.value, 10) || 0 }))}
                    ${txt("Response type", o.responseType, (e) => updAt("overrides", i, { responseType: e.target.value }))}
                  </div>
                  ${txt("Tags (comma-separated)", (o.tags || []).join(", "), (e) => updAt("overrides", i, { tags: e.target.value.split(",").map((x) => x.trim()).filter(Boolean) }))}
                </div>
              `,
            )}
            <button class="btn secondary sm" onClick=${() => addTo("overrides", { functionName: "" })}>+ Add override</button>
          <//>

          <${GroupHead} id="security" />

          <${Section} title="Security schemes" help="Define auth schemes that operations reference; the active scheme becomes the Authorize button in the docs UI. Examples: a JWT 'bearerAuth' (type http, scheme bearer, bearerFormat JWT), an 'apiKeyAuth' (type apiKey, in header, name X-API-Key), or oauth2. Reference them from the top-level Security requirement." hint=${`${Object.keys(c.securitySchemes || {}).length}`}>
            <${SecuritySchemes} c=${c} />
          <//>

          <${Section} title="Security mappings" openDefault=${(s.unresolvedSecurity || []).length > 0} help="Map auth middleware to a security scheme so apispec can mark the routes it guards as protected. Each mapping matches the middleware by function name / package / receiver-type regex and applies the chosen scheme. Most well-known libraries (echo-jwt, gin-jwt, gofiber/contrib/jwt, golang-jwt, …) and custom wrappers around them are detected automatically; use these mappings for project-specific middleware that apispec couldn't resolve (see 'Unresolved auth middleware' after generating)." hint=${`${(c.securityMappings || []).length}`}>
            <${UnresolvedMiddleware} c=${c} />
            <${SecurityMappings} c=${c} />
          <//>

          <${GroupHead} id="analysis" />

          <${Section} title="Package selection" help="Which packages the analysis loads. These are the CLI's --skip-cgo, --analyze-framework-dependencies, --auto-include-framework-packages, --auto-exclude-tests and --auto-exclude-mocks; all are on by default. Turn one off only to investigate a missing route — e.g. a handler living in a package named like a mock.">
            <${AnalysisOptions} />
          <//>

          <${Section} title="Include / exclude filters" help="Scope the analysis: include limits it to the listed packages/files/functions/types, exclude removes them (exclude wins). One entry per line, glob-style. Tests and mocks are auto-excluded already. Examples — exclude files: **/*_test.go ; exclude packages: github.com/me/api/internal/mocks ; include packages: github.com/me/api/handlers (narrow a huge repo to just the HTTP layer to speed up generation).">

            <div class="grid-cards" style="grid-template-columns:1fr 1fr">
              ${["include", "exclude"].map(
                (which) => html`
                  <div>
                    <strong style="font-size:var(--fs-sm);text-transform:capitalize">${which}</strong>
                    ${["packages", "files", "functions", "types"].map((f) =>
                      area(
                        f,
                        lines(c[which]?.[f]),
                        (e) => setFilter(which, f, toLines(e.target.value)),
                        "one per line",
                      ),
                    )}
                  </div>
                `,
              )}
            </div>
          <//>

          <${Section} title="Virtual hosts" help="Host names your routes are registered under, for routers whose registration pattern can carry one — a Go 1.22 ServeMux pattern is '[METHOD ][HOST]/[PATH]', so mux.HandleFunc('GET api.example.com/items', h) serves /items on that host. Listing a host here documents the route at /items instead of /api.example.com/items. Hosts are listed rather than detected because a pattern that lost its leading slash is indistinguishable from one carrying a host. Hosts already named in Servers count too." hint=${`${(c.hosts || []).length}`}>
            ${(c.hosts || []).map(
              (h, i) => html`
                <div class="row">
                  ${txt("", h, (e) => setKey("hosts", (c.hosts || []).map((v, j) => (j === i ? e.target.value : v))), "api.example.com")}
                  <span class="spacer"></span>${RowDelete(() => setKey("hosts", (c.hosts || []).filter((_, j) => j !== i)))}
                </div>
              `,
            )}
            <button class="btn secondary sm" onClick=${() => addTo("hosts", "")}>+ Add host</button>
          <//>

          <${Section} title="Analysis limits" help="How far the analysis is allowed to walk the call tree. Raise these when a project is large enough that the default budget stops expansion part-way through its routes; leave them blank to use the defaults shown.">
            <${TrackerLimits} />
          <//>

          <${Section} title="Strict mode" openDefault=${s.strictFailed} help="The CLI's --strict. Every run reports its quality shortfalls below; tick a category to hold runs to it, and a run with a finding there is reported as a failed strict check. The spec itself is the same either way — strict decides a verdict, never the document." hint=${(s.strict || []).length ? `${(s.strict || []).length} gated` : ""}>
            <${StrictMode} />
          <//>

          <${GroupHead} id="detection" />

          <${Section} title="Routes" help="How route registrations are recognised, and where the method, path and handler are read from. Each pattern matches a call by the called name (Call regex) and its receiver type (Receiver type regex). Example (Gin): r.GET('/users/{id}', h) — Call regex ^(?i)(GET|POST|PUT|DELETE|PATCH)$, receiver ^.*gin\\.\\*(Engine|RouterGroup)$, method from the call name, path from arg 0, handler from arg 1." hint=${`${(fc.routePatterns || []).length}`}>
            <${PatternList} items=${fc.routePatterns} fields=${PATTERN_FIELDS.routePatterns} onChange=${(a) => setFC("routePatterns", a)} />
          <//>

          <${Section} title="Request body" help="How request-body decoding is recognised and which argument's type becomes the body schema. Example (Gin): c.ShouldBindJSON(&req) — Call regex ^(?i)(ShouldBind|BindJSON|ShouldBindJSON)$, 'Type from arg' on, 'Dereference pointer' on (strips the * from *req). For generic decoders (json.Unmarshal, render.DecodeJSON) also turn on 'Require request source' and configure Request context below." hint=${`${(fc.requestBodyPatterns || []).length}`}>
            <${PatternList} items=${fc.requestBodyPatterns} fields=${PATTERN_FIELDS.requestBodyPatterns} onChange=${(a) => setFC("requestBodyPatterns", a)} />
          <//>

          <${Section} title="Responses" help="How response writes are recognised, and where the status code and body type are read from. Example (Gin): c.JSON(200, user) — Call regex ^(?i)(JSON|XML|YAML|ProtoBuf)$, 'Status from arg' index 0, 'Type from arg' index 1. Use 'Default status' for writers without an explicit code (e.g. 200), and 'Default content-type' to override per pattern." hint=${`${(fc.responsePatterns || []).length}`}>
            <${PatternList} items=${fc.responsePatterns} fields=${PATTERN_FIELDS.responsePatterns} onChange=${(a) => setFC("responsePatterns", a)} />
          <//>

          <${Section} title="Returned error sentinels" help="Package-level error values a handler RETURNS, which the framework's error handler turns into a response: return echo.ErrForbidden documents a 403. They are variables, not calls, so no response pattern can see them. The status comes from the value's name — the name regex's first group is a status name (^Err(\\w+)$ captures Forbidden → 403); a name naming no status is skipped. Scoped by the declaring package (and optionally its type), so an app's own ErrForbidden is never claimed. Only the handler's own return statements are read, and a status the route already documents keeps its description." hint=${`${(fc.errorSentinels || []).length}`}>
            <${PatternList} items=${fc.errorSentinels} fields=${PATTERN_FIELDS.errorSentinels} onChange=${(a) => setFC("errorSentinels", a)} />
          <//>

          <${Section} title="Connection upgrades" help="Calls that take the connection over for another protocol: gorilla/websocket's Upgrader.Upgrade, coder/websocket's Accept. A route whose handler (or a helper it calls) makes one documents 101 Switching Protocols and x-websocket: true instead of an invented JSON body; any other status the handler writes, such as a 400 before upgrading, stays. Each entry needs a package or receiver scope, or it claims nothing." hint=${`${(fc.upgradePatterns || []).length}`}>
            <${PatternList} items=${fc.upgradePatterns} fields=${PATTERN_FIELDS.upgradePatterns} onChange=${(a) => setFC("upgradePatterns", a)} />
          <//>

          <${Section} title="Parameters" help="How path/query/header/cookie/form parameter reads are recognised. The 'Parameter location' sets where it appears in the spec. Examples (Gin): c.Param('id') → location path · c.Query('q') → location query · c.GetHeader('X-Token') → location header. The parameter name is read from the named-argument index." hint=${`${(fc.paramPatterns || []).length}`}>
            <${PatternList} items=${fc.paramPatterns} fields=${PATTERN_FIELDS.paramPatterns} onChange=${(a) => setFC("paramPatterns", a)} />
          <//>

          <${Section} title="Mounts / groups" help="How sub-router mounts/groups are recognised so nested routes inherit the right path prefix. Examples: Chi r.Mount('/api', sub) or r.Route('/v1', fn) · Gin r.Group('/v1'). Set 'Path from arg' (the prefix) and 'Router from arg' (the sub-router being mounted) and mark 'Is mount'." hint=${`${(fc.mountPatterns || []).length}`}>
            <${PatternList} items=${fc.mountPatterns} fields=${PATTERN_FIELDS.mountPatterns} onChange=${(a) => setFC("mountPatterns", a)} />
          <//>

          <${Section} title="Auth middleware patterns" help="How the APPLICATION of auth middleware is recognised, which is what marks the routes it guards as protected: the call that applies it (e.g. ^Use$, ^With$, ^Group$), which argument carries the middleware, and how far it reaches — 'router' (routes registered on the same router afterwards), 'subtree' (a group/mount closure), 'route' (this registration only) or 'wrapper' (the handler argument is wrapped by an auth function). The middleware VALUE is then mapped to a scheme under Security mappings above; edit these patterns only for a router API the framework presets don't cover." hint=${`${(fc.securityPatterns || []).length}`}>
            <${PatternList} items=${fc.securityPatterns} fields=${PATTERN_FIELDS.securityPatterns} onChange=${(a) => setFC("securityPatterns", a)} />
          <//>

          <${Section} title="Entrypoints" help="Where the program starts, for services whose routes are registered from a CLI command rather than from main — a urfave/cli Action, a cobra Run/RunE, an ffcli Exec. Those functions are values assigned to a struct field, so nothing calls them and the walk from main never reaches the routes. Each pattern names the field (Field regex, e.g. ^(Action|Run|RunE)$) on the command type (Receiver type). Presets for the known CLI libraries are applied automatically from the project's imports; add a pattern only for a custom command runner." hint=${`${(fc.entrypointPatterns || []).length}`}>
            <${PatternList} items=${fc.entrypointPatterns} fields=${PATTERN_FIELDS.entrypointPatterns} onChange=${(a) => setFC("entrypointPatterns", a)} />
          <//>

          <${Section} title="Handler interface methods" help="Method names that make a type an HTTP handler, so a route registered with a handler VALUE (mux.Handle('/x', h)) is followed into the method that serves it. One per line, e.g. ServeHTTP." hint=${`${(fc.handlerInterfaceMethods || []).length}`}>
            ${area("Method names (one per line)", lines(fc.handlerInterfaceMethods), (e) => setFC("handlerInterfaceMethods", toLines(e.target.value)), "ServeHTTP")}
          <//>

          <${Section} title="Validator tag keys" help="Struct-tag keys the framework validates with, read with go-playground/validator rule syntax beside the standard validate key. Their rules (required, min, max, oneof, dive, ...) set required fields and constraints on request bodies and struct-bound parameters. gin validates with binding, which its preset already sets. One per line." hint=${`${(fc.validateTags || []).length}`}>
            ${area("Tag keys (one per line)", lines(fc.validateTags), (e) => setFC("validateTags", toLines(e.target.value)), "binding")}
          <//>

          <${Section} title="Ignored request headers" help="Request headers that are NOT documented as header parameters, compared without case. The default list holds the headers a proxy sets (X-Forwarded-For, X-Forwarded-Proto, X-Real-IP, Via, ...), which an API client never sends. Add your own, or clear the list to document every header. One per line." hint=${`${(fc.ignoredHeaders || []).length}`}>
            ${area("Header names (one per line)", lines(fc.ignoredHeaders), (e) => setFC("ignoredHeaders", toLines(e.target.value)), "X-Forwarded-For")}
          <//>

          <${Section} title="Request context" help="Disambiguates generic decoders. json.Decode / json.Unmarshal / render.DecodeJSON decode request bodies AND unrelated data (config files, internal payloads). A decoder counts as a request body only when its source traces back to a body accessor on a request-context value. Type regexes = the request types to watch (e.g. ^\\*?net/http\\.Request$, ^.*gin\\.\\*Context$). Body accessors = methods that yield the body (e.g. ^Body$, ^GetRawData$). Leave empty to fall back to receiver-only matching.">
            <${RequestContextEditor} rc=${fc.requestContext} onChange=${(v) => setFC("requestContext", v)} />
          <//>

          <${Section} title="Credential reads" help="How a middleware takes a credential out of a request — used only to decide whether middleware that maps to no security scheme is worth warning about, never to decide what a scheme is. Name regexes are matched against the string a call is given, so Header.Get('Authorization') counts and Header.Get('X-Request-Id') does not. Accessors are calls that ARE a credential read whatever they are passed (r.BasicAuth(), a context's Cookie). Defaults cover the conventional header names and the stdlib calls; add an entry only for a house credential." hint=${`${((fc.credentialReads || {}).nameRegexes || []).length}`}>
            ${area("Credential name regexes (one per line)", lines((fc.credentialReads || {}).nameRegexes), (e) => setFC("credentialReads", { ...(fc.credentialReads || {}), nameRegexes: toLines(e.target.value) }), "(?i)^authorization$")}
          <//>

          <${Section} title="Response context" help="The mirror of Request context, for 'Require response destination' above: which types ARE the response writer, so an encode counts as the response only when it writes there. Writer types = the handler's writer (e.g. ^net/http\\.ResponseWriter$) — list only the writer the handler is HANDED, not writer-shaped types a handler can build itself (an httptest recorder is not the response). Writer-compatible types keep helpers whose destination stays an interface that could be the writer (e.g. ^io\\.Writer$).">
            <${ResponseContextEditor} rc=${fc.responseContext} onChange=${(v) => setFC("responseContext", v)} />
          <//>
        </div>
      </div>
    </div>
    <//>
  `;
}

/* ---- framework detection pattern editors --------------------------- */

const COMMON_MATCH = [
  ["callRegex", "Call regex", "text", "Regex matching the called method/function name. Anchor with ^…$ and use (?i) for case-insensitive. e.g. ^(?i)(GET|POST|PUT|DELETE)$ matches Gin's verb methods; ^ShouldBindJSON$ matches one decoder."],
  ["recvTypeRegex", "Receiver type regex", "text", "Regex matching the fully-qualified receiver/owner type of the call. e.g. ^.*gin\\.\\*(Engine|RouterGroup)$ (Gin), ^github\\.com/go-chi/chi(/v\\d)?\\.\\*?(Router|Mux)$ (Chi), ^.*echo(/v\\d)?\\.(Echo|Group)$ (Echo). Leave blank to match any receiver."],
  ["recvType", "Receiver type (exact)", "text", "Exact fully-qualified receiver type, as an alternative to the regex above — e.g. net/http.Header, net/http.*Request. Scoping a pattern to its receiver is what keeps it from firing on unrelated calls of the same name (http.Get vs r.Header.Get). Ignored when the regex is set."],
  ["functionNameRegex", "Function name regex", "text", "Optional — match by the ENCLOSING function's name instead of the call (e.g. only routes registered inside RegisterRoutes)."],
];

// Where a call is MADE, as opposed to what is called. One regex per line; any
// one of them admits the call, an empty box constrains nothing, and all four are
// include filters (there is no 'everything except').
const SCOPE_FILTERS = [
  ["callerPkgPatterns", "Caller package filters", "lines", "Only match calls made from these packages. Two packages can register routes with the identical call, and this is the only fact that separates them — e.g. .*/internal/api$ documents the public surface and leaves operator endpoints out of the spec."],
  ["callerRecvTypePatterns", "Caller type filters", "lines", "Only match calls made from a method on one of these types, fully qualified — e.g. ^example\\.com/app\\.\\*Server$. A plain function is addressed by its package, the same convention the receiver type regex uses."],
  ["calleePkgPatterns", "Callee package filters", "lines", "Only match calls INTO these packages, e.g. ^github\\.com/go-chi/chi. The list form of scoping by receiver, for when several unrelated packages should be admitted."],
  ["calleeRecvTypePatterns", "Callee type filters", "lines", "Only match calls on one of these owner types, fully qualified — the list form of 'Receiver type regex' above, so several owners can be admitted without one alternation."],
];

const PATTERN_FIELDS = {
  routePatterns: [
    ...COMMON_MATCH,
    ["handlerArgIndex", "Handler arg index", "int", "0-based position of the handler argument. e.g. in r.GET(path, handler) the handler is index 1."],
    ["routerHandlerTypeRegex", "Router handler type regex", "text", "A registration whose handler argument has a type matching this is no route: the argument is a ROUTER being mounted. http.ServeMux's Handle('/full/', full) takes a sub-mux as readily as a handler, and a sub-mux mounted without http.StripPrefix serves its own routes at their own paths, so '/full/' itself is no operation."],
    ["handlerArgFromEnd", "Handler is the last arg", "bool", "For a router that takes its handler chain variadically with the endpoint handler LAST — gin's and fiber's r.GET(path, mw1, mw2, handler). 'Handler arg index' then marks where the chain starts, and the handler is read from the final argument instead. Leave off for echo-style routers, where the handler comes first and the middleware follows it."],
    ["pathArgIndex", "Path arg index", "int", "0-based position of the path argument. e.g. in r.GET(path, handler) the path is index 0."],
    ["methodArgIndex", "Method arg index", "int", "0-based position of the HTTP-method argument, for routers that take the method as a value. e.g. r.Handle(method, path, h) → 0."],
    ["methodFromCall", "Method from call name", "bool", "Derive the HTTP method from the called function name (e.g. GET())."],
    ["methodFromHandler", "Method from handler", "bool", "Derive the method from the handler function name."],
    ["pathFromArg", "Path from arg", "bool", "Read the path from the path argument."],
    ["pathFromMount", "Path from mount", "bool", "The call takes no path of its own: the path is the enclosing mount prefix. fiber v3's RouteChain('/events').Get(handler) stores the path on the chain, and the verb takes only the handler."],
    ["handlerFromArg", "Handler from arg", "bool", "Resolve the handler from the handler argument."],
    ["methodFromPath", "Method from path", "bool", "The path argument may carry the verb, Go 1.22 style: mux.HandleFunc('GET /users', h). An explicit verb here wins over every other source and suppresses switch-on-r.Method splitting."],
    ["method", "Fixed method", "string", "The one verb this call always registers, for a registrar that names it nowhere: httprouter's ServeFiles(path, fs) serves GET. It wins over every other verb source and suppresses switch-on-r.Method splitting; leave empty when the verb is read from the call, an argument or the path."],
    ["fileServer", "File server", "bool", "The call serves files from a file system, not a handler: the operation answers with file content and a not-found. Needs a fixed 'Method' and no handler argument."],
    ["pathCatchAll", "Path catch-all", "string", "The catch-all parameter the call appends to its path, for a registrar that names only a prefix: gin's Static('/assets', dir) serves /assets/*filepath, so 'filepath' documents /assets/{filepath}. A trailing slash on the prefix is absorbed. Leave empty when the path argument is the whole path."],
    ["methodFromArg", "Method from arg", "bool", "The verb travels as the argument at 'Method arg index', and may name several: a house router's Methods('GET,POST', path, h) registers both, and one operation per verb is emitted. Use this for a registrar whose entry point takes the verb as a value."],
    ["methodArgVariadic", "Method args variadic", "bool", "Every argument from 'Method arg index' on names a verb: gorilla/mux's Methods('GET', 'POST') registers both, and one operation per verb is emitted."],
    ...SCOPE_FILTERS,
  ],
  requestBodyPatterns: [
    ...COMMON_MATCH,
    ["typeArgIndex", "Type arg index", "int", "Index of the argument whose type is the request body. e.g. render.DecodeJSON(r, &req) → 1 (combine with Dereference)."],
    ["typeFromArg", "Type from arg", "bool", "Use the matched argument's type as the body schema. e.g. c.ShouldBindJSON(&req) → uses *req's type."],
    ["typeFromReturn", "Type from return", "bool", "Use the call's RETURN type as the body type instead of an argument."],
    ["deref", "Dereference pointer", "bool", "Strip a leading * from the resolved type, so *CreateUserRequest becomes CreateUserRequest. Usually on for &req decoders."],
    ["defaultContentType", "Default content-type", "text", "Request media type for this pattern when it names a specific format (e.g. application/xml for BindXML). Empty uses Defaults → Request content-type."],
    ["mediaTypeArgIndex", "Media-type arg index", "int", "Index of the argument holding the binder/format symbol when Media-type bindings (YAML mode) are configured — e.g. gin's c.MustBindWith(&in, binding.XML) → 1."],
    ["hideUnprovedNames", "Hide unproved field names", "bool", "List no field names in an XML or YAML body, nor in a form body with a field declared with a struct type\u2019s own name or a tagged embed."],
    ["noBodyForGetMethods", "No body on GET", "bool", "The call reads its parameters on a GET route and a body on the other methods, such as gin\u2019s c.Bind."],
    ["requireRequestSource", "Require request source", "bool", "Only classify as a request body when the value traces back to the HTTP request — prevents config/file decoders (json.Unmarshal of a file) from being mistaken for body decoders. Pair with Request context below."],
    ["bodyFromReceiver", "Body from receiver", "bool", "The body comes from the call RECEIVER, not an argument — e.g. a json.Decoder bound to r.Body: dec.Decode(&req)."],
    ["bodySourceArgIndex", "Body source arg index", "int", "Index of the argument carrying the request-body source (the io.Reader/request), used with Require request source."],
    ["allowForGetMethods", "Allow for GET/HEAD", "bool", "Permit a request body on GET/HEAD routes (off by default, since those rarely carry one)."],
    ...SCOPE_FILTERS,
  ],
  responsePatterns: [
    ...COMMON_MATCH,
    ["statusArgIndex", "Status arg index", "int", "Index of the argument holding the HTTP status code. e.g. c.JSON(200, body) → 0."],
    ["typeArgIndex", "Type arg index", "int", "Index of the argument whose type is the response body. e.g. c.JSON(200, body) → 1."],
    ["statusFromArg", "Status from arg", "bool", "Read the status code from the status argument (vs using Default status)."],
    ["typeFromArg", "Type from arg", "bool", "Use the matched argument's type as the response schema."],
    ["deref", "Dereference pointer", "bool", "Strip a leading * from the resolved type (e.g. *User → User)."],
    ["defaultStatus", "Default status", "int", "Status used when the writer has no explicit code. e.g. 200 for c.JSON-style writers, 204 for an empty response."],
    ["defaultContentType", "Default content-type", "text", "Content-type for this pattern when not otherwise known. e.g. text/plain; charset=utf-8 for a c.String writer."],
    ["contentTypeFromArg", "Content-type from argument", "bool", "The call states its own media type in an argument — gin's c.Data(code, contentType, data), echo's c.Blob(code, contentType, b). That media type replaces the default."],
    ["contentTypeArgIndex", "Content-type arg index", "int", "Index of the argument holding the media type when Content-type from argument is on. e.g. c.Data(200, 'application/pdf', b) → 1."],
    ["requireResponseDestination", "Require response destination", "bool", "Only classify as a response when the value being written traces to the response writer — keeps json.NewEncoder(&buf).Encode(v) or an encode to a file from being read as the response body. Pair with Response context below."],
    ["destFromReceiver", "Destination from receiver", "bool", "Resolve that destination from the call RECEIVER's factory argument — the x in json.NewEncoder(x).Encode(v)."],
    ["opaqueBody", "Opaque body", "bool", "This call writes BYTES rather than a Go value serialised into them — a CSV writer, io.Copy from a file, any library streaming to the response writer. The response is documented with a binary schema instead of naming a type that was never encoded."],
    ["textBody", "Text body", "bool", "This call writes TEXT that no argument types — a rendered template, or a status message sent as the body. The response is documented with a string schema rather than reading a type off an argument."],
    ["contentTypeFromHeaderWrite", "Content type from header write", "bool", "Match this pattern against Response context → Content-type writes, and take the media type from the value the handler sets. This is how a STREAMED body is found: the handler declares what it is sending with w.Header().Set('Content-Type', …), which is one call every streaming handler makes."],
    ["rawBody", "Raw body", "bool", "This call writes its argument's bytes verbatim — w.Write(b), c.Data, c.Blob. A byte slice states no media type, so when the handler declares one (a Content-Type header write) the body is documented under THAT media type as binary, instead of as a base64 string under the JSON default. Bytes produced by a configured serializer (json.Marshal) are still that serializer's document."],
    ["serializedBodyOnly", "Serialized body only", "bool", "For a responder that forwards a byte slice into a raw write (func (b *Base) Blob(status int, bs []byte)): the body is documented only at call sites whose argument a configured serializer produced (bs := json.Marshal(v) documents v). Other bytes take the media type the responder itself declares, which the walk inside it already documents, so the call adds no body of its own. Set on derived responders automatically."],
    ["setsContentType", "Sets content-type", "bool", "This call writes the Content-Type header itself, replacing one the handler set before it (fiber's c.JSON). Without it, a Content-Type the handler declares ahead of the call is documented as the body's media type — net/http's json.Encoder writes no header, and gin's and echo's renderers set theirs only when none is set."],
    ["defersHeaders", "Defers headers", "bool", "For a status-only call: it records the status without sending the headers, which go out with the first body write (gin's c.Status, fiber's c.Status, chi's render.Status). A Content-Type the handler sets after the call is still the body's media type. Without it the status write commits the headers, as net/http's WriteHeader does, and a later declaration is ignored."],
    ["declaredContentType", "Declared content-type", "text", "The media type a responder declares in the Content-Type header itself before writing its body — a helper that sets application/problem+json and then encodes the caller's value. The body is documented under it at every call site. Unlike Default content-type it does not mark the call as a serializer of that type. Set on derived responders automatically."],
    ["defaultContentTypeIfUnset", "Default content-type only if unset", "bool", "The default content-type applies only when the handler has declared none: this call writes the body alone (fiber's c.SendString) or sets the header only when it is empty (gin's and echo's c.String). A Content-Type the handler set first is the body's media type."],
    ["sniffContentType", "Sniff content type", "bool", "For a raw-body writer: when the handler declares no media type, the server picks one by sniffing the bytes, as net/http does (and gin and echo, which write through it). A constant argument such as w.Write([]byte('OK')) is documented under exactly the type the server will send; other bytes keep the default media type with an unknown schema."],
    ["undeclaredContentType", "Undeclared content type", "text", "For a raw-body writer: the media type the server sends when the handler declares none, whatever the bytes are. e.g. text/plain; charset=utf-8 for fiber, since fasthttp does not sniff."],
    ["typeFromResult", "Type from result", "bool", "Take the body type from the value the call RETURNS rather than from an argument — an error a handler returns, which the framework's error handler serializes: echo.NewHTTPError(code, msg) is rendered as the *echo.HTTPError it constructs."],
    ["destFromAnyArg", "Destination from any argument", "bool", "Satisfy the destination requirement when ANY argument traces to the response writer. For catch-all patterns matching helpers with no agreed signature, where no single argument position is the writer."],
    ["dropUnresolvedDestination", "Drop unresolved destination", "bool", "When the destination cannot be resolved at all, drop the response instead of keeping it. The default keeps it, because an unresolved destination is usually a resolution gap rather than proof of a non-response. Turn it on for a format a project mostly writes away from the wire (yaml to a config file, xml to a buffer), where keeping it invents endpoints."],
    ...SCOPE_FILTERS,
  ],
  paramPatterns: [
    ...COMMON_MATCH,
    ["paramIn", "Parameter location", "select:path,query,header,cookie,form,formFile,multipart", "Where this parameter appears in the spec. e.g. c.Param→path, c.Query→query, c.GetHeader→header, c.Cookie→cookie, c.PostForm→form. The last two are not parameter locations but requestBody facts: formFile is an uploaded file part (a binary property, body becomes multipart), and multipart marks a call that only says the body IS multipart (ParseMultipartForm) and emits no parameter."],
    ["paramArgIndex", "Param arg index", "int", "Index of the argument holding the parameter NAME. e.g. c.Query('q') → 0."],
    ["typeArgIndex", "Type arg index", "int", "Index of the argument whose type is the parameter type (for typed getters)."],
    ["typeFromArg", "Type from arg", "bool", "Use the matched argument's type as the parameter type (otherwise defaults to string)."],
    ["deref", "Dereference pointer", "bool", "Strip a leading * from the resolved type."],
    ["multi", "Multi-value", "bool", "The accessor returns MANY values for one key (c.QueryArray('tag'), r.Header.Values('X-Foo')). Same parameter, repeatable: the schema becomes an array of the single-value type. OpenAPI's default style for query and header already describes the repeated-key form."],
    ["defaultArgIndex", "Default arg index", "int", "Index of the argument holding this accessor's FALLBACK value — the '1' in c.DefaultQuery('page', '1'). A literal there becomes schema.default, and the parameter stops being required. Leave 0 for no default: index 0 is always the parameter name, so a fallback can never be there."],
    ["typeParam", "Type parameter", "text", "Name of the accessor's type parameter that is the value's type — the T of echo.QueryParam[T](c, 'page'), so QueryParam[int] is an integer. Integers, floats and booleans are read; any other type stays a string."],
    ["nameFromMapKey", "Name from map key", "bool", "The name is a KEY used to index this call's map result, not an argument — the gorilla/mux idiom vars := mux.Vars(r); vars['id']. Only keys that also appear as {placeholders} in the route path are emitted."],
    ["excludeRecvOriginRegex", "Exclude receiver origin", "text", "Drop the match when the receiver came FROM a type matching this regex. net/http.Header is the header map of the request AND the response, so a read is only a request parameter by provenance: w.Header().Get(k) and c.Response().Header().Get(k) read headers the server SENDS. An origin that cannot be resolved keeps the parameter."],
    ["requireRequestOrigin", "Require request origin", "bool", "Keep the match only when its receiver can come from the request — a value of a Request context type, reached through calls, fields, variables or parameters. url.Values is the request's query and ALSO the query of any URL the handler parses, so u.Query().Get(k) on a configuration URI is dropped. An origin that cannot be placed keeps the parameter."],
    ["validateTag", "Validate tag", "text", "For a struct binding (structBindings, edited in YAML mode): a struct-tag key read with validator rule syntax beside the standard validate key — gin spells it binding. Sets required and min/max on the bound parameters."],
    ...SCOPE_FILTERS,
  ],
  mountPatterns: [
    ...COMMON_MATCH,
    ["pathArgIndex", "Path arg index", "int", "Index of the mount path/prefix argument. e.g. r.Mount('/api', sub) → 0."],
    ["routerArgIndex", "Router arg index", "int", "Index of the sub-router argument. e.g. r.Mount('/api', sub) → 1."],
    ["pathFromArg", "Path from arg", "bool", "Read the prefix from the path argument and prepend it to nested routes."],
    ["routerFromArg", "Router from arg", "bool", "Follow the sub-router argument so its routes are attached under the prefix."],
    ["isMount", "Is mount", "bool", "Treat this call as a router mount/group (e.g. Chi Mount/Route, Gin Group)."],
    ["pathCatchAll", "Path catch-all", "text", "Name of the catch-all parameter to append when a handler is registered on this mount without a path: mux.PathPrefix('/files/').Handler(h) serves every path under /files/. Empty = the mount is never a route."],
    ["joinEmptyPath", "Join empty path", "bool", "Join this mount even when its path is empty. fiber v3 RouteChain('') still serves at the enclosing prefix, and at / on the app. Leave off for a mount whose empty path should keep the prefix already in hand."],
    ["routerArgTypeRegex", "Router arg type regex", "text", "Only treat the router argument as a mounted ROUTER when its type matches. mux.Handle('/api', x) mounts a sub-router when x is a *chi.Mux but serves one handler when x is an http.Handler; without this every handler registration looks like a mount and its routes are emitted under every prefix."],
    ...SCOPE_FILTERS,
  ],
  securityPatterns: [
    ...COMMON_MATCH,
    ["scope", "Scope", "select:router,subtree,route,wrapper", "How far the matched middleware reaches. router = routes registered on the same router AFTER this call (chi/echo/gin/mux Use) · subtree = everything inside the mounted group/closure · route = this single registration (chi With, per-route middleware args) · wrapper = the handler argument is wrapped by an auth function (net/http, mux Handle)."],
    ["notChained", "Not chained", "bool", "Match only a call that is not made on another call's result: r.Use(mw), but not r.GET('/x', h).Use(mw)."],
    ["middlewareArgIndex", "Middleware arg index", "int", "Index of the first middleware argument. e.g. r.Use(mw) → 0, r.Group('/v1', mw) → 1."],
    ["middlewareVariadic", "Middleware variadic", "bool", "Collect every argument from that index to the end (Use(a, b, c))."],
    ["middlewareExcludeLast", "Exclude last arg", "bool", "With variadic: skip the final argument because it is the handler, not middleware — gin/fiber per-route middleware."],
    ["middlewareFromRecv", "Middleware from receiver", "bool", "The middleware value is the call's receiver rather than an argument (rare)."],
    ["handlerArgIndex", "Handler arg index", "int", "Index of the guarded/wrapped handler argument, for scope route/wrapper."],
    ...SCOPE_FILTERS,
  ],
  errorSentinels: [
    ["pkgRegex", "Package regex", "text", "Regex matching the package that DECLARES the sentinel, e.g. ^github\\.com/labstack/echo(/v\\d+)?$. Required: an unscoped entry claims nothing."],
    ["typeRegex", "Type regex", "text", "Optional regex the value's type must match, e.g. ^\\*github\\.com/labstack/echo(/v\\d+)?\\.HTTPError$ — keeps a plain errors.New sentinel in the same package from being read as a response."],
    ["nameRegex", "Name regex", "text", "Regex over the sentinel's name whose FIRST group is a status name: ^Err(\\w+)$ turns ErrNotFound into 404. A capture already starting with Status (ErrStatusRequestEntityTooLarge) is used as it is."],
    ["bodyFromValue", "Body from value", "bool", "Document the body as the sentinel's own type — echo renders a returned *HTTPError."],
    ["deref", "Dereference pointer", "bool", "With Body from value: strip the leading * from the value's type."],
    ["bodyType", "Body type", "text", "A fixed body type instead, e.g. string for fiber, which writes the error message as text."],
    ["contentType", "Content-type", "text", "Media type of that body. Empty uses the default response content type."],
  ],
  upgradePatterns: [
    ["callRegex", "Call regex", "text", "Regex matching the upgrading call's name, e.g. ^Upgrade$ or ^Accept$. Required."],
    ["pkgRegex", "Package regex", "text", "Regex matching the callee's package, which scopes a package function: ^github\\.com/coder/websocket$ for websocket.Accept."],
    ["recvTypeRegex", "Receiver type regex", "text", "Regex matching the method's receiver type, e.g. ^github\\.com/gorilla/websocket\\.\\*?Upgrader$. Set this or the package regex: an unscoped entry would claim every Upgrade method in the module, so it claims nothing."],
    ["kind", "Connection kind", "select:websocket", "What the connection becomes. websocket is the only kind documented today; an entry naming another is ignored."],
  ],
  entrypointPatterns: [
    ["fieldRegex", "Field regex", "text", "Regex matching the struct FIELD the entrypoint function is assigned to. e.g. ^(Action|Run|RunE|Exec)$ — cobra's Run/RunE, urfave/cli's Action, ffcli's Exec."],
    ["recvType", "Command type (exact)", "text", "Exact fully-qualified type declaring that field, e.g. github.com/spf13/cobra.Command. Scoping to the command type keeps an unrelated field of the same name from being treated as an entrypoint."],
    ["recvTypeRegex", "Command type regex", "text", "Regex alternative to the exact type above, e.g. ^github\\.com/urfave/cli(/v\\d+)?\\.Command$."],
  ],
};

function fieldEditor(p, f, set) {
  const [key, label, type, help] = f;
  const val = p[key];
  const lbl = html`<label>${label} ${help ? html`<${Info} text=${help} />` : ""}</label>`;
  if (type === "bool") {
    return html`<div class="field" style="margin-bottom:8px">
      <label class="row" style="cursor:pointer;gap:6px">
        <input type="checkbox" checked=${!!val} onChange=${(e) => set(e.target.checked)} />
        <span>${label}</span>${help ? html`<${Info} text=${help} />` : ""}
      </label>
    </div>`;
  }
  if (type === "int") {
    return html`<div class="field">
      ${lbl}<input class="input" type="number" value=${val ?? ""} onInput=${(e) => set(e.target.value === "" ? 0 : parseInt(e.target.value, 10) || 0)} />
    </div>`;
  }
  if (type === "lines") {
    // Stored as a list, edited one entry per line — an empty box means "no
    // constraint", which is why blank lines are dropped rather than kept.
    return html`<div class="field">
      ${lbl}<textarea class="input" style="min-height:54px" value=${lines(val)} onInput=${(e) => set(toLines(e.target.value))}></textarea>
    </div>`;
  }
  if (type.startsWith("select:")) {
    const opts = type.slice(7).split(",");
    return html`<div class="field">
      ${lbl}<select class="input" value=${val || ""} onChange=${(e) => set(e.target.value)}>
        <option value="">—</option>
        ${opts.map((o) => html`<option value=${o}>${o}</option>`)}
      </select>
    </div>`;
  }
  return html`<div class="field">${lbl}<input class="input" value=${val || ""} onInput=${(e) => set(e.target.value)} /></div>`;
}

function PatternList({ items, fields, onChange }) {
  const list = items || [];
  const upd = (i, patch) => {
    const a = [...list];
    a[i] = { ...a[i], ...patch };
    onChange(a);
  };
  return html`
    ${list.length === 0 ? html`<p class="muted" style="font-size:var(--fs-sm)">No patterns — Generate falls back to the framework defaults.</p>` : ""}
    ${list.map(
      (p, i) => html`<div class="card">
        <div class="row"><strong style="font-size:var(--fs-sm)">Pattern ${i + 1}</strong><span class="spacer"></span>${RowDelete(() => onChange(list.filter((_, j) => j !== i)))}</div>
        ${fields.map((f) => fieldEditor(p, f, (val) => upd(i, { [f[0]]: val })))}
      </div>`,
    )}
    <button class="btn secondary sm" onClick=${() => onChange([...list, {}])}>+ Add pattern</button>
  `;
}

function RequestContextEditor({ rc, onChange }) {
  const set = (k, v) => onChange({ ...(rc || {}), [k]: v });
  return html`
    ${area("Handler param type regexes (one per line)", lines(rc?.typeRegexes), (e) => set("typeRegexes", toLines(e.target.value)), "^github.com/labstack/echo(/v\\d+)?\\.Context$")}
    ${area("Body accessors (one per line)", lines(rc?.bodyAccessors), (e) => set("bodyAccessors", toLines(e.target.value)), "Request().Body")}
  `;
}

// ResponseContextEditor edits the writer-type lists and the implicit status.
// Body transforms (envelope unwrapping) are nested per-transform structures;
// those are edited in YAML mode rather than duplicated here, and they round-trip
// untouched.
function ResponseContextEditor({ rc, onChange }) {
  const set = (k, v) => onChange({ ...(rc || {}), [k]: v });
  return html`
    ${area("Writer type regexes (one per line)", lines(rc?.writerTypeRegexes), (e) => set("writerTypeRegexes", toLines(e.target.value)), "^net/http\\.ResponseWriter$")}
    ${area("Writer-compatible type regexes (one per line)", lines(rc?.writerCompatibleTypeRegexes), (e) => set("writerCompatibleTypeRegexes", toLines(e.target.value)), "^io\\.Writer$")}
    ${area("Sink variable regexes, never the response (one per line)", lines(rc?.sinkVarRegexes), (e) => set("sinkVarRegexes", toLines(e.target.value)), "^io\\.Discard$")}
    <div class="field">
      <label class="row" style="gap:6px">
        <span>Implicit status</span>
        <${Info} text="Status the framework sends when a handler writes a body without stating one — 200 for net/http, whose first Write implies it. Leave empty for frameworks whose renderers always carry the status." />
      </label>
      <input class="input" type="number" min="100" max="599" step="1" value=${rc?.implicitStatus ?? ""}
        placeholder="200"
        onInput=${(e) => set("implicitStatus", e.target.value === "" ? 0 : parseInt(e.target.value, 10) || 0)} />
    </div>
  `;
}

function SecuritySchemes({ c }) {
  const schemes = c.securitySchemes || {};
  const names = Object.keys(schemes);
  const setSchemes = (obj) => setConfig({ securitySchemes: obj });
  const upd = (name, patch) => setSchemes({ ...schemes, [name]: { ...schemes[name], ...patch } });
  const rename = (oldN, newN) => {
    if (!newN || newN === oldN) return;
    const o = { ...schemes };
    o[newN] = o[oldN];
    delete o[oldN];
    setSchemes(o);
  };
  const del = (name) => {
    const o = { ...schemes };
    delete o[name];
    setSchemes(o);
  };
  const add = () => {
    let n = "auth";
    let i = 1;
    while (schemes[n]) n = "auth" + ++i;
    setSchemes({ ...schemes, [n]: { type: "http", scheme: "bearer" } });
  };
  return html`
    ${names.map(
      (name) => html`
        <div class="card">
          <div class="row">
            <input class="input" style="max-width:160px" value=${name} onChange=${(e) => rename(name, e.target.value.trim())} />
            <select class="input" style="max-width:150px" value=${schemes[name].type} onChange=${(e) => upd(name, { type: e.target.value })}>
              ${["http", "apiKey", "oauth2", "openIdConnect"].map((t) => html`<option value=${t}>${t}</option>`)}
            </select>
            <span class="spacer"></span>${RowDelete(() => del(name))}
          </div>
          ${schemes[name].type === "http" &&
          txt("Scheme", schemes[name].scheme, (e) => upd(name, { scheme: e.target.value }), "bearer")}
          ${schemes[name].type === "apiKey" &&
          html`<div class="row">
            ${txt("In", schemes[name].in, (e) => upd(name, { in: e.target.value }), "header")}
            ${txt("Param name", schemes[name].name, (e) => upd(name, { name: e.target.value }), "X-API-Key")}
          </div>`}
          ${schemes[name].type === "openIdConnect" &&
          txt("OpenID Connect URL", schemes[name].openIdConnectUrl, (e) => upd(name, { openIdConnectUrl: e.target.value }))}
        </div>
      `,
    )}
    <button class="btn secondary sm" onClick=${add}>+ Add scheme</button>
  `;
}

// escapeRe escapes regex metacharacters so an identity string (pkg path,
// function name) can be used as an anchored exact-match regex.
function escapeRe(s) {
  return (s || "").replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

// defaultSchemeFor returns a sensible securityScheme definition for a well-known
// scheme name, so picking it auto-creates a usable scheme.
function defaultSchemeFor(name) {
  switch (name) {
    case "basicAuth":
      return { type: "http", scheme: "basic" };
    case "apiKeyAuth":
      return { type: "apiKey", in: "header", name: "Authorization" };
    default:
      return { type: "http", scheme: "bearer", bearerFormat: "JWT" };
  }
}

// firstSchemeName extracts the scheme name from a mapping's first requirement.
function firstSchemeName(m) {
  const req = (m.schemes && m.schemes[0]) || {};
  return Object.keys(req)[0] || "";
}

// SecurityMappings edits the middleware-identity -> scheme mappings.
function SecurityMappings({ c }) {
  const maps = c.securityMappings || [];
  const set = (arr) => setConfig({ securityMappings: arr });
  const upd = (i, patch) => set(maps.map((m, j) => (j === i ? { ...m, ...patch } : m)));
  const del = (i) => set(maps.filter((_, j) => j !== i));
  const setScheme = (i, name) => upd(i, { schemes: [{ [name]: [] }] });
  // toggleSkip flips a mapping between "map to scheme" and "skip (non-auth)".
  // Skip is mutually exclusive with schemes/public, so set one and clear the other.
  const toggleSkip = (i, on) =>
    on
      ? set(maps.map((m, j) => (j === i ? { functionNameRegex: m.functionNameRegex, pkgRegex: m.pkgRegex, recvTypeRegex: m.recvTypeRegex, skip: true } : m)))
      : set(maps.map((m, j) => (j === i ? { functionNameRegex: m.functionNameRegex, pkgRegex: m.pkgRegex, recvTypeRegex: m.recvTypeRegex, schemes: [{ bearerAuth: [] }] } : m)));
  const add = () =>
    set([...maps, { functionNameRegex: "", pkgRegex: "", recvTypeRegex: "", schemes: [{ bearerAuth: [] }] }]);
  const schemeNames = Object.keys(c.securitySchemes || {});
  return html`
    ${maps.map(
      (m, i) => html`
        <div class="card">
          <div class="row">
            <strong style="font-size:var(--fs-sm)">Mapping ${i + 1}</strong>
            <span class="spacer"></span>${RowDelete(() => del(i))}
          </div>
          ${txt("Function name regex", m.functionNameRegex, (e) => upd(i, { functionNameRegex: e.target.value }), "^authMiddleware$")}
          <div class="row">
            ${txt("Package regex", m.pkgRegex, (e) => upd(i, { pkgRegex: e.target.value }), "github\\.com/me/.*")}
            ${txt("Receiver type regex", m.recvTypeRegex, (e) => upd(i, { recvTypeRegex: e.target.value }), "Handler")}
          </div>
          <label class="row" style="gap:6px;align-items:center;margin-top:6px;font-size:var(--fs-sm)">
            <input type="checkbox" checked=${!!m.skip} onChange=${(e) => toggleSkip(i, e.target.checked)} />
            Skip (non-auth middleware — emits no scheme, silences the warning)
          </label>
          ${!m.skip && html`
            <label class="lbl">Scheme</label>
            <input class="input" list="known-schemes" value=${firstSchemeName(m)} onChange=${(e) => setScheme(i, e.target.value.trim())} placeholder="bearerAuth" />
          `}
        </div>
      `,
    )}
    <datalist id="known-schemes">
      ${[...new Set([...schemeNames, "bearerAuth", "basicAuth", "apiKeyAuth"])].map((n) => html`<option value=${n}></option>`)}
    </datalist>
    <button class="btn secondary sm" onClick=${add}>+ Add mapping</button>
  `;
}

// UnresolvedMiddleware lists auth middleware that the last generation detected
// but could not map to a scheme, with a one-click picker to map each.
function UnresolvedMiddleware({ c }) {
  const s = useStore();
  const items = s.unresolvedSecurity || [];
  if (!items.length) return null;

  const mapOne = (mw, schemeName) => {
    schemeName = (schemeName || "bearerAuth").trim() || "bearerAuth";
    // Ensure the scheme exists.
    const schemes = { ...(c.securitySchemes || {}) };
    if (!schemes[schemeName]) schemes[schemeName] = defaultSchemeFor(schemeName);
    // Build an anchored mapping from the middleware identity.
    const m = { schemes: [{ [schemeName]: [] }] };
    if (mw.functionName) m.functionNameRegex = "^" + escapeRe(mw.functionName) + "$";
    if (mw.pkg) m.pkgRegex = "^" + escapeRe(mw.pkg) + "$";
    if (mw.recvType) m.recvTypeRegex = "^" + escapeRe(mw.recvType) + "$";
    setConfig({ securitySchemes: schemes, securityMappings: [...(c.securityMappings || []), m] });
    drop(mw);
  };

  // skipOne marks the middleware as known non-auth: a skip:true mapping so it is
  // no longer reported as unresolved, without assigning any scheme.
  const skipOne = (mw) => {
    const m = { skip: true };
    if (mw.functionName) m.functionNameRegex = "^" + escapeRe(mw.functionName) + "$";
    if (mw.pkg) m.pkgRegex = "^" + escapeRe(mw.pkg) + "$";
    if (mw.recvType) m.recvTypeRegex = "^" + escapeRe(mw.recvType) + "$";
    setConfig({ securityMappings: [...(c.securityMappings || []), m] });
    drop(mw);
  };

  // drop removes a middleware from the pending list; a regenerate refreshes the rest.
  const drop = (mw) => {
    const key = (x) => `${x.pkg}.${x.recvType}.${x.functionName}`;
    setState({ unresolvedSecurity: items.filter((x) => key(x) !== key(mw)) });
  };

  const label = (mw) =>
    (mw.pkg ? mw.pkg + "." : "") + (mw.recvType ? "(" + mw.recvType + ")." : "") + (mw.functionName || "?");

  return html`
    <div class="card" style="border-color:var(--warn,#b80)">
      <div class="row">
        <strong style="font-size:var(--fs-sm)">Unresolved auth middleware (${items.length})</strong>
      </div>
      <div class="muted" style="font-size:var(--fs-sm);margin:4px 0 8px">
        Detected on routes but not matched to a scheme. Pick a scheme to map each — or
        <strong>Skip</strong> the ones that aren't auth (logging, CORS, recovery, …) — then re-generate.
      </div>
      ${items.map(
        (mw) => html`
          <div class="row" style="align-items:center;gap:8px;margin-bottom:6px">
            <code style="flex:1;overflow:auto">${label(mw)}</code>
            <input class="input" style="max-width:140px" list="known-schemes" placeholder="bearerAuth"
              onKeyDown=${(e) => { if (e.key === "Enter") mapOne(mw, e.target.value); }} />
            <button class="btn secondary sm" onClick=${(e) => mapOne(mw, e.target.previousElementSibling.value)}>Map</button>
            <button class="btn ghost sm" title="Mark as non-auth middleware (skip)" onClick=${() => skipOne(mw)}>Skip</button>
          </div>
        `,
      )}
      <button class="btn sm" onClick=${() => generate()}>Re-generate with mappings</button>
    </div>
  `;
}

// TrackerLimits edits the bounds on tree expansion.
//
// They matter more than they look: a project whose call tree is bigger than the
// node budget stops expanding part-way through its routes, and the result reads as
// a working run with a short route list. gitea documents 5 paths at the default
// budget and 862 with it raised (issue #233). Blank means the default, which the
// server reports rather than the UI hardcoding numbers that would drift from Go.
function TrackerLimits() {
  const s = useStore();
  const limits = s.limits || {};
  const defaults = s.trackerDefaults || {};
  const set = (key, value) => {
    const next = { ...limits };
    const n = parseInt(value, 10);
    if (!value || isNaN(n) || n <= 0) {
      delete next[key];
    } else {
      next[key] = n;
    }
    setState({ limits: next });
  };
  const row = (key, label, help) => html`<div class="field">
    <label>${label} <${Info} text=${help} /></label>
    <input
      class="input"
      type="number"
      min="1"
      value=${limits[key] ?? ""}
      placeholder=${defaults[key] ? `default ${defaults[key]}` : "default"}
      onInput=${(e) => set(key, e.target.value)}
    />
  </div>`;

  return html`
    ${s.truncated
      ? html`<p class="muted" style="font-size:var(--fs-sm);margin:0 0 var(--sp-2);color:var(--warn)">
          The last run stopped at the ${s.nodeLimit}-node limit, so routes past that point are missing from the spec. Raise Max nodes and generate again.
        </p>`
      : ""}
    ${row("maxNodesPerTree", "Max nodes (route discovery)", "Nodes the walk that FINDS route registrations may build. Reaching it means routes are missing from the spec entirely — the one limit worth raising first on a large project.")}
    ${row("maxNodesPerRoute", "Max nodes per route", "Nodes expanded BELOW one route registration. Reaching it costs that route some detail — a schema or a body — and no other route: a named endpoint comes out less detailed rather than the spec losing endpoints.")}
    ${row("maxChildrenPerNode", "Max children per node", "How many callees one node may expand. A router that registers hundreds of routes in a single function needs this above the default.")}
    ${row("maxRecursionDepth", "Max recursion depth", "How deep a call chain may be followed through repeated frames. Deeply nested group closures need more.")}
    ${row("maxInstancesPerKey", "Max instances per key", "How many copies of one callee are expanded within a scope (roughly per handler, but per GROUP closure in practice). A response helper shared by a group exhausts this budget after that many routes, and every later route in the group silently loses its response body — raise it for a project whose groups hold many routes.")}
    ${row("maxResponseInstancesPerKey", "Max response instances per key", "The same budget as Max instances per key, applied to response helpers only. Raise it when later routes in a group lose their response bodies while requests still resolve.")}
    ${row("maxArgsPerFunction", "Max args per function", "How many arguments of one call are expanded.")}
    ${row("maxNestedArgsDepth", "Max nested arg depth", "How deep a composite argument (a struct literal holding a call holding a literal) is expanded.")}
  `;
}

// StrictMode is the UI form of --strict: pick the categories a run is held to,
// and see the last run's findings in every category. The category list comes
// from the server so it cannot drift from the engine's.
function StrictMode() {
  const s = useStore();
  const cats = s.strictCategories || [];
  const gated = gatedCategories(s.strict, cats);
  const findings = s.strictFindings || [];
  const toggle = (cat, checked) => {
    const next = new Set(gated);
    if (checked) next.add(cat);
    else next.delete(cat);
    setState({ strict: cats.filter((c) => next.has(c)) });
  };
  return html`
    <div class="row" style="flex-wrap:wrap;gap:12px;margin-bottom:8px">
      ${cats.map(
        (cat) => html`<label class="row" style="cursor:pointer;gap:6px">
          <input type="checkbox" checked=${gated.has(cat)} onChange=${(e) => toggle(cat, e.target.checked)} />
          <span>${cat}</span>
        </label>`,
      )}
    </div>
    ${findings.length === 0
      ? html`<p class="muted" style="font-size:var(--fs-sm);margin:0">${s.hasSpec ? "The last run had no strict findings." : "Generate to see findings."}</p>`
      : findings.map(
          (f) => html`<div style="font-size:var(--fs-sm);margin-bottom:4px;color:${gated.has(f.category) ? "var(--err,#e55)" : "var(--warn)"}">
            <code>${f.category}</code> ${f.detail}
          </div>`,
        )}
  `;
}

// AnalysisOptions edits the package-selection switches. An unset switch is on,
// matching the server, so only an explicit untick is ever sent as false.
function AnalysisOptions() {
  const s = useStore();
  const a = s.analysis || {};
  const set = (key, checked) => {
    const next = { ...a };
    if (checked) delete next[key];
    else next[key] = false;
    setState({ analysis: next });
  };
  const box = (key, label) => html`<label class="row" style="cursor:pointer;gap:6px;margin:0 0 6px">
    <input type="checkbox" checked=${a[key] !== false} onChange=${(e) => set(key, e.target.checked)} />
    <span>${label}</span>
  </label>`;
  return html`
    ${box("skipCGOPackages", "Skip cgo packages")}
    ${box("analyzeFrameworkDependencies", "Analyze framework dependencies")}
    ${box("autoIncludeFrameworkPackages", "Auto-include framework packages")}
    ${box("autoExcludeTests", "Auto-exclude tests")}
    ${box("autoExcludeMocks", "Auto-exclude mocks")}
  `;
}
