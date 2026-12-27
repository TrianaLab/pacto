// Cold test 14 B3 and C10, the one prerequisite rule: what a block needs that Pacto does not make, as a typed finding.
// Review (the builder's draft), the approve dialog (the version it delivers) and the service page (the version it runs)
// each hand their blocks to prereqsOf and render what it returns, so no surface says OK while another warns. A finding
// stays a warning until the draft or the revision no longer needs it; Pacto cannot observe DNS, so it never clears one
// on its own. The rule reads the values a block carries, never its kind: a host with an issuer is a certificate, a
// gateway value is a route through a shared gateway, whatever their offerings are called.
import { possessive } from '../kit/words.ts';
import { andList, detailHref } from '../kit/kit.ts';
import { teamWords } from './changeFlow.ts';
import { copyRaw, toast } from '../ui.svelte.ts';

// name: the block (configuration) name; values: its values as strings; on: the block it goes on ('' or absent: none)
// offering: the offering it is made from (absent: its name says it), which names the client settings TLS turns on
// hosts: a route's address in each environment where it differs (absent: values.host everywhere)
export type PBlock = { name: string; values: Readonly<Record<string, string>>; on?: string; offering?: string; hosts?: Readonly<Record<string, string>> };
// cold test 15 C1: a finding is a record with a state (open while the blocks need it, resolved once a draft no longer does),
// the team that owns the next step, the action that asks it (its label, the page of that team, and the request to send)
// and, when Pacto can fix it itself, the value that does (use: the block's host)
// cold test 16 C1: a manual change (the workload change a certificate needs) is a finding too, owned by the service's team;
// Pacto cannot observe a workload's mounts, so it stays open (the service reads "Compliant, 1 open to-do") until it can
// cold test 17 B2: id tells two findings of one block apart (one per host and environment set); who is the owning team in
// words ("team bookings", or "the owner of edge-gateway" when Pacto read no owner); short is the finding in a few words, for
// the one combined status a dependency row shows (routeSaid)
export type Prereq = { id: string; code: 'HostNeedsDnsRecord' | 'GatewayNotRunning' | 'WorkloadNeedsTls' | 'GatewayCertMissing'; block: string; env?: string; host?: string; text: string; fix: string; solved: string; state: 'open' | 'resolved'; team: string; unread?: boolean; who: string; short: string; action: string; href: string; request: string; use?: { block: string; host: string } };
// what is read of a gateway service: the environments its Stages deliver to (envs), the ones a target reports it running in
// (running; absent: not read, so envs stands in), the hosts its certificates cover, its owner and its base domain per environment
// a finding's state in the one set of words every surface draws: open (a warning, with its ask) or resolved
export const prereqSaid = (x: Pick<Prereq, 'state'>) => (x.state === 'open' ? { open: true, tone: 'warn', word: 'Open' } as const : { open: false, tone: 'ok', word: 'Resolved' } as const);
export type GwRead = { envs?: readonly string[]; running?: readonly string[]; certs?: readonly string[]; owner?: string; domains?: Readonly<Record<string, string>> };

