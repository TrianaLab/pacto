// Draws the site's diagrams at build time: release/scripts/mkdocs_mermaid_hook.py
// pipes a JSON list of {id, code} in and reads {id: {wide, tall}} back, each an
// SVG string. The reader's browser never loads Mermaid; docs/javascripts/pacto-diagram.js
// only wires boxes, arrows and the drawer on the static SVG.
//
// It runs the Mermaid the repository pins (pkg/dashboard/frontend) in the Chromium
// the repository pins (Playwright, same package), with the skin below, so labels
// are measured by a real layout engine. Colours are CSS variables, resolved by
// docs/stylesheets/pacto-diagram.css on the page, so light and dark need one drawing.
//
// A flow written left to right is drawn three ways: as written, top to bottom
// and top to bottom with each subgraph kept a stack. The desktop gets the first
// that fits its column (`wide`), the phone the first that fits a phone (`tall`).
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const FRONTEND = fileURLToPath(new URL("../../pkg/dashboard/frontend/", import.meta.url));
const { chromium } = createRequire(FRONTEND + "package.json")("playwright");
const MERMAID = FRONTEND + "node_modules/mermaid/dist/mermaid.min.js";

// The drawing area of a card at a desktop width (1440 px) and on a phone
// (390 px, divided by MIN_SCALE): the widest drawing each takes unshrunk or
// shrunk no further than MIN_SCALE.
const COLUMN = 660;
const PHONE = 465;
// Below this share of its size a 15 px label drops under 10 px: the drawing
// scrolls in its card instead of shrinking further.
const MIN_SCALE = 0.7;
// A phone drawing that still overflows is drawn again with labels wrapped this
// narrow and boxes this small: two short lines read better than a scrolled card.
const NARROW_WRAP = 220;
const NARROW_MIN = 40;

