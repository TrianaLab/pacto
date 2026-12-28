// bootParam reads a boot switch (live, as, theme) through the one reader of the host switches, public/host.js
// (__pactoHostParam: the address's query, else the hash's query, so #/?live=0 opens the same dashboard as ?live=0, U01).
// The page loads that file before its own module, as the browser demo's boot.js does: neither parses the address itself.
type HostReader = (name: string, loc?: { search: string; hash: string }) => string | null;
export function bootParam(name: string, loc?: { search: string; hash: string }): string | null {
  const read = (globalThis as { __pactoHostParam?: HostReader }).__pactoHostParam;
  if (!read) throw new Error('public/host.js is not on the page: it reads the host switches before the dashboard starts');
  return read(name, loc);
}

// fixture (RC23): the fleet this tab runs, as the browser demo's boot.js parsed it from the address (window.__pactoFixture,
// the one parser of the fixture switches: scale, state and their spellings). The page never parses the address for it, so
// no alias can read differently here, and navigating never changes it. id: the fleet's identity ('' the usual fleet), which
// files the drafts per fleet; scale: the large fleet asked for ('' none); usual: the address query of the usual fleet.
// Outside the demo there is none: the usual fleet.
export type Fixture = { id: string; scale: string; usual: string };
export const fixture = (): Fixture => (globalThis as { __pactoFixture?: Fixture }).__pactoFixture ?? { id: '', scale: '', usual: '' };
