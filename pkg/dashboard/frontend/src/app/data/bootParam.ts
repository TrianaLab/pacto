// bootParam reads a boot switch (live, as, theme, scale) from the address's query or, when a person put it after the hash
// (#/?scale=1000), from the hash's query: both forms open the same dashboard (unified audit round 1, U01). The browser
// demo's boot.js reads its own switches the same way (bootParam there); bootParam.test.ts keeps the two in step.
export function bootParam(name: string, loc: { search: string; hash: string } = location): string | null {
  const q = new URLSearchParams(loc.search);
  if (q.has(name)) return q.get(name);
  const i = loc.hash.indexOf('?');
  return i < 0 ? null : new URLSearchParams(loc.hash.slice(i + 1)).get(name);
}