// Labels are measured at 16 px and painted at 15 px (--pd-fs): the reader's font
// is whatever their system has for the site's stack, so every label keeps about
// 6 percent of room for a wider face than the one it was measured in.
const SKIN = `
  .node .label, .nodeLabel, .nodeLabel p { font-size:var(--pd-fs, 15px); line-height:1.35; font-weight:500; color:var(--c-text); fill:var(--c-text); }
  .node.core .nodeLabel, .node.core .nodeLabel p { font-weight:650; }
  .nodeLabel .sub { display:block; font-size:calc(var(--pd-fs, 15px) - 1px); font-weight:500; color:var(--pd-k); }
  .node rect, .node path, .node polygon, .node circle, .node ellipse {
    fill:color-mix(in srgb, var(--pd-k) 9%, var(--c-surface)); stroke:var(--pd-k); stroke-width:1.5px; }
  .node.core rect, .node.core path, .node.core polygon { fill:color-mix(in srgb, var(--pd-k) 15%, var(--c-surface)); stroke-width:2px; }
  .node.unknown rect, .node.unknown path, .node.unknown polygon { stroke-dasharray:5 4; }
  g.cluster:not(.node) > rect { fill:color-mix(in srgb, var(--c-accent) 4%, var(--c-bg)); stroke:color-mix(in srgb, var(--c-accent) 14%, transparent); stroke-width:1px; }
  .cluster-label .nodeLabel, .cluster-label .nodeLabel p, .cluster-label span { font-size:var(--pd-fs, 15px); font-weight:600; font-variant:small-caps; letter-spacing:.06em; color:var(--c-text-3); }
  .flowchart-link { stroke:var(--pd-edge); stroke-width:1.5px; fill:none; }
  marker path, .arrowheadPath, .arrowMarkerPath { fill:var(--pd-edge); stroke:var(--pd-edge); }
  .edgeLabel, .edgeLabel p, .edgeLabel span { font-size:calc(var(--pd-fs, 15px) - 1px); line-height:1.3; font-weight:500; color:var(--c-text-2); background:transparent; }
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

async function launch() {
  try {
    return await chromium.launch();
  } catch (e) {
    if (!/Executable doesn't exist/.test(String(e))) throw e;
    // `npm ci --ignore-scripts` installs Playwright without its browser.
    execFileSync("npx", ["playwright", "install", "chromium"], { cwd: FRONTEND, stdio: ["ignore", 2, 2] });
    return chromium.launch();
  }
}

// Runs in the page.
async function renderAll({ items, SKIN, COLUMN, PHONE, MIN_SCALE, NARROW_WRAP, NARROW_MIN }) {
  const NS = "http://www.w3.org/2000/svg";
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: "strict",
    theme: "base",
    look: "classic",
    flowchart: { look: "classic", curve: "basis", htmlLabels: true, wrappingWidth: 220, minNodeWidth: 110, nodeSpacing: 34, rankSpacing: 40, padding: 16, diagramPadding: 12, useMaxWidth: false },
    themeVariables: { fontFamily: getComputedStyle(document.body).fontFamily, fontSize: "15px" },
    themeCSS: SKIN,
  });

  const dot = (parent, x, y) => {
    const c = document.createElementNS(NS, "circle");
    c.setAttribute("class", "pd-dot");
    c.setAttribute("cx", x); c.setAttribute("cy", y); c.setAttribute("r", 3);
    c.setAttribute("aria-hidden", "true");
    parent.appendChild(c);
  };

  // One drawing, decorated with everything that does not depend on the page's
  // details: rounded boxes, a dot on every box and labelled arrow (shown only when
  // the item has details), a pill behind each arrow label and a wide hit path per arrow.
  async function draw(id, code, narrow = false) {
    const tb = /^\s*flowchart\s+TB/m.test(code);
    const squeeze = narrow ? `    wrappingWidth: ${NARROW_WRAP}\n    minNodeWidth: ${NARROW_MIN}\n` : "";
    // ponytail: Mermaid 12 only draws curved edges when the dagre layout is named in the diagram itself.
    const { svg } = await mermaid.render(id, `---\nconfig:\n  layout: dagre\n  flowchart:\n    rankSpacing: ${tb ? 50 : 32}\n    nodeSpacing: ${tb ? (narrow ? 10 : 24) : 34}\n${squeeze}---\n` + code);
    const host = document.createElement("div");
    host.innerHTML = svg;
    document.body.appendChild(host);
    const el = host.querySelector("svg");
    const w = el.viewBox.baseVal.width;
    el.classList.add("pd-svg");
    el.setAttribute("width", Math.ceil(w));
    el.removeAttribute("style");
    el.setAttribute("style", `min-width:${Math.floor(w * MIN_SCALE)}px`);

    for (const g of el.querySelectorAll("g.node")) {
      const shape = g.querySelector("rect, path, polygon");
      if (shape && shape.tagName === "rect" && !g.querySelector(".cluster")) { shape.setAttribute("rx", 12); shape.setAttribute("ry", 12); }
      const b = g.getBBox();
      dot(g, b.x + b.width - 9, b.y + 9);
    }

    const paths = [...el.querySelectorAll("path.flowchart-link")];
    if (paths.length) {
      const layer = document.createElementNS(NS, "g");
      layer.setAttribute("class", "pd-hits");
      (el.querySelector("g.nodes") || paths[0].parentNode).parentNode.appendChild(layer);
      for (const p of paths) {
        const eid = p.dataset.id || p.id.replace(/^.*?(L_)/, "L_");
        const lab = el.querySelector(`.edgeLabel .label[data-id="${eid}"]`) || el.querySelector(`.label[data-id="${eid}"]`);
        if (lab && lab.textContent.trim()) {
          const fo = lab.querySelector("foreignObject");
          const fw = +fo.getAttribute("width"), fh = +fo.getAttribute("height");
          const pill = document.createElementNS(NS, "rect");
          pill.setAttribute("class", "pd-pill");
          pill.setAttribute("x", -9); pill.setAttribute("y", -4);
          pill.setAttribute("width", fw + 18); pill.setAttribute("height", fh + 8);
          pill.setAttribute("rx", (fh + 8) / 2);
          lab.insertBefore(pill, lab.firstChild);
          dot(lab, fw + 9, -4);
          lab.closest(".edgeLabel").classList.add("pd-edge-label");
        }
        const hit = document.createElementNS(NS, "path");
        hit.setAttribute("d", p.getAttribute("d"));
        hit.setAttribute("class", "pd-hit");
        hit.dataset.id = eid;
        layer.appendChild(hit);
      }
    }
    host.remove();
    // Coordinates to a tenth of a pixel: the curves alone are tens of kilobytes at full precision.
    const html = el.outerHTML.replace(/="([^"]*)"/g, (_, v) => `="${v.replace(/(\d\.\d)\d+/g, "$1")}"`);
    return { svg: html, w };
  }

  // Top to bottom, the members of a subgraph would share one row and overflow a
  // phone: Mermaid ignores a subgraph's own direction once its nodes link outside
  // it. Invisible links between the members keep them a stack.
  function stack(code) {
    const lines = code.split("\n");
    const out = [];
    let members = null;
    for (const line of lines) {
      if (/^\s*subgraph\b/.test(line)) members = [];
      else if (members && /^\s*end\s*$/.test(line)) {
        for (let i = 1; i < members.length; i++) out.push(`    ${members[i - 1]} ~~~ ${members[i]}`);
        members = null;
      } else if (members) {
        const m = line.match(/^\s*([A-Za-z][A-Za-z0-9]*)\s*[[({>]/);
        if (m) members.push(m[1]);
      }
      out.push(line);
    }
    return out.join("\n");
  }

  const out = {};
  for (const { id, code } of items) {
    if (!/^\s*flowchart\s+LR/m.test(code)) {
      const d = await draw(`${id}t`, code);
      out[id] = { wide: null, tall: d.svg, widths: [d.w] };
      continue;
    }
    const tb = code.replace(/^(\s*flowchart)\s+LR/m, "$1 TB");
    const wide = await draw(`${id}w`, code);
    const plain = await draw(`${id}t`, tb);
    const stacked = tb.includes("subgraph") ? await draw(`${id}s`, stack(tb)) : plain;
    // A phone takes the narrowest drawing, packed tighter only when none fits; a
    // desktop takes the left-to-right one when it fits.
    const narrow = await draw(`${id}n`, tb, true);
    const narrowStacked = tb.includes("subgraph") ? await draw(`${id}m`, stack(tb), true) : narrow;
    const narrowest = (ds) => ds.reduce((a, b) => (b.w < a.w ? b : a));
    const roomy = narrowest([plain, stacked, wide]);
    const phone = roomy.w <= PHONE ? roomy : narrowest([roomy, narrow, narrowStacked]);
    const desk = wide.w <= COLUMN ? wide : plain.w <= COLUMN ? plain : phone;
    out[id] = { wide: desk === phone ? null : desk.svg, tall: phone.svg, widths: [wide.w, plain.w, stacked.w, narrow.w, narrowStacked.w] };
  }
  return out;
}

const items = JSON.parse(readFileSync(0, "utf8"));
const browser = await launch();
try {
  const page = await browser.newPage();
  // The site's text stack (Material's fallbacks after Inter), and the measuring size.
  await page.setContent(`<!doctype html><html><head><style>:root{--pd-fs:16px}
    body{font-family:Inter,-apple-system,BlinkMacSystemFont,Helvetica,Arial,sans-serif}</style></head><body></body></html>`);
  await page.addScriptTag({ path: MERMAID });
  process.stdout.write(JSON.stringify(await page.evaluate(renderAll, { items, SKIN, COLUMN, PHONE, MIN_SCALE, NARROW_WRAP, NARROW_MIN })));
} finally {
  await browser.close();
}
