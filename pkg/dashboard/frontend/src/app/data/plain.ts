// R9-06 (RC75): plain is the one rule a draft, a plan or a write body passes at the store boundary: a JSON copy, so a
// reactive proxy (which structuredClone refuses: "#<Object> could not be cloned") or a value no request carries never
// reaches a clone, the draft store or a post. undefined stays undefined (an optional positional argument). It imports
// nothing, so every module of the boundary (write.ts, draftStore.ts, blockFlow, flows/mapPatch.ts) can read it.
export const plain = <T>(v: T): T => (v === undefined ? v : (JSON.parse(JSON.stringify(v)) as T));
