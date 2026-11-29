/* Pacto diagram component: the one renderer for every diagram on the site.
 *
 * Authored as a ```mermaid fence whose first line after the diagram type may be
 * `%% caption: One line.`; release/scripts/mkdocs_mermaid_hook.py turns the fence into
 *   <figure class="pd-card">
 *     <pre class="pd-mermaid"><code>flowchart LR ... node:::kind ...</code></pre>
 *     <figcaption>One line.</figcaption>
 *   </figure>
 * and this script draws it with the pinned Mermaid runtime, in the light DOM, so the
 * site's colour tokens reach the drawing and the drawing can be made interactive.
 * Optional details for boxes and arrows follow the figure:
 *   <div class="pd-details" hidden>
 *     <section data-for="registry" data-kicker="Source"> <h3>Registry</h3> ... </section>
 *     <section data-for="registry-to-graph" data-kicker="Feeds the graph" data-tone="bad"> ... </section>
 *   </div>
 *
 * A node's key is its Mermaid id; an arrow's key is "<from>-to-<to>". Ids use letters
 * and digits only, so Mermaid's generated edge ids (L_from_to_0) parse back. The key is
 * also the URL hash of the open drawer. Colours live in CSS variables (pacto-diagram.css)
 * so the palette toggle needs no re-render.
 */
