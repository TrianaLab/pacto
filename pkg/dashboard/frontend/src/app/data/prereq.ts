// Cold test 14 B3 and C10, the one prerequisite rule: what a block needs that Pacto does not make, as a typed finding.
// Review (the builder's draft), the approve dialog (the version it delivers) and the service page (the version it runs)
// each hand their blocks to prereqsOf and render what it returns, so no surface says OK while another warns. A finding
// stays a warning until the draft or the revision no longer needs it; Pacto cannot observe DNS, so it never clears one
// on its own. The rule reads the values a block carries, never its kind: a host with an issuer is a certificate, a
// gateway value is a route through a shared gateway, whatever their offerings are called.
import { andList, detailHref } from '../kit/kit.ts';

// name: the block (configuration) name; values: its values as strings; on: the block it goes on ('' or absent: none)
// offering: the offering it is made from (absent: its name says it), which names the client settings TLS turns on
export type PBlock = { name: string; values: Readonly<Record<string, string>>; on?: string; offering?: string };
// cold test 15 C1: a finding is a record with a state (open while the blocks need it, resolved once a draft no longer does),
// the team that owns the next step, the action that asks it (its label, the page of that team, and the request to send)
// and, when Pacto can fix it itself, the value that does (use: the block's host)
// cold test 16 C1: a manual change (the workload change a certificate needs) is a finding too, owned by the service's team;
// Pacto cannot observe a workload's mounts, so it stays open (the service reads "Compliant, 1 open to-do") until it can
export type Prereq = { code: 'HostNeedsDnsRecord' | 'GatewayNotRunning' | 'WorkloadNeedsTls' | 'GatewayCertMissing'; block: string; env?: string; text: string; fix: string; solved: string; state: 'open' | 'resolved'; team: string; action: string; href: string; request: string; use?: { block: string; host: string } };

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
const covers = (cert: string, host: string) => { const c = cert.toLowerCase(), h = host.toLowerCase(); return c === h || (c.startsWith('*.') && h.endsWith(c.slice(1)) && !h.slice(0, -c.length + 1).includes('.')); };
const isRoute = (b: PBlock | undefined) => !!b && ('gateway' in b.values || 'visibility' in b.values);

