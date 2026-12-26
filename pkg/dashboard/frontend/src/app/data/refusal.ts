// The refusal renderer (flow audit B6), apart from data/errors.ts so its table stays out of the first load: every caller
// that runs at boot imports it when a refusal arrives.
import { NO_ANSWER } from './errors.ts';

// refusalSaid turns any refusal into one plain cause and one next step, never its code: kit/Refusal.svelte draws it and
// every write path (plans, publishes, connects, gates) uses it. The code stays on the element (data-code) for tools.
// A code this table does not name reads by its message with every code-like word taken out, then by its family.
// what: the action asked for, in words, when the next step is Ask for access (kit/State names it in the request)
export type Next = { text: string; href?: string; cli?: string; what?: string };
export type Said = { cause: string; next: Next };
// allowed: the values the refused input may take (the allowed hosts, the accepted versions), named in plain words when the
// refusal carries them (unified audit round 1, U17, RC16: a refusal names what is allowed, never only a config key)
export type RefusalLike = { code?: string; message?: string; cli?: string; subject?: string; closest?: string; path?: string; allowed?: string[] };
const svcOf = (subject?: string) => (subject?.startsWith('service:') ? subject.slice(8) : '');
const svcHref = (r: RefusalLike, tail = '') => (svcOf(r.subject) ? `#/services/${encodeURIComponent(svcOf(r.subject))}${tail}` : '');
// the address of this page loaded again from the server (a new query, so the browser reloads rather than scrolls)
const reloadHref = () => { try { const u = new URL(location.href); u.searchParams.set('reload', String(Date.now())); return u.toString(); } catch { return '#/'; } };
const CONNECT: Next = { text: 'Connect a registry', href: '#/sources/connect?step=1' };
const SECURITY: Next = { text: 'Open the vulnerabilities', href: '#/?show=all&lens=security' };
// the codes that refuse the person's role, never the change itself (roleRefusal: kit/State offers Ask for access)
const ROLE = /^(NotYourTeam|Forbidden|NotAllowed|ViewOnly|403)$/;
export const roleRefusal = (code?: string) => ROLE.test(code ?? '');
// [code or pattern, cause, next]: the cause in plain words; next may read the refusal (its subject, its closest value)
const WORDS: [RegExp, string, (r: RefusalLike) => Next][] = [
  [/^NoRegistry$/, 'This dashboard has no registry to publish to.', () => CONNECT],
  [/^no-record-store$|^NoRecordStore$/, 'Pacto has no place to keep the records this change needs.', () => CONNECT],
  [/^RegistryUnreadable$/, 'Pacto could not read the registry.', () => ({ text: 'Check the data sources', href: '#/sources' })],
  [/^ParameterRequired$/, 'A required field is empty.', (r) => ({ text: r.path ? `Fill in ${words(r.path.split('.').pop()!)}` : 'Fill in the fields marked as required' })],
  [/^HostNotAllowed$/, 'This host is not on the list of hosts Pacto may connect to.', () => ({ text: 'Use an allowed host, or ask a person on team platform to add this one to the allowed hosts in Settings', href: '#/settings?q=allowed%20hosts' })],
  [/^NameTaken$|^AlreadyExists$/, 'Something already has this name.', (r) => ({ text: r.closest ? `Try ${r.closest}` : 'Choose another name' })],
  [/^TemplateNotFound$/, 'The golden path names a template Pacto cannot find.', () => ({ text: 'Open the golden paths in Build', href: '#/build/catalog' })],
  [/^AdapterNotConformant$/, 'The adapter does not provide everything its interface asks for.', () => ({ text: 'Open the adapters in Build', href: '#/build/catalog' })],
  [/^READINESS_BELOW_MINIMUM$|^ReadinessBelowMinimum$/, 'The service is less ready than this step asks for.', (r) => ({ text: 'See what lowers its readiness', href: svcHref(r) || '#/' })],
  [/^SUCCESSOR_OUT_OF_RANGE$|^SuccessorOutOfRange$/, 'The new version is outside the range its callers accept.', (r) => ({ text: 'See who it breaks', href: svcHref(r, '/changes') || '#/' })],
  [/^INTERFACE_|^Interface[A-Z]/, 'The interface changed in a way its callers do not accept.', (r) => ({ text: 'See who it breaks', href: svcHref(r, '/changes') || '#/' })],
  [/^BlockPublisherNotTrusted$/, 'Pacto does not trust the publisher of this block yet.', () => ({ text: 'Add a trusted publisher in Settings (a person approves it), then plan again', href: '#/settings?q=publishers' })],
  [/^ScanTooOld$/, 'The last vulnerability scan is too old to rely on.', () => ({ text: 'Scan again from CI', cli: 'pacto ci scan' })],
  [/^Vulnerab|^Cve|^Advisory/, 'A known vulnerability stops this version.', () => SECURITY],
  [/^ErrorBudgetLow$/, 'The error budget is below the minimum this step asks for.', () => ({ text: 'A person may still approve it: open the decisions', href: '#/delivery' })],
  [/^(NonCompliant|NotCompliant)$/, 'What runs does not match its contract.', (r) => ({ text: 'See what differs', href: svcHref(r) || '#/' })],
  [/^PlanStale$/, 'The plan changed after you reviewed it.', () => ({ text: 'Review the new plan, then confirm again' })],
  // R4-02 (RC59): a write from a tab that has not read another tab's write is refused before it is sent; reloading reads it
  [/^StaleTab$/, 'Another tab or window changed this demo since this tab loaded, so nothing was sent from here.', () => ({ text: 'Reload this tab to see it, then make the change again', href: reloadHref() })],
  // R4-01 (RC03): the write answered but reads back nowhere yet
  [/^NotConfirmed$/, 'Pacto sent it, but does not read it back yet.', () => ({ text: 'Open it in a moment: if the change is not there, make it again' })],
  [/^IntentRequired$/, 'This change needs a reviewed plan first.', () => ({ text: 'Review the plan, then confirm' })],
  [/^(FreshLoginRequired|FreshSignInRequired|SignInRequired|Unauthenticated)$/, 'This step needs you to sign in again.', () => ({ text: 'Sign in again, then retry' })],
  // R7-12 (RC02): a host that saves no draft of it is no role refusal: a person of the owning team accepts it themselves
  [/^DraftNotOffered$/, 'This dashboard saves no draft of it: a person of the owning team accepts it with their own sign-in.', (r) => ({ text: 'Ask the owning team', href: svcHref(r) || '#/?group=team' })],
  // R12-12 (RC60, D42): a refusal of the person's role is Ask for access on every page: kit/State draws kit/WhoCan (the
  // button with a named contact) when it knows the owning team, else this link to the service, whose page names its team and how to reach it
  [ROLE, 'Your role may not do this here.', (r) => ({ text: 'Ask for access', href: svcHref(r) || '#/?group=team', what: 'make this change' })],
  [/NotFound$/, 'Pacto cannot find what this names.', () => ({ text: 'Check the name, or search for it', href: '#/' })],
  // V24: a switch the installation has off (NotPermitted … (delivery.breakGlass.enabled)) names the setting in words and
  // where it is turned on, never the key
  [/^(NotPermitted|FeatureDisabled|Disabled)$/, 'This is turned off for this installation.', (r) => { const k = configKey(r.message ?? ''); return { text: k ? `A person on team platform turns on ${settingLabel(k)} in Settings` : 'Ask a person on team platform', href: k ? `#/settings?q=${encodeURIComponent(settingLabel(k))}` : '#/settings' }; }],
];
// the configuration key a message names (delivery.breakGlass.enabled), and the setting label it has in Settings
const configKey = (m: string) => m.match(/\b[a-z][a-zA-Z0-9]*(?:\.[a-z][a-zA-Z0-9]*)+\b/g)?.find((k) => /[A-Z]/.test(k)) ?? '';
// ponytail: the settings people meet in a refusal; any other key reads in words
const SETTING_LABEL: Record<string, string> = { 'delivery.breakGlass.enabled': 'Emergency access', 'delivery.breakGlass.windowMinutes': 'Emergency access window' };
// settingSaid: a configuration key a sentence names, as the setting it is in Settings ('the Emergency access setting'); ''
// for a key that is no setting. The refusal sentence and the render-time humanizer (kit/post.ts) both read it.
export const settingSaid = (key: string) => (SETTING_LABEL[key] ? `the ${SETTING_LABEL[key]} setting` : '');
const settingLabel = (k: string) => SETTING_LABEL[k] ?? words(k.split('.').filter((x) => x !== 'enabled').pop() ?? k);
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
  .replace(/\s*\(pacto_[a-z_]+\s*\{[^}]*\}\)/g, '')
  .replace(/\boci:\/\/[^\s,;)]+/g, 'the block');