(function () {
  "use strict";

  // The diagram skin, handed to Mermaid as themeCSS so it is present while Mermaid
  // measures labels (sizes match) and wins over Mermaid's own rules (it comes last).
  const SKIN = `
    .node .label, .nodeLabel, .nodeLabel p { font-size:15px; line-height:1.35; font-weight:500; color:var(--c-text); fill:var(--c-text); }
    .node.core .nodeLabel, .node.core .nodeLabel p { font-weight:650; }
    .nodeLabel .sub { display:block; font-size:14px; font-weight:500; color:var(--pd-k); }
    .node rect, .node path, .node polygon, .node circle, .node ellipse {
      fill:color-mix(in srgb, var(--pd-k) 9%, var(--c-surface)); stroke:var(--pd-k); stroke-width:1.5px; }
    .node.core rect, .node.core path, .node.core polygon { fill:color-mix(in srgb, var(--pd-k) 15%, var(--c-surface)); stroke-width:2px; }
    .node.unknown rect, .node.unknown path, .node.unknown polygon { stroke-dasharray:5 4; }
    g.cluster:not(.node) > rect { fill:color-mix(in srgb, var(--c-accent) 4%, var(--c-bg)); stroke:color-mix(in srgb, var(--c-accent) 14%, transparent); stroke-width:1px; }
    .cluster-label .nodeLabel, .cluster-label .nodeLabel p, .cluster-label span { font-size:15px; font-weight:600; font-variant:small-caps; letter-spacing:.06em; color:var(--c-text-3); }
    .flowchart-link { stroke:var(--pd-edge); stroke-width:1.5px; fill:none; }
    marker path, .arrowheadPath, .arrowMarkerPath { fill:var(--pd-edge); stroke:var(--pd-edge); }
    .edgeLabel, .edgeLabel p, .edgeLabel span { font-size:14px; line-height:1.3; font-weight:500; color:var(--c-text-2); background:transparent; }
    .labelBkg { background:transparent; padding:0; }
    .edgeLabel rect.pd-pill { opacity:1; background:none; fill:color-mix(in srgb, var(--pd-k) 7%, var(--c-surface)); stroke:color-mix(in srgb, var(--pd-k) 40%, var(--c-border)); stroke-width:1px; }
    .pd-edge-label { --pd-k:var(--c-text-3); }
    .pd-edge-label.tone-bad { --pd-k:var(--c-err); }
    .pd-edge-label.tone-ok { --pd-k:var(--c-ok); }
    .pd-edge-label.tone-gate { --pd-k:var(--c-warn); }
    .pd-edge-label.tone-bad p, .pd-edge-label.tone-ok p, .pd-edge-label.tone-gate p { color:color-mix(in srgb, var(--pd-k) 82%, var(--c-text)); }
    .pd-edge-label.is-hot rect.pd-pill { stroke:var(--c-accent); stroke-width:1.5px; }
    .edgeLabel p { margin:0; }
    .node .label-container { filter:none; }
  `;

  const NARROW = matchMedia("(max-width: 640px)");
  const MIN_SCALE = 0.7;
  const KINDS = ["actor", "agent", "service", "core", "registry", "cluster", "gate", "stage", "external", "bad", "unknown"];
  const SVGNS = "http://www.w3.org/2000/svg";
  const items = new Map(); // key -> {el, kind, label, details}
  let drawer, lastTrigger = null, openKey = null, seq = 0, wired = false;

  function details(key) {
    return document.querySelector(`.pd-details section[data-for="${CSS.escape(key)}"]`);
  }

  function config() {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      theme: "base",
      look: "classic",
      flowchart: { look: "classic", theme: "base", curve: "basis", htmlLabels: true, wrappingWidth: 220, minNodeWidth: 110, nodeSpacing: 34, rankSpacing: 40, padding: 16, diagramPadding: 12, useMaxWidth: false },
      themeVariables: { fontFamily: getComputedStyle(document.body).fontFamily, fontSize: "15px" },
      themeCSS: SKIN,
    });
  }

  async function draw(pre, code) {
    const tb = /^\s*flowchart\s+TB/m.test(code);
    // ponytail: Mermaid 12 only draws curved edges when the dagre layout is named in the diagram itself.
    const { svg } = await mermaid.render(`pd-${++seq}`, `---\nconfig:\n  layout: dagre\n  flowchart:\n    rankSpacing: ${tb ? 50 : 32}\n---\n` + code);
    let host = pre.nextElementSibling;
    if (!host || !host.classList.contains("pd-canvas")) {
      host = document.createElement("div");
      host.className = "pd-canvas";
      pre.after(host);
    }
    host.innerHTML = svg;
    const el = host.querySelector("svg");
    return { host, el, w: el.viewBox.baseVal.width };
  }

  async function renderAll() {
    items.clear();
    for (const pre of document.querySelectorAll(".pd-mermaid")) {
      const src = pre.dataset.src || (pre.dataset.src = pre.textContent.trim());
      // Turned top to bottom, a subgraph's own TB stack turns too, so it stays a stack.
      const tb = /^\s*flowchart\s+LR/m.test(src)
        ? src.replace(/^(\s*flowchart)\s+LR/m, "$1 TB").replace(/^(\s*direction)\s+TB\s*$/gm, "$1 LR")
        : src;
      // Left to right when it fits the card at full size, else top to bottom.
      let r = await draw(pre, NARROW.matches ? tb : src);
      if (!NARROW.matches && tb !== src && r.w > r.host.clientWidth) r = await draw(pre, tb);
      enhance(r.el);
      // Still too wide: shrink, but never below MIN_SCALE, so a 15 px label stays
      // above 10 px. Past that the drawing scrolls inside the card.
      const fit = Math.max(MIN_SCALE, Math.min(1, r.host.clientWidth / r.w));
      if (fit < 1) r.el.setAttribute("width", Math.floor(r.w * fit));
      r.host.scrollLeft = (r.host.scrollWidth - r.host.clientWidth) / 2;
    }
  }

  function bboxIn(el, parent) {
    // getBBox is local to el; node shapes sit at the node group's origin.
    const b = el.getBBox();
    return { x: b.x, y: b.y, w: b.width, h: b.height };
  }

  function dot(parent, x, y) {
    const c = document.createElementNS(SVGNS, "circle");
    c.setAttribute("class", "pd-dot");
    c.setAttribute("cx", x); c.setAttribute("cy", y); c.setAttribute("r", 3);
    c.setAttribute("aria-hidden", "true");
    parent.appendChild(c);
  }

  function enhance(svg) {
    svg.classList.add("pd-svg");
    const w = svg.viewBox.baseVal.width;
    svg.setAttribute("width", Math.ceil(w));
    svg.removeAttribute("style");

    // Boxes, in document order: they come first in the tab order.
    for (const g of svg.querySelectorAll("g.node")) {
      const m = (g.id || "").match(/flowchart-([A-Za-z0-9]+)-\d+$/);
      if (!m) continue;
      const shape = g.querySelector("rect, path, polygon");
      if (shape && shape.tagName === "rect" && !g.querySelector(".cluster")) { shape.setAttribute("rx", 12); shape.setAttribute("ry", 12); }
      const key = m[1], d = details(key);
      if (!d) continue;
      const kind = KINDS.find((k) => g.classList.contains(k)) || "service";
      const label = textOf(g);
      const b = bboxIn(g);
      dot(g, b.x + b.w - 9, b.y + 9);
      wire(g, key, kind, `${label}. ${d.dataset.kicker || ""}`.trim());
    }

    // Arrows: a wide transparent twin of each path, in one layer after the boxes, so
    // the tab order is boxes then arrows and a thin line is easy to hit.
    const paths = [...svg.querySelectorAll("path.flowchart-link")];
    if (!paths.length) return;
    const layer = document.createElementNS(SVGNS, "g");
    layer.setAttribute("class", "pd-hits");
    const nodes = svg.querySelector("g.nodes") || paths[0].parentNode;
    nodes.parentNode.appendChild(layer);
    for (const p of paths) {
      const id = p.dataset.id || p.id.replace(/^.*?(L_)/, "L_");
      const m = id.match(/L_([A-Za-z0-9]+)_([A-Za-z0-9]+)_\d+$/);
      if (!m) continue;
      const key = `${m[1]}-to-${m[2]}`, d = details(key);
      const tone = (d && d.dataset.tone) || "";
      if (tone) p.classList.add(`tone-${tone}`);
      const lab = svg.querySelector(`.edgeLabel .label[data-id="${id}"]`) || svg.querySelector(`.label[data-id="${id}"]`);
      let pill = null;
      if (lab && lab.textContent.trim()) {
        const fo = lab.querySelector("foreignObject");
        const fw = +fo.getAttribute("width"), fh = +fo.getAttribute("height");
        pill = document.createElementNS(SVGNS, "rect");
        pill.setAttribute("class", `pd-pill${tone ? " tone-" + tone : ""}`);
        pill.setAttribute("x", -9); pill.setAttribute("y", -4);
        pill.setAttribute("width", fw + 18); pill.setAttribute("height", fh + 8);
        pill.setAttribute("rx", (fh + 8) / 2);
        lab.insertBefore(pill, lab.firstChild);
        if (d) dot(lab, fw + 9, -4);
        lab.closest(".edgeLabel").classList.add("pd-edge-label", ...(tone ? [`tone-${tone}`] : []));
      }
      // Every labelled arrow gets its pill; only an arrow with details is clickable.
      if (!d) continue;
      const hit = document.createElementNS(SVGNS, "path");
      hit.setAttribute("d", p.getAttribute("d"));
      hit.setAttribute("class", "pd-hit");
      layer.appendChild(hit);
      const from = labelOf(svg, m[1]), to = labelOf(svg, m[2]);
      const text = lab ? lab.textContent.trim() : "";
      wire(hit, key, "edge", `Arrow from ${from} to ${to}${text ? ": " + text : ""}`, [p, lab && lab.closest(".edgeLabel")]);
      if (lab) {
        const le = lab.closest(".edgeLabel");
        le.addEventListener("click", () => open(key, hit));
        le.addEventListener("mouseenter", () => hot([p, le, hit], true));
        le.addEventListener("mouseleave", () => hot([p, le, hit], false));
      }
    }
  }

  function textOf(g) {
    const l = g.querySelector(".nodeLabel");
    return (l ? l.innerText : g.textContent).trim().replace(/\s+/g, " ");
  }

  function labelOf(svg, key) {
    const g = [...svg.querySelectorAll("g.node")].find((n) => new RegExp(`flowchart-${key}-\\d+$`).test(n.id));
    return g ? textOf(g) : key;
  }

  function hot(els, on) {
    els.forEach((e) => e && e.classList.toggle("is-hot", on));
  }

  function wire(el, key, kind, name, partners = []) {
    el.classList.add("pd-item");
    el.setAttribute("tabindex", "0");
    el.setAttribute("role", "button");
    el.setAttribute("aria-label", name);
    el.setAttribute("aria-haspopup", "dialog");
    el.dataset.key = key;
    items.set(key, { el, kind, partners });
    el.addEventListener("click", () => open(key, el));
    el.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") { e.preventDefault(); open(key, el); }
    });
    if (partners.length) {
      el.addEventListener("mouseenter", () => hot(partners, true));
      el.addEventListener("mouseleave", () => hot(partners, false));
      el.addEventListener("focus", () => hot(partners, true));
      el.addEventListener("blur", () => hot(partners, false));
    }
  }

  function buildDrawer() {
    drawer = document.createElement("div");
    drawer.className = "pd-drawer";
    drawer.setAttribute("role", "dialog");
    drawer.setAttribute("aria-modal", "false");
    drawer.setAttribute("aria-labelledby", "pd-title");
    drawer.inert = true;
    drawer.innerHTML = `
      <div class="pd-sheet md-typeset">
        <span class="pd-grip" aria-hidden="true"></span>
        <button type="button" class="pd-close" aria-label="Close details">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>
        </button>
        <p class="pd-kicker"><span class="pd-swatch" aria-hidden="true"></span><span class="pd-kicker-text"></span></p>
        <h2 id="pd-title" class="pd-title" tabindex="-1"></h2>
        <div class="pd-body"></div>
      </div>`;
    document.body.appendChild(drawer);
    drawer.querySelector(".pd-close").addEventListener("click", () => close(true));
  }

  function open(key, trigger, fromHash) {
    const it = items.get(key), d = details(key);
    if (!it || !d) return;
    if (openKey && items.get(openKey)) items.get(openKey).el.classList.remove("is-open");
    hot((items.get(openKey) || {}).partners || [], false);
    openKey = key;
    lastTrigger = trigger || it.el;
    it.el.classList.add("is-open");
    hot(it.partners, true);
    drawer.dataset.kind = it.kind;
    drawer.dataset.tone = d.dataset.tone || "";
    drawer.querySelector(".pd-kicker-text").textContent = d.dataset.kicker || "";
    const h = d.querySelector("h3");
    drawer.querySelector(".pd-title").textContent = h ? h.textContent : key;
    const body = drawer.querySelector(".pd-body");
    body.innerHTML = "";
    for (const c of d.children) if (c !== h) body.appendChild(c.cloneNode(true));
    drawer.inert = false;
    drawer.classList.add("is-open");
    drawer.querySelector(".pd-sheet").scrollTop = 0;
    if (location.hash.slice(1) !== key) history.replaceState(null, "", `#${key}`);
    if (!fromHash) drawer.querySelector(".pd-title").focus({ preventScroll: true });
    try { localStorage.setItem("pd-hint-seen", "1"); } catch (e) { /* private mode */ }
    document.querySelectorAll(".pd-hint").forEach((n) => n.classList.add("is-done"));
  }

  function close(returnFocus) {
    if (!openKey) return;
    const it = items.get(openKey);
    if (it) { it.el.classList.remove("is-open"); hot(it.partners, false); }
    const focusWasInside = drawer.contains(document.activeElement);
    drawer.classList.remove("is-open");
    drawer.inert = true;
    openKey = null;
    history.replaceState(null, "", location.pathname + location.search);
    if ((returnFocus || focusWasInside) && lastTrigger && lastTrigger.isConnected) lastTrigger.focus({ preventScroll: true });
  }

  function addHints() {
    let seen = false;
    try { seen = localStorage.getItem("pd-hint-seen") === "1"; } catch (e) { /* private mode */ }
    if (seen) return;
    document.querySelectorAll(".pd-card").forEach((card) => {
      if (card.querySelector(".pd-hint")) return;
      const p = document.createElement("p");
      p.className = "pd-hint";
      p.textContent = "Select a box or arrow for details";
      card.querySelector("figcaption").before(p);
    });
  }

  // Runs on the first load and again after every instant navigation, which swaps
  // the page content and leaves the window standing.
  async function page() {
    if (openKey) close(false);
    if (!drawer || !drawer.isConnected) buildDrawer();
    if (!document.querySelector(".pd-mermaid")) return;
    await document.fonts.ready;
    config();
    await renderAll();
    if (document.querySelector(".pd-details")) addHints();
    document.documentElement.classList.add("pd-ready");
    if (location.hash) open(decodeURIComponent(location.hash.slice(1)), null, true);
  }

  function start() {
    if (wired) return;
    wired = true;
    if (window.document$) window.document$.subscribe(() => { page(); });
    else page();
    document.addEventListener("keydown", (e) => { if (e.key === "Escape" && openKey) close(true); });
    document.addEventListener("pointerdown", (e) => {
      if (!openKey || drawer.contains(e.target) || e.target.closest(".pd-item, .pd-edge-label")) return;
      close(false);
    });
    window.addEventListener("hashchange", () => {
      const k = decodeURIComponent(location.hash.slice(1));
      if (items.has(k)) open(k, null, true); else close(false);
    });
    NARROW.addEventListener("change", async () => {
      const k = openKey;
      if (k) close(false);
      await renderAll();
      if (k) open(k, null, true);
    });
  }

  if (typeof mermaid === "undefined") return;
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
