// Records what the 3D mockup copy's isometric library draws (#600 M15e): for every case in src/app/iso/iso.fixtures.json,
// build the case's scene with the copy's own ladderStack (a stack case) or take its scene as it is (a scene case), lay it
// out with the copy's scene() and store the markup inside its <g class="vp">. iso.test.ts mounts IsoStage on the same
// input and compares. The library needs no browser: its IIFE is evaluated with a stand-in window.
//
//   node scripts/iso-fixtures.mjs <452-post-C-dashboard.iso3d-explore.html> [src/app/iso/iso.fixtures.json]
import { readFileSync, writeFileSync } from 'node:fs';

const [mockup, file = 'src/app/iso/iso.fixtures.json'] = process.argv.slice(2);
if (!mockup) throw new Error('usage: node scripts/iso-fixtures.mjs <iso3d mockup html> [fixtures json]');
const html = readFileSync(mockup, 'utf8');
const start = html.indexOf("'use strict';\n(() => {\n  /* ── Projection");
const end = html.indexOf('  window.ISO = {', start);
if (start < 0 || end < 0) throw new Error('the isometric library was not found in the mockup copy');
const window = {};
// a stand-in document for the copy's label measure: each text draws its per-character width by the label it stands for
// (12px name 6.9, 10.5px kind line 5.9, 11px conduit label 6.1, 11.5px flag 6.6), as iso.test.ts measures
const PER = (e) => (e.class === 'k' ? 5.9 : e.parent?.class === 'lb' ? 6.1 : /iso-flag/.test(e.parent?.class ?? '') ? 6.6 : 6.9);
const node = () => ({ isConnected: true, setAttribute(k, v) { this[k] = v; }, append(c) { c.parent = this; }, textContent: '', getComputedTextLength() { return this.textContent.length * PER(this); } });
const document = { body: node(), createElementNS: () => node() };
const lib = new Function('window', 'matchMedia', 'document', `${html.slice(start, end)}  window.ISO = { scene, ladderStack, pack };\n})();`);
lib(window, () => ({ matches: false }), document);
const { scene, ladderStack } = window.ISO;
const cases = JSON.parse(readFileSync(file, 'utf8'));
for (const [id, c] of Object.entries(cases)) {
  let sc;
  if (c.stack) {
    const nodes = [], plats = [], edges = []; const add = (o) => { o.id = nodes.length; nodes.push(o); return o; };
    ladderStack({ add, plats, edges, ...structuredClone(c.stack) });
    sc = { nodes, plats, edges, label: id };
  } else sc = { ...structuredClone(c.scene), label: id };
  const svg = scene(sc).svg;
  const a = svg.indexOf('<g class="vp">') + '<g class="vp">'.length;
  c.vb = svg.match(/viewBox="([^"]+)"/)[1];
  c.html = svg.slice(a, svg.lastIndexOf('</g></svg>'));
  if (!c.html) throw new Error(`${id}: nothing drawn`);
}
writeFileSync(file, JSON.stringify(cases, null, 1) + '\n');
