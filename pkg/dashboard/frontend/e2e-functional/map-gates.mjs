// mapGates(p): each ladder's gates by step ("from>to"), keyed by ladder id, read once from the platform map (MapLadder.gates,
// window.platformMap), the one reading of a step's gates since a served ladder carries none (e4ec1199ef). A detector that
// reads lmModel()'s ladders for their gates read undefined: dlv-prov threw on l.gates['prod-canary>prod'] (map-gates.test.mjs
// holds every job to this reading). null when the map could not be read.
export const mapGates = (p) => p.evaluate(async () => { const m = await window.platformMap?.().catch(() => null); return m ? Object.fromEntries(m.ladders.map((l) => [l.id, l.gates || {}])) : null; });
