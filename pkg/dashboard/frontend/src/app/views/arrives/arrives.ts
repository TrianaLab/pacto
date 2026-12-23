// The code-editor helpers for the builder paths (#600, M12d).

// fcSize: the editor's textarea grows with its text, so the highlighted layer under it never scrolls apart from it.
export const fcSize = (t: HTMLTextAreaElement | null) => { if (!t) return; t.style.blockSize = 'auto'; t.style.blockSize = Math.max(240, t.scrollHeight + 2) + 'px'; };

// audit r3 W18: the one definition of a golden path, read by every page that names one (the builder's start list, Build's
// catalog, the golden path's own page and Offerings)
export const GP_IS = 'A golden path is a ready template for a new service, with the offerings and policies it needs, kept by your platform team.';

// RC25 (audit r3 W33, B1), the builder door registry: every link or navigation into the service builder is built here,
// from the intent it opens with and the origin it was opened from, so the builder always opens on that intent, keeps the
// shell as the person left it, names the origin in its trail and returns there on Done and after a removal. doors.test.ts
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
  vulnerabilities: ['Vulnerabilities', '#/vulnerabilities'],
  services: ['Services', '#/services'],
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
// the page a builder address's sidebar section is read from: its origin's, '' for the New service door itself
export const builderNavPath = (hash: string): string => { const f = new URLSearchParams(hash.split('?')[1] ?? '').get('from') ?? ''; return f && f !== 'build' ? builderOrigin(f)[1].slice(1).split('?')[0] : ''; };
