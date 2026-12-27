// bootParam reads a boot switch (live, as, theme) from the address's query or, when a person put it after the hash
// (#/?live=0), from the hash's query: both forms open the same dashboard (unified audit round 1, U01). The browser
// demo's boot.js reads its own switches the same way (bootParam there); bootParam.test.ts keeps the two in step.
export function bootParam(name: string, loc: { search: string; hash: string } = location): string | null {
  const q = new URLSearchParams(loc.search);
  if (q.has(name)) return q.get(name);
  const i = loc.hash.indexOf('?');
  return i < 0 ? null : new URLSearchParams(loc.hash.slice(i + 1)).get(name);
}

// fixture (RC23): the fleet this tab runs, as the browser demo's boot.js parsed it from the address (window.__pactoFixture,
// the one parser of the fixture switches: scale, state and their spellings). The page never parses the address for it, so
// no alias can read differently here, and navigating never changes it. id: the fleet's identity ('' the usual fleet), which
// files the drafts per fleet; scale: the large fleet asked for ('' none); usual: the address query of the usual fleet.
// Outside the demo there is none: the usual fleet.
export type Fixture = { id: string; scale: string; usual: string };
export const fixture = (): Fixture => (globalThis as { __pactoFixture?: Fixture }).__pactoFixture ?? { id: '', scale: '', usual: '' };