// cold test 15 B1, the one host rule pkg/validation HostAllowedFor applies at plan (the fixture
// pkg/validation/testdata/host-rule.json holds both to the same cases): a host under the allowed domains, or, for an issuer
// trusted only inside the platform, a name inside the cluster, which needs no DNS record
// a host the cluster resolves on its own: a bare Service name or one under the cluster's domain
export const inCluster = (host: string) => !!host && !host.includes('*') && (!host.includes('.') || /\.(svc|cluster\.local)\.?$/i.test(host));
// ponytail: the installation's allowed list names issuers without a kind, so the name decides (as pkg/validation
// InternalIssuer); give each allowed issuer a kind in the installation list when a name says nothing
export const internalIssuer = (issuer: string) => /internal|private|cluster/i.test(issuer);
const orList = (xs: readonly string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} or ${xs.at(-1)}`);
// '' when host is allowed; else what to use, in plain words. domains: the installation's (absent: not read, so only the
// in-cluster half is judged here and the plan judges the rest)
export function hostError(host: string, issuer: string, domains?: readonly string[]): string {
  const h = host.toLowerCase().replace(/\.$/, '');
  if (!h) return '';
  if (internalIssuer(issuer) && inCluster(h)) return '';
  if (!domains) return '';
  if (!h.includes('*') && domains.some((d) => { const x = d.toLowerCase().replace(/\.$/, ''); return !!x && (h === x || h.endsWith('.' + x)); })) return '';
  const inside = internalIssuer(issuer) ? 'a name inside the cluster, such as the Service the app reaches, or ' : '';
  if (!domains.length) return internalIssuer(issuer) ? 'Use a name inside the cluster, such as the Service the app reaches: this installation allows no domain yet.' : 'This installation allows no domain yet: ask your platform team.';
  return `Use ${inside}a host under ${orList(domains)}.`;
}
// cold test 12 C2 and 16 C1, the one TLS record: what a certificate on a block the app connects to changes in the app's
// workload, read by What the app receives (its variables and snippet), Review, the approve dialog and the service page
// (the WorkloadNeedsTls finding), so they list the same change. The workload mounts the certificate Secret's ca.crt at
// /etc/tls/<cert>; the connection gains <PREFIX>SSLROOTCERT and, where the client takes a URI, <PREFIX>TLS_URI.
export type Tls = { cert: string; host: string; issuer: string; mount: string; app: string; target: string; prefix: string };
// ponytail: by the offering's name; the interface family and an example port in the catalog when every offering declares them
const PORTS: [RegExp, string][] = [[/postgres/, '5432'], [/mysql|maria/, '3306'], [/redis|valkey|cache/, '6379'], [/kafka/, '9092'], [/nats/, '4222'], [/rabbit|amqp/, '5672']];
export const portOf = (offering: string) => PORTS.find(([re]) => re.test(offering))?.[1] ?? '';
export const famOf = (offering: string) => (/postgres|mysql|maria/.test(offering) ? 'relational' : /redis|valkey|cache/.test(offering) ? 'keyValue' : '');
export const tlsPrefix = (target: string) => `${target.replace(/[^A-Za-z0-9]+/g, '_').replace(/^_|_$/g, '').toUpperCase()}_`;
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
// the workload change in one sentence, the same words wherever it is listed
// a sentence split around the environment variable names it holds (POSTGRESQL_TLS_URI): the odd parts are names, drawn as
// code so a reader sees a name to type, never a code to decode
export const envParts = (t: string) => t.split(/\b([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)\b/);
export const tlsChangeWords = (x: Tls, vars: readonly { name: string }[]) =>
  `the workload of ${x.app} mounts ca.crt from the Secret of ${x.cert} at ${x.mount} and reads ${andList(vars.map((v) => v.name))}`;
// a host a certificate covers: the same name, or one label under its wildcard
export const covers = (cert: string, host: string) => { const c = cert.toLowerCase(), h = host.toLowerCase(); return c === h || (c.startsWith('*.') && h.endsWith(c.slice(1)) && !h.slice(0, -c.length + 1).includes('.')); };
const isRoute = (b: PBlock | undefined) => !!b && ('gateway' in b.values || 'visibility' in b.values);

// svc: the service; envs: where the version these blocks belong to runs or will run; gateways: what is read of each
// gateway service, the environments it runs in and the hosts its certificates cover (absent: not read yet, so nothing is
// said about it); owner: the service's team, which owns its workload change
// delivered: the blocks already run in envs (the service page), so the words say what fails now, never "before you deliver"
// platform: the team that owns the installation's DNS (the certificate offering's owner, 'platform' when unread)
export function prereqsOf(blocks: readonly PBlock[], o: { svc: string; envs: readonly string[]; gateways?: Readonly<Record<string, GwRead | undefined>>; delivered?: boolean; platform?: string; owner?: string }): Prereq[] {
  return prereqsRaw(blocks, o).map((p) => ({ ...p, id: [p.code, p.block, p.env ?? '', p.host ?? ''].join(':'), who: p.unread ? `the owner of ${p.team}` : teamWords(p.team) }));
}
function prereqsRaw(blocks: readonly PBlock[], o: Parameters<typeof prereqsOf>[1]): Omit<Prereq, 'id' | 'who'>[] {
  const by = new Map(blocks.map((b) => [b.name, b]));
  const team = o.platform || 'platform', where = o.envs.length ? ` in ${andList([...o.envs])}` : '';
  return blocks.flatMap((b): Omit<Prereq, 'id' | 'who'>[] => {
    const host = b.values.host ?? '', gw = b.values.gateway ?? '', issuer = b.values.issuer ?? '';
    const out: Omit<Prereq, 'id' | 'who'>[] = [];
    // cold test 16 C1: a certificate on a block the app connects to changes the app's workload, which Pacto does not edit
    const t = by.get(b.on ?? '');
    // (a gateway serves its certificate, so only a block the app connects to as a client takes the workload change)
    if (host && issuer && t && !isRoute(t) && (famOf(t.offering || t.name) || portOf(t.offering || t.name))) {
      const x = tlsRecord(o.svc, b.name, host, issuer, t.name), vs = tlsVars(x, { offering: t.offering || t.name }), own = o.owner || o.svc;
      out.push({ code: 'WorkloadNeedsTls', block: b.name, state: 'open', short: `the workload change for ${b.name} is not seen yet`, solved: `${o.svc} no longer connects to ${t.name} over ${b.name}`, team: own, unread: !o.owner, action: 'Copy the workload change', href: detailHref(o.owner ? 'team' : 'svc', own),
        request: `Change ${tlsChangeWords(x, vs)}: ${vs.map((v) => `${v.name}=${v.value}`).join(', ')}. The snippet for each environment is under What the app receives on ${o.svc} uses ${t.name}.`,
        text: `Pacto does not edit your workload: until ${tlsChangeWords(x, vs)}, ${o.svc} connects to ${t.name} without checking its certificate. Pacto cannot see the mount yet, so this stays open after you deliver.`,
        fix: `Copy the snippet under What the app receives on ${o.svc} uses ${t.name}, one for each environment, into the workload of ${o.svc}.` });
    }
    // a certificate's host on a block reached directly (a route's host is its gateway's DNS)
    if (host && issuer && !inCluster(host) && !isRoute(by.get(b.on ?? ''))) {
      const to = b.on || o.svc;
      // the fix Pacto makes itself is offered only when the one host rule accepts it (cold test 15 B1)
      // (never once delivered: a certificate's host is set once, so a running one keeps its name)
      const use = !o.delivered && !hostError(to, issuer, []) ? { block: b.name, host: to } : undefined;
      const fails = o.delivered ? 'TLS fails until it exists' : 'deliver once it exists';
      out.push({ code: 'HostNeedsDnsRecord', block: b.name, host, state: 'open', short: `no DNS record for ${host} yet`, solved: `${b.name} no longer needs a DNS record for ${host}`, team, action: `Request the DNS record from ${team}`, href: detailHref('team', team),
        request: `Please add a DNS record for ${host} that points at ${to}, the ${b.on ? 'block' : 'service'} of ${o.svc}${where}: its certificate ${b.name} is valid for that name, and Pacto creates no DNS record.`,
        text: `${b.name} is valid for ${host}, and Pacto creates no DNS record for it: until ${team} points ${host} at ${to}, the app cannot reach ${to} by that name and TLS fails.`,
        fix: use ? `Request the DNS record from ${team} (${fails}), or use ${to}, the name the app already reaches it by inside the cluster: it needs no DNS record.` : `Request the DNS record from ${team}: ${fails}.`, ...(use ? { use } : {}) });
    }
    if (!gw) return out;
    // cold test 16 C1 and 17 B2: an address through a shared gateway answers in an environment only once the gateway runs
    // there, a certificate of the gateway covers that environment's host and a DNS record points it at the gateway (the
    // gateway's base domain there carries one); each environment the change reaches is checked with its own host
    const g = o.gateways?.[gw], owner = g?.owner || gw, ask = `Ask ${g?.owner ? teamWords(g.owner) : `the owner of ${gw}`}`, href = detailHref(g?.owner ? 'team' : 'svc', owner);
    const byHost = new Map<string, string[]>();
    for (const e of o.envs.length ? o.envs : ['']) { const h = (e && b.hosts?.[e]) || host; if (h && !h.includes('*')) byHost.set(h, [...(byHost.get(h) ?? []), e].filter(Boolean)); }
    const inEnvs = (es: readonly string[]) => (es.length ? ` in ${andList([...es])}` : '');
    if (g?.certs) for (const [h, es] of byHost) if (!g.certs.some((x) => covers(x, h))) out.push({ code: 'GatewayCertMissing', block: b.name, host: h, ...(es.length ? { env: es.join(',') } : {}), state: 'open', short: `no certificate of ${gw} covers ${h}`, solved: `${gw} has a certificate for ${h}`, team: owner, unread: !g?.owner, action: ask, href,
      request: `Please add a certificate for ${h} to ${gw}: ${possessive(o.svc)} address https://${h}/${inEnvs(es)} goes through ${gw}, ${g.certs.length ? `whose certificates cover only ${andList([...g.certs])}` : 'which has no certificate'}.`,
      text: `https://${h}/ goes through ${gw}, and ${g.certs.length ? `its certificates cover only ${andList([...g.certs])}` : `${gw} has no certificate`}: TLS fails for ${h}${inEnvs(es)} until one covers it.`, fix: `${ask} for a certificate that covers ${h}.` });
    if (g?.domains) for (const [h, es] of byHost) {
      const off = es.filter((e) => { const d = g.domains![e]?.toLowerCase(); return !!d && h.toLowerCase() !== d && !h.toLowerCase().endsWith('.' + d); });
      if (off.length) out.push({ code: 'HostNeedsDnsRecord', block: b.name, host: h, env: off.join(','), state: 'open', short: `no DNS record for ${h} yet`, solved: `${b.name} no longer needs a DNS record for ${h}`, team, action: `Request the DNS record from ${team}`, href: detailHref('team', team),
        request: `Please add a DNS record for ${h} that points at ${gw} in ${andList(off)}: ${possessive(o.svc)} address goes through ${gw}, and ${h} is not under its base domain there, so no record of the gateway covers it.`,
        text: `https://${h}/ is not under ${possessive(gw)} base domain in ${andList(off)}, and Pacto creates no DNS record: the address does not answer there until ${team} points ${h} at ${gw}.`, fix: `Request the DNS record from ${team}, or use an address under ${andList([...new Set(off.map((e) => g.domains![e]))])}.` });
    }
    const runs = g?.running ?? g?.envs;
    if (!runs) return out;
    const miss = o.envs.filter((e) => !runs.includes(e)), placed = miss.filter((e) => g?.running && g.envs?.includes(e));
    const not = placed.length === miss.length ? `${gw} is delivered to ${andList(miss)}, but no target reports it running there yet` : `${gw} does not run in ${andList(miss)} yet`;
    // the addresses that wait, each environment's own (said once when they are the same)
    const at = [...byHost].filter(([, es]) => !es.length || es.some((e) => miss.includes(e))).map(([h]) => `https://${h}/`), addr = `${possessive(o.svc)} address${at.length ? ` ${andList(at)}` : ''}`;
    return miss.length ? [...out, { code: 'GatewayNotRunning', block: b.name, env: miss.join(','), state: 'open', short: `${gw} not running${inEnvs(miss)} yet`, solved: `${addr} no longer waits for ${gw} in ${andList(miss)}`, team: owner, unread: !g?.owner, action: ask, href,
      request: `Please ${placed.length === miss.length ? 'start' : 'deliver'} ${gw} in ${andList(miss)}: ${addr} answers there only once ${gw} runs there.`,
      text: `${addr} answers in ${andList(miss)} only once ${gw} runs there: ${not}.`, fix: `${ask} to ${placed.length === miss.length ? 'start' : 'deliver'} ${gw} in ${andList(miss)}.` }] : out;
  });
}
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
// a published revision's blocks (boxesOf) as the rule reads them: a block goes on the one whose values name it
// (hosts: each route's address per environment, by configuration name, where its environments differ)
export const blocksOfRevision = (cfgs: readonly { name: string; values: Readonly<Record<string, string>>; uses: readonly string[]; offering?: string }[], hosts: Readonly<Record<string, Readonly<Record<string, string>>>> = {}): PBlock[] =>
  cfgs.map((x) => ({ name: x.name, values: x.values, on: cfgs.find((t) => t.uses.includes(x.name))?.name ?? '', ...(x.offering ? { offering: x.offering } : {}), ...(hosts[x.name] && Object.keys(hosts[x.name]).length ? { hosts: hosts[x.name] } : {}) }));

// askTeam (R18-59, RC02: a denied action names who can act and how to reach them): the one Ask of a prerequisite, on every
// surface (the service page, the approve dialog, the builder's review). It copies the request and says where it goes: the
// toast links the team's page, where their contacts and members are, never a bare 'send it to' with nowhere to send it.
export async function askTeam(p: Pick<Prereq, 'request' | 'who' | 'href'>) {
  const ok = await copyRaw(p.request);
  toast(`${ok ? 'Request copied' : 'Copy failed'}. Reach ${p.who} through their page, which lists their contacts`, { href: p.href, ms: 10000 });
}
