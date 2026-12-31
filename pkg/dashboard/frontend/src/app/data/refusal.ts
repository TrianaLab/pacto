// The refusal renderer (flow audit B6), apart from data/errors.ts so it stays out of the first load: every caller that runs
// at boot imports it when a refusal arrives.
import { NO_ANSWER } from './errors.ts';
import { refusalWord, type RefusalWord } from './refusalWords.svelte.ts';

// refusalSaid turns any refusal into one plain cause and one next step, never its code: kit/Refusal.svelte draws it and
// every write path (plans, publishes, connects, gates) uses it. The code stays on the element (data-code) for tools.
// R15-fields: the cause and the step are the server's words for the code (GET /api/refusal-words, data/refusalWords),
// never a table kept here; a code with no words of its own reads by its message with every code-like word taken out.
// what: the action asked for, in words, when the next step is Ask for access (kit/State names it in the request)
export type Next = { text: string; href?: string; cli?: string; what?: string };
export type Said = { served?: boolean; cause: string; next: Next };
// allowed: the values the refused input may take (the allowed hosts, the accepted versions), named in plain words when the
// refusal carries them (unified audit round 1, U17, RC16: a refusal names what is allowed, never only a config key)
export type RefusalLike = { code?: string; message?: string; cli?: string; subject?: string; closest?: string; path?: string; allowed?: string[] };
const svcOf = (subject?: string) => (subject?.startsWith('service:') ? subject.slice(8) : '');
const svcHref = (r: RefusalLike, tail = '') => (svcOf(r.subject) ? `#/services/${encodeURIComponent(svcOf(r.subject))}${tail}` : '');
// subjectHref: the page of the service a refusal names, '' when it names none
export const subjectHref = (r: RefusalLike) => svcHref(r);
// the address of each place the server says a next step leads to (pkg/refusal Page*, every one: the compiler holds it to
// the served enum), the refused service's own page when the refusal names one
const PAGE: Record<NonNullable<RefusalWord['page']>, (r: RefusalLike, find?: string) => string> = {
  connect: () => '#/sources/connect?step=1',
  sources: () => '#/sources',
  settings: (_, find) => (find ? `#/settings?q=${encodeURIComponent(find)}` : '#/settings'),
  catalog: () => '#/build/catalog',
  security: () => '#/?show=all&lens=security',
  delivery: () => '#/delivery',
  'service-changes': (r) => svcHref(r, '/changes') || '#/',
  team: (r) => svcHref(r) || '#/?group=team',
  home: () => '#/',
};
// the served words of a refusal's code; a bare 403 (no code) is the server refusing the caller, whose words NotAllowed's are
const wordOf = (code: string) => refusalWord(code === '403' ? 'NotAllowed' : code);
// a refusal of the person's role, never the change itself (kit/State offers Ask for access), as the server says (role)
export const roleRefusal = (code?: string) => !!(code && wordOf(code)?.role);
// ponytail: the settings people meet in a refusal; any other key reads in words
const SETTING_LABEL: Record<string, string> = { 'delivery.breakGlass.enabled': 'Emergency access', 'delivery.breakGlass.windowMinutes': 'Emergency access window' };
// settingSaid: a configuration key a sentence names, as the setting it is in Settings ('the Emergency access setting'); ''
// for a key that is no setting. The refusal sentence and the render-time humanizer (kit/post.ts) both read it.
export const settingSaid = (key: string) => (SETTING_LABEL[key] ? `the ${SETTING_LABEL[key]} setting` : '');
// a failure that is no refusal (the network, a 5xx): one sentence, never the transport's own words
const NO_REFUSAL = /^(CallFailed|Unknown|\d+)$/;
// a key or code in words: minScore reads "min score", ParameterRequired reads "parameter required"
export const words = (k: string) => k.replace(/[_-]+/g, ' ').replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase().trim();
// clean: a server message with its codes taken out and its keys in words (minScore reads "min score"); brand names that
// look like a code (GitHub) stay
const BRAND = new Set(['GitHub', 'GitLab', 'JavaScript', 'TypeScript', 'PagerDuty', 'OpenTelemetry']);
// a dotted configuration key (sources.allowedHosts, delivery.breakGlass.enabled: a part in camel case, so a host such as
// argocd.internal stays) reads as its last part in words
const CONFIG_KEY = /\b(?:the installation's )?[a-z][a-zA-Z0-9]*(?:\.[a-z][a-zA-Z0-9]*)+\b/g;
const clean = (m: string, code: string) => m
  .split(code || '\u0000').join('')
  .replace(CONFIG_KEY, (k) => { if (!/[A-Z]/.test(k)) return k; const key = k.replace(/^the installation's /, ''); return settingSaid(key) || `the ${words(key.split('.').filter((x) => x !== 'enabled').pop()!)} list`; })
  .replace(/\(\s*(the [^()]+ setting)\s*\)/g, '($1)')
  .replace(/\b[A-Z][A-Z0-9]*_[A-Z0-9_]*[A-Z0-9]\b:?/g, '')
  .replace(/\b[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+\b:?/g, (w) => (BRAND.has(w.replace(/:$/, '')) ? w : ''))
  .replace(/\b[a-z][a-z0-9]*[A-Z][A-Za-z0-9]*\b/g, words)
  .replace(/^\s*[:\-–]\s*/, '').replace(/\s+([.,;:])/g, '$1').replace(/\s{2,}/g, ' ');
// a sentence that starts with a name (a host, a service: argo.internal, payments-api) keeps its case
const sentence = (s: string) => { const t = s.trim(); return t ? (/^\S*[.\-/:]\S/.test(t) ? t[0] : t[0].toUpperCase()) + t.slice(1) + (/[.!?]$/.test(t) ? '' : '.') : ''; };
// R6-14 (rule 1.3): what the server adds for an agent (where to read a block's fields: a pacto block get call, its MCP form,
// a pinned oci:// reference) stays on the CLI and over MCP; the person's sentence names the field to fill in
export const withoutAgentHints = (m: string) => m
  .replace(/;\s*the adapter's fields and their values:[^;]*?(?=;\s*also\b|$)/, '')
  // the parameters hint a next step ends with (refusal.ParamsHint: "; pacto block get <ref> --detail input_schema lists the parameters")
  .replace(/;\s*pacto block get \S+ --detail \S+[^;]*/g, '')
  .replace(/\s*\(pacto_[a-z_]+\s*\{[^}]*\}\)/g, '')
  .replace(/\boci:\/\/[^\s,;)]+/g, 'the block');
export function refusalSaid(r0: RefusalLike): Said {
  const r = r0.message ? { ...r0, message: withoutAgentHints(r0.message) } : r0;
  const code = r.code ?? '';
  const w = code ? wordOf(code) : undefined;
  // W28 RC22: a command the message names reads as the CLI in the sentence; its exact form is the refusal's served cli,
  // behind Code (R15-fields: never taken out of the words)
  const msg = sentence(clean((r.message ?? '').replace(/`?pacto (?:block (?:plan|publish|list|get|preview|starter|drafts|test)|cluster [a-z]+|ci(?: [a-z]+)?|publish|delivery [a-z]+|fleet [a-z]+|mcp|migrate|init|validate|verify)\b`?/g, 'the CLI'), code));
  if (!w && (!code || NO_REFUSAL.test(code)) && (!msg || /^(TypeError: )?(Failed to fetch|NetworkError|Load failed)/i.test(r.message ?? ''))) return { cause: NO_ANSWER + '.', next: { text: 'Try again in a moment' } };
  const field = r.path && !/[:/]/.test(r.path) ? words(r.path.split('.').pop()!) : '';
  const cause = w?.cause ?? (msg || (code ? sentence(words(code)) : NO_ANSWER + '.'));
  // a code with no words of its own: its own command when it names one, else correct it and try again
  // V24 RC22: the next step is one a person takes here; a command the refusal names stays behind Code (kit/Refusal)
  // W28: the default next step names its target: the field, else the service's page, else what the cause names
  // a path that is a block reference (oci://…/payments-service:2.1.3, an in-use refusal's) names no field to correct
  const fallback: Next = field ? { text: `Correct ${field}, then try again` } : svcOf(r.subject) ? { text: `Open ${svcOf(r.subject)} and correct what the cause names`, href: svcHref(r) } : { text: 'Change what the cause names, then try again' };
  const href = w?.page ? PAGE[w.page](r, w.find) : undefined;
  const served: Next | undefined = w && { text: w.step.replace('{field}', field || 'the fields marked as required'), ...(href ? { href } : {}), ...(w.role ? { what: 'make this change' } : {}) };
  // a refusal that names the closest valid value offers it (a name another holds: try payments-2)
  const next = r.closest && !w?.role ? { text: `Try ${r.closest}` } : served ?? { ...fallback, ...(r.cli ? { cli: r.cli } : {}) };
  // the server's own message adds the detail the served cause leaves out (which host, which field), once
  const detail = w && msg && msg.toLowerCase() !== cause.toLowerCase() && /[a-z]{3}/.test(msg) ? ` ${msg}` : '';
  const allowed = r.allowed?.length ? ` Allowed: ${r.allowed.length > 1 ? `${r.allowed.slice(0, -1).join(', ')} and ${r.allowed.at(-1)}` : r.allowed[0]}.` : '';
  // served: the cause is the server's (its registry's words for the code, or its own message), never the page's
  return { cause: cause + detail + allowed, served: !!(w?.cause || msg), next: r.cli && !next.cli && !next.href ? { ...next, cli: r.cli } : next };
}
// refusalLine: the same as one line of text, for a toast or a dialog line that cannot hold a link
// (V24 RC22: a line holds no command; the command stays behind the dialog's Code)
export const refusalLine = (r: RefusalLike) => { const s = refusalSaid(r); return `${s.cause} ${s.next.text}.`.replace(/\.\.$/, '.'); };
