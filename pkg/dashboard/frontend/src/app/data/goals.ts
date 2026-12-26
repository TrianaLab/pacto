// The goal-page registry (round 3 W19, RC49): each goal a person has has one page, and every place that knows the object
// links to it through goalHref. A second address for the same goal redirects to the first (router REDIRECTS), and
// goals.test.ts fails a goal with no page or a page that two goals share. The palette indexes the registry, so each goal is
// findable by its words.
export type Goal = { id: string; title: string; href: string; words: string };
export const GOALS: readonly Goal[] = [
  { id: 'my-requests', title: 'Your requests', href: '#/offerings/requests', words: 'your requests my requests requested offerings database cache follow until ready request status' },
  { id: 'add-offering', title: 'Add an offering to a service', href: '#/offerings', words: 'add database cache queue request offering' },
  { id: 'start-service', title: 'Start a new service', href: '#/offerings?tab=start', words: 'new service golden path template start' },
  { id: 'decide', title: 'Decide what waits for you', href: '#/delivery', words: 'decide approve reject promotion waiting' },
  { id: 'audit', title: 'Who changed what', href: '#/audit', words: 'audit log who changed approved history events' },
  { id: 'metrics', title: 'Delivery figures', href: '#/metrics', words: 'metrics promotions lead time change failure rate' },
];
export const goalHref = (id: string): string => {
  const g = GOALS.find((x) => x.id === id);
  if (!g) throw new Error(`goal ${id} is not in the goal registry (data/goals.ts)`);
  return g.href;
};
