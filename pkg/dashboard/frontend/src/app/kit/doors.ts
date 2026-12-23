// RC25 (audit r3 W33, B1), the builder door registry: every link or navigation into the service builder is built here,
// from the intent it opens with and the origin it was opened from, so the builder always opens on that intent, keeps the
// shell as the person left it, names the origin in its trail and returns there on Done and after a removal. views/arrives/doors.test.ts
// greps every source file for a builder address written by hand and fails on one.
// intent: svc edits that service in place on its page (?edit=1); every other key is passed as it is (add, find, gp,
// adopt, declare, through, try, preview, env, focus, field, upgrade, cve); an empty value is left out
// origin: where the person opened it from, said in the trail and the way back (from=<origin>); the builder's own home
// (Build for a new service, the service page for an edit) is never written
export const BUILDER_ORIGINS = {
  build: ['Build', '#/build'],
  offerings: ['Offerings', '#/offerings?tab=start'],
  catalog: ['The catalog', '#/build/catalog'],
  home: ['Home', '#/'],
  delivery: ['Delivery', '#/delivery'],
  vulnerabilities: ['Vulnerabilities', '#/?show=all&lens=security'],
  services: ['Services', '#/?group=domain'],
} as const satisfies Record<string, readonly [string, string]>;
// (service:<name>: that service's page, the declare door of a service nobody declared)
export type BuilderOrigin = keyof typeof BUILDER_ORIGINS | `service:${string}`;
export type BuilderIntent = { svc?: string } & Record<string, string | undefined>;
export function builderHref(intent: BuilderIntent = {}, origin?: BuilderOrigin): string {
  const { svc, ...rest } = intent;
  const q = new URLSearchParams(svc ? { edit: '1' } : {});
  for (const [k, v] of Object.entries(rest)) if (v) q.set(k, v);
  if (origin && origin !== 'build' && !svc) q.set('from', origin);
  return (svc ? `#/services/${encodeURIComponent(svc)}` : '#/build/service') + (q.size ? '?' + q : '');
}
// builderOrigin: the origin a builder address names, as [label, href]; a service's Edit returns to the service page
export function builderOrigin(from: string | null | undefined, svc = ''): readonly [string, string] {
  const s = svc || (from?.startsWith('service:') ? from.slice(8) : '');
  if (s) return [s, `#/services/${encodeURIComponent(s)}`];
  return BUILDER_ORIGINS[(from ?? '') as keyof typeof BUILDER_ORIGINS] ?? BUILDER_ORIGINS.build;
}
// builderFolds: the one sidebar rule of the builder (audit r3 W33, W31): below FOLD_W every builder address, a new
// service's and a service's Edit alike, folds the sidebar to icons so the drawing keeps its width; no other page folds it
export const FOLD_W = 1600;
export const builderFolds = (hash: string, width: number): boolean => width < FOLD_W && (/^#\/build\/service\/?(\?|$)/.test(hash) || /^#\/services\/[^/?]+\?(.*&)?edit=1(&|$)/.test(hash));
// the page a builder address's sidebar section is read from: its origin's, '' for the New service door itself
// R4-29/R4-34 (RC25): a create flow (#/build/new) opened from another section (back=#/settings/agents: the agent access
// wizard, whose one home is Settings › Agents) keeps that section marked, as its trail names it; else Build
export const builderNavPath = (hash: string): string => {
  const q = new URLSearchParams(hash.split('?')[1] ?? '');
  if (/^#?\/?build\/new\/?(\?|$)/.test(hash)) { const b = q.get('back') ?? ''; return b.startsWith('#/') ? b.slice(2).split('?')[0] || 'build' : 'build'; }
  const f = q.get('from') ?? ''; return f && f !== 'build' ? builderOrigin(f)[1].slice(1).split('?')[0] : '';
};

// RC56 (audit r3 W37, B7), the one compare view: what changed between two revisions of a contract is read in one place,
// the contract page's Compare two revisions (AggDiff, ?compare=a..b), and every other place that compares revisions
// (Changes, a decision, the old Check a change address) links there with compareHref. views/changes/compare.test.ts fails on a second
// renderer of a revision diff and on a compare address written by hand.
export const COMPARE_VIEW = 'Compare two revisions';
export const compareHref = (svc: string, a = '', b = '') => `#/services/${encodeURIComponent(svc)}/contract${a && b ? `?compare=${encodeURIComponent(a)}..${encodeURIComponent(b)}` : ''}`;
