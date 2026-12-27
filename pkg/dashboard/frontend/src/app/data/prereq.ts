// Cold test 14 B3 and C10, the one prerequisite rule, served (R15-fields): what a block needs that Pacto does not make is
// computed by the server alone (pkg/prereq), on the plan of a service change (BlockPlan.prerequisites, read by the builder's
// Review) and for a published revision (GET /api/fleet/prerequisites, read by the service page, the approve dialog and the
// decision page through data/api/databox.ts prereqsFor), so no surface says OK while another warns and none judges a
// block itself. This module only draws what was served: its state, its words split around names, and the Ask.
import { detailHref } from '../kit/kit.ts';
import { copyRaw, toast } from '../ui.svelte.ts';

// A prerequisite as the server answers it (pkg/prereq Finding, components['schemas']['Prereq.Finding']): its code, words,
// owning team (teamKind: the page that reaches them), the request to send and its stable id (code:block:env:host), with,
// client-side, its state (open while the blocks need it, resolved once a draft no longer does, resolvedBy) and the page of
// the team that owns the next step
export type Served = { id: string; code: string; block: string; env?: string; host?: string; text: string; fix: string; solved: string; short: string; team: string; teamKind: string; who: string; action: string; request: string; use?: { block: string; host: string } };
export type Prereq = Served & { state: 'open' | 'resolved'; href: string };
export const prereqOf = (f: Served): Prereq => ({ ...f, state: 'open', href: detailHref(f.teamKind === 'team' ? 'team' : 'svc', f.team) });
// a finding's state in the one set of words every surface draws: open (a warning, with its ask) or resolved
export const prereqSaid = (x: Pick<Prereq, 'state'>) => (x.state === 'open' ? { open: true, tone: 'warn', word: 'Open' } as const : { open: false, tone: 'ok', word: 'Resolved' } as const);

