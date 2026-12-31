// stepGates(p, ladders): each served ladder's gates by step ("from>to"), keyed by ladder id, read by the product's one reader
// of a step's gates (window.stepGates: stepGates, the fact ladder.checks), the reader the Delivery map's markers, ports and
// panels draw, since a served ladder carries none (e4ec1199ef). A detector that read lmModel()'s ladders for their gates read
// undefined: dlv-prov threw on l.gates['prod-canary>prod'] (map-gates.test.mjs holds every job to this reading). A step the
// fact cannot tell reads [] here and is named in unknown.
export const stepGates = (p, ladders) => p.evaluate(async (L) => { const out = {}, unknown = []; for (const l of L) { out[l.id] = {}; for (let i = 1; i < l.path.length; i++) { const k = `${l.path[i - 1]}>${l.path[i]}`; const r = await window.stepGates(l.name, l.path[i - 1], l.path[i]); if (r.state === 'known') out[l.id][k] = r.gates; else unknown.push(`${l.id} ${k}`); } } return { gates: out, unknown }; }, ladders.map((l) => ({ id: l.id, name: l.name, path: l.path })));