// svc: the service; envs: where the version these blocks belong to runs or will run; gateways: what is read of each
// gateway service, the environments it runs in and the hosts its certificates cover (absent: not read yet, so nothing is
// said about it); owner: the service's team, which owns its workload change
// delivered: the blocks already run in envs (the service page), so the words say what fails now, never "before you deliver"
// platform: the team that owns the installation's DNS (the certificate offering's owner, 'platform' when unread)
export function prereqsOf(blocks: readonly PBlock[], o: { svc: string; envs: readonly string[]; gateways?: Readonly<Record<string, { envs?: readonly string[]; certs?: readonly string[] } | undefined>>; delivered?: boolean; platform?: string; owner?: string }): Prereq[] {
  const by = new Map(blocks.map((b) => [b.name, b]));
  const team = o.platform || 'platform', where = o.envs.length ? ` in ${andList([...o.envs])}` : '';
  return blocks.flatMap((b): Prereq[] => {
    const host = b.values.host ?? '', gw = b.values.gateway ?? '', issuer = b.values.issuer ?? '';
    const out: Prereq[] = [];
    // cold test 16 C1: a certificate on a block the app connects to changes the app's workload, which Pacto does not edit
    const t = by.get(b.on ?? '');
    if (host && issuer && t && !isRoute(t)) {
      const x = tlsRecord(o.svc, b.name, host, issuer, t.name), vs = tlsVars(x, { offering: t.offering || t.name }), own = o.owner || o.svc;
      out.push({ code: 'WorkloadNeedsTls', block: b.name, state: 'open', solved: `${o.svc} no longer connects to ${t.name} over ${b.name}`, team: own, action: 'Copy the workload change', href: detailHref(o.owner ? 'team' : 'svc', own),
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
      out.push({ code: 'HostNeedsDnsRecord', block: b.name, state: 'open', solved: `${b.name} no longer needs a DNS record for ${host}`, team, action: `Request the DNS record from ${team}`, href: detailHref('team', team),
        request: `Please add a DNS record for ${host} that points at ${to}, the ${b.on ? 'block' : 'service'} of ${o.svc}${where}: its certificate ${b.name} is valid for that name, and Pacto creates no DNS record.`,
        text: `${b.name} is valid for ${host}, and Pacto creates no DNS record for it: until ${team} points ${host} at ${to}, the app cannot reach ${to} by that name and TLS fails.`,
        fix: use ? `Request the DNS record from ${team} (${fails}), or use ${to}, the name the app already reaches it by inside the cluster: it needs no DNS record.` : `Request the DNS record from ${team}: ${fails}.`, ...(use ? { use } : {}) });
    }
    // cold test 16 C1: an address through a shared gateway answers over HTTPS only once a certificate of the gateway covers it
    const certs = gw ? o.gateways?.[gw]?.certs : undefined;
    if (host && certs && !host.includes('*') && !certs.some((x) => covers(x, host))) out.push({ code: 'GatewayCertMissing', block: b.name, state: 'open', solved: `${gw} has a certificate for ${host}`, team: gw, action: `Ask the owner of ${gw}`, href: detailHref('svc', gw),
      request: `Please add a certificate for ${host} to ${gw}: ${o.svc}'s address https://${host}/ goes through ${gw}, ${certs.length ? `whose certificates cover only ${andList([...certs])}` : 'which has no certificate'}.`,
      text: `https://${host}/ goes through ${gw}, and ${certs.length ? `its certificates cover only ${andList([...certs])}` : `${gw} has no certificate`}: TLS fails for ${host} until one covers it.`, fix: `Ask the owner of ${gw} for a certificate that covers ${host}.` });
    const runs = gw ? o.gateways?.[gw]?.envs : undefined;
    if (!runs) return out;
    const miss = o.envs.filter((e) => !runs.includes(e));
    return miss.length ? [...out, { code: 'GatewayNotRunning', block: b.name, env: miss.join(','), state: 'open', solved: `${b.name}'s address no longer waits for ${gw} in ${andList(miss)}`, team: gw, action: `Ask the owner of ${gw}`, href: detailHref('svc', gw),
      request: `Please deliver ${gw} to ${andList(miss)}: ${o.svc}'s address${host ? ` https://${host}/` : ''} answers there only once ${gw} runs there.`,
      text: `${b.name}'s address${host ? ` https://${host}/` : ''} answers in ${andList(miss)} only once ${gw} runs there: ${gw} does not run in ${andList(miss)} yet.`, fix: `Ask the owner of ${gw} to deliver it to ${andList(miss)}.` }] : out;
  });
}
// the findings of before that after no longer has, resolved: what a draft fixes, said beside what stays open
export const resolvedBy = (before: readonly Prereq[], after: readonly Prereq[]): Prereq[] =>
  before.filter((p) => !after.some((q) => q.code === p.code && q.block === p.block)).map((p) => ({ ...p, state: 'resolved' as const }));
// the count a result line carries: "1 open to-do", '' with none
export const openSaid = (ps: readonly Prereq[]) => { const n = ps.filter((p) => p.state === 'open').length; return n ? `${n} open to-do${n > 1 ? 's' : ''}` : ''; };
// cold test 16 C1: whether the address of route block `route` answers in env, read by every live link: only once nothing
// stays open on it (its gateway runs there, a gateway certificate covers it, its DNS record exists)
export const answersIn = (ps: readonly Prereq[], route: string, env: string) => !ps.some((p) => p.state === 'open' && p.block === route && (!p.env || p.env.split(',').includes(env)));
// a published revision's blocks (boxesOf) as the rule reads them: a block goes on the one whose values name it
export const blocksOfRevision = (cfgs: readonly { name: string; values: Readonly<Record<string, string>>; uses: readonly string[]; offering?: string }[]): PBlock[] =>
  cfgs.map((x) => ({ name: x.name, values: x.values, on: cfgs.find((t) => t.uses.includes(x.name))?.name ?? '', ...(x.offering ? { offering: x.offering } : {}) }));
