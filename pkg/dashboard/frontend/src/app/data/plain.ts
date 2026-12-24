// R9-06 (RC75): plain is the one rule a draft, a plan or a write body passes at the store boundary: a JSON copy, so a
// reactive proxy (which structuredClone refuses: "#<Object> could not be cloned") or a value no request carries never
// reaches a clone, the draft store or a post. undefined stays undefined (an optional positional argument). It imports
// nothing, so every module of the boundary (write.ts, draftStore.ts, blockFlow, flows/mapPatch.ts) can read it.
export const plain = <T>(v: T): T => (v === undefined ? v : (JSON.parse(JSON.stringify(v)) as T));
// R11-06 (RC64): canon is the one comparison of two documents: JSON with every object's keys sorted, so a document a server
// wrote with its keys in another order (Go marshals maps sorted: {"default":true,"ladder":"main"}) equals the same
// document the editor builds ({ladder:'main', default:true}). Arrays keep their order. same compares through it.
export const canon = (v: unknown): string => JSON.stringify(v, (_k, x) => (x && typeof x === 'object' && !Array.isArray(x) ? Object.fromEntries(Object.keys(x).sort().map((k) => [k, (x as Record<string, unknown>)[k]])) : x)) ?? 'undefined';
export const same = (a: unknown, b: unknown): boolean => canon(a) === canon(b);