// cold test 12 C2 and 16 C1, the TLS record What the app receives draws (its variables and snippet): what a certificate on
// a block the app connects to changes in the app's workload; the WorkloadNeedsTls finding is the server's (pkg/prereq
// tlsVars), which names the same variables. The workload mounts the certificate Secret's ca.crt at
// /etc/tls/<cert>; the connection gains <PREFIX>SSLROOTCERT and, where the client takes a URI, <PREFIX>TLS_URI.
export type Tls = { cert: string; host: string; issuer: string; mount: string; app: string; target: string; prefix: string };
// ponytail: by the offering's name; the interface family and an example port in the catalog when every offering declares them
const PORTS: [RegExp, string][] = [[/postgres/, '5432'], [/mysql|maria/, '3306'], [/redis|valkey|cache/, '6379'], [/kafka/, '9092'], [/nats/, '4222'], [/rabbit|amqp/, '5672']];
export const portOf = (offering: string) => PORTS.find(([re]) => re.test(offering))?.[1] ?? '';
const famOf = (offering: string) => (/postgres|mysql|maria/.test(offering) ? 'relational' : /redis|valkey|cache/.test(offering) ? 'keyValue' : '');
const tlsPrefix = (target: string) => `${target.replace(/[^A-Za-z0-9]+/g, '_').replace(/^_|_$/g, '').toUpperCase()}_`;
export const tlsRecord = (app: string, cert: string, host: string, issuer: string, target: string): Tls => ({ cert, host, issuer, mount: `/etc/tls/${cert}/ca.crt`, app, target, prefix: tlsPrefix(target) });
// the variables the connection gains: the CA file always, a URI that checks the server where the client takes one
// (fam: the interface family, relational or keyValue, by the offering's name when not given; port and db as the
// connection's own example reads them)
export function tlsVars(x: Tls, o: { offering: string; fam?: string; port?: string; db?: string; user?: string }): { name: string; value: string }[] {
  const fam = o.fam || famOf(o.offering), port = o.port ?? portOf(o.offering), db = o.db ?? x.target.replace(/-/g, '_');
  const at = `${x.host}${port ? ':' + port : ''}`;
  const uri = fam === 'relational' ? `${o.offering}://${o.user ?? 'app'}@${at}/${db}?sslmode=verify-full&sslrootcert=${x.mount}` : fam === 'keyValue' ? `rediss://${at}` : '';
  return [{ name: `${x.prefix}SSLROOTCERT`, value: x.mount }, ...(uri ? [{ name: `${x.prefix}TLS_URI`, value: uri }] : [])];
}
// a sentence split around the environment variable names it holds (POSTGRESQL_TLS_URI): the odd parts are names, drawn as
// code so a reader sees a name to type, never a code to decode
export const envParts = (t: string) => t.split(/\b([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)\b/);
// a host a certificate covers: the same name, or one label under its wildcard
// ponytail: still read by the builder's shared-gateway offer (data/builder/catalog.ts sharedWhy), a client verdict of its own
export const covers = (cert: string, host: string) => { const c = cert.toLowerCase(), h = host.toLowerCase(); return c === h || (c.startsWith('*.') && h.endsWith(c.slice(1)) && !h.slice(0, -c.length + 1).includes('.')); };

// the host rule under a gateway's base domain (the builder's addresses read it too): <label>.<env>.<base>, or <label>.<base>
// where the base already names the environment or the host is set once (perEnv false); '' with no base domain
export const hostFor = (label: string, env: string, base: string, perEnv = true) => (!base ? '' : !perEnv || base.split('.').includes(env) ? `${label}.${base}` : `${label}.${env}.${base}`);
// each environment's address of a route whose host follows the host rule in one environment and that names no other:
// the builder wrote the others by the same rule into their values files, which a revision not delivered yet does not show
// (ponytail: read the revision's own values files once the API returns them for a revision that is not delivered)
export function hostsByRule(label: string, host: string, envs: readonly string[], domains: Readonly<Record<string, string>> | undefined, own: Readonly<Record<string, string>> = {}): Record<string, string> {
  if (!domains || !host || envs.every((e) => own[e])) return { ...own };
  if (!envs.some((e) => hostFor(label, e, domains[e] ?? '') === host)) return { ...own };
  return Object.fromEntries(envs.map((e) => [e, own[e] || hostFor(label, e, domains[e] ?? '') || host]));
}
// the findings of before that after no longer has, resolved: what a draft fixes, said beside what stays open
export const resolvedBy = (before: readonly Prereq[], after: readonly Prereq[]): Prereq[] =>
  before.filter((p) => !after.some((q) => q.id === p.id)).map((p) => ({ ...p, state: 'resolved' as const }));
// cold test 17 B2: the one combined status a dependency row shows for route block `route` (env: one environment, '' all):
// "route configured, edge-gateway not running in test yet, address does not answer"; '' when nothing stays open on it
export function routeSaid(ps: readonly Prereq[], route: string, env = ''): string {
  const w = waitsOn(ps, route, env);
  return w ? `route configured, ${w}, address does not answer` : '';
}
// what an address of route block `route` waits on in env, in a few words each ('' when nothing stays open on it)
export const waitsOn = (ps: readonly Prereq[], route: string, env = '') =>
  [...new Set(ps.filter((p) => openPrereq(p) && p.block === route && (!env || !p.env || p.env.split(',').includes(env))).map((p) => p.short))].join(', ');
// what a result line carries: the open to-dos by name ('open to-dos: DNS record, certificate'), '' with none; named, never
// counted (convergence round 2, item 17)
// openPrereq: a prerequisite still open (the to-do lists, the counts and the route answers read it here)
export const openPrereq = (p: { state?: string }) => p.state === 'open';
export const openSaid = (ps: readonly Prereq[]) => { const open = [...new Set(ps.filter(openPrereq).map((p) => p.short))]; return open.length ? `open to-do${open.length > 1 ? 's' : ''}: ${open.join(', ')}` : ''; };
// cold test 16 C1: whether the address of route block `route` answers in env, read by every live link: only once nothing
// stays open on it (its gateway runs there, a gateway certificate covers it, its DNS record exists)
export const answersIn = (ps: readonly Prereq[], route: string, env: string) => !ps.some((p) => openPrereq(p) && p.block === route && (!p.env || p.env.split(',').includes(env)));
// askTeam (R18-59, RC02: a denied action names who can act and how to reach them): the one Ask of a prerequisite, on every
// surface (the service page, the approve dialog, the builder's review). It copies the request and says where it goes: the
// toast links the team's page, where their contacts and members are, never a bare 'send it to' with nowhere to send it.
export async function askTeam(p: Pick<Prereq, 'request' | 'who' | 'href'>) {
  const ok = await copyRaw(p.request);
  toast(`${ok ? 'Request copied' : 'Copy failed'}. Reach ${p.who} through their page, which lists their contacts`, { href: p.href, ms: 10000 });
}
