// Where a draft is listed (data/api/drafts.ts re-exports it). It imports nothing, so the first load can link a draft (the
// to-do rail, data/attention.svelte.ts) without pulling the write path the drafts' read and planners drive (TestFirstLoadBudget).
type Draft = { kind: string; name?: string };
// The page that lists a draft beside what it changes (kit/PendingDrafts), with the same Review and publish and Withdraw as
// Needs you, so a draft's link always opens a page that shows it (#600 M15l): a service, an offering, a golden path, an
// interface and an adapter open their own; settings open Settings, agent access and a source their part of The platform; every other
// kind (a gate, a ladder, a placement, a kind Pacto does not know yet) opens Build, which lists them.
// an offering and a golden path are changed on their Build page (#600 M16 phase 13b-2), so their drafts are listed there
const PAGE: Record<string, string> = { service: '#/services/', offering: '#/build/offer/', 'golden-path': '#/build/golden-paths/', interface: '#/interfaces/', adapter: '#/adapters/' };
const OWNER: Record<string, string> = { settings: '#/settings', 'agent-access': '#/build/path/agents', source: '#/build/path/sources' };
// R5-02: a new service started from a golden path has no page of its own until it publishes, so Build lists its draft
export const ownPage = (d: Draft & { origin?: string }) => (d.origin ? '' : d.name && PAGE[d.kind] ? PAGE[d.kind] + encodeURIComponent(d.name) : '');
export const draftHref = (d: Draft & { origin?: string }) => ownPage(d) || OWNER[d.kind] || '#/build';
// the draft kinds a page with no object of its own lists (Settings, Data sources), from OWNER
// BUILD_DRAFTS: the served drafts scope of Build's list, every kind but those another page lists (pkg/facts draftIn)
const BUILD_HOME = draftHref({ kind: '', name: '' });
export const BUILD_DRAFTS = '!' + [...Object.keys(PAGE).filter((k) => !PAGE[k].startsWith(BUILD_HOME)), ...Object.keys(OWNER)].join(',');
export const draftKindsAt = (page: string) => Object.keys(OWNER).filter((k) => OWNER[k].split('?')[0] === page);