export function refusalSaid(r0: RefusalLike): Said {
  let r = r0.message ? { ...r0, message: withoutAgentHints(r0.message) } : r0;
  const code = r.code ?? '';
  const hit = WORDS.find(([re]) => re.test(code));
  // W28 RC22: a command the server's message names ("run pacto cluster list") moves behind Code, never into the sentence
  const cmd = (r.message ?? '').match(/[,;:]?\s*(?:then\s+)?(?:run|with|use|try)\s+`?(pacto\s[^.;`]+)`?/i);
  if (cmd) r = { ...r, message: (r.message ?? '').replace(cmd[0], ''), cli: r.cli || cmd[1].replace(/\s+(?:to|so|and|for)\s.*$/, '').trim() };
  // any other command the message names reads as the CLI, its exact form behind Code (W28)
  const msg = sentence(clean((r.message ?? '').replace(/`?pacto (?:block (?:plan|publish|list|get|preview|starter|drafts|test)|cluster [a-z]+|ci(?: [a-z]+)?|publish|delivery [a-z]+|fleet [a-z]+|mcp|migrate|init|validate|verify)\b`?/g, 'the CLI'), code));
  if (!hit && (!code || NO_REFUSAL.test(code)) && (!msg || /^(TypeError: )?(Failed to fetch|NetworkError|Load failed)/i.test(r.message ?? ''))) return { cause: NO_ANSWER + '.', next: { text: 'Try again in a moment' } };
  const cause = hit?.[1] ?? (msg || (code ? sentence(words(code)) : NO_ANSWER + '.'));
  // a code the table does not name: its own command when it names one, else correct it and try again
  // V24 RC22: the next step is one a person takes here; a command the refusal names stays behind Code (kit/Refusal)
  // W28: the default next step names its target: the field, else the service's page, else what the cause names
  // a path that is a block reference (oci://…/payments-service:2.1.3, an in-use refusal's) names no field to correct
  const fallback: Next = r.path && !/[:/]/.test(r.path) ? { text: `Correct ${words(r.path.split('.').pop()!)}, then try again` } : svcOf(r.subject) ? { text: `Open ${svcOf(r.subject)} and correct what the cause names`, href: svcHref(r) } : { text: 'Change what the cause names, then try again' };
  const next = hit?.[2](r) ?? { ...fallback, ...(r.cli ? { cli: r.cli } : {}) };
  // the server's own message adds the detail a cause from the table leaves out (which host, which field), once
  const detail = hit && msg && msg.toLowerCase() !== cause.toLowerCase() && /[a-z]{3}/.test(msg) ? ` ${msg}` : '';
  const allowed = r.allowed?.length ? ` Allowed: ${r.allowed.length > 1 ? `${r.allowed.slice(0, -1).join(', ')} and ${r.allowed.at(-1)}` : r.allowed[0]}.` : '';
  return { cause: cause + detail + allowed, next: r.cli && !next.cli && !next.href ? { ...next, cli: r.cli } : next };
}
// refusalLine: the same as one line of text, for a toast or a dialog line that cannot hold a link
// (V24 RC22: a line holds no command; the command stays behind the dialog's Code)
export const refusalLine = (r: RefusalLike) => { const s = refusalSaid(r); return `${s.cause} ${s.next.text}.`.replace(/\.\.$/, '.'); };
