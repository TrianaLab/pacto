// Cold test 14 B3 and C10, the one prerequisite rule: what a block needs that Pacto does not make, as a typed finding.
// Review (the builder's draft), the approve dialog (the version it delivers) and the service page (the version it runs)
// each hand their blocks to prereqsOf and render what it returns, so no surface says OK while another warns. A finding
// stays a warning until the draft or the revision no longer needs it; Pacto cannot observe DNS, so it never clears one
// on its own. The rule reads the values a block carries, never its kind: a host with an issuer is a certificate, a
// gateway value is a route through a shared gateway, whatever their offerings are called.
import { andList, detailHref } from '../kit/kit.ts';

// name: the block (configuration) name; values: its values as strings; on: the block it goes on ('' or absent: none)
export type PBlock = { name: string; values: Readonly<Record<string, string>>; on?: string };
// cold test 15 C1: a finding is a record with a state (open while the blocks need it, resolved once a draft no longer does),
// the team that owns the next step, the action that asks it (its label, the page of that team, and the request to send)
// and, when Pacto can fix it itself, the value that does (use: the block's host)
export type Prereq = { code: 'HostNeedsDnsRecord' | 'GatewayNotRunning'; block: string; env?: string; text: string; fix: string; solved: string; state: 'open' | 'resolved'; team: string; action: string; href: string; request: string; use?: { block: string; host: string } };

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
const isRoute = (b: PBlock | undefined) => !!b && ('gateway' in b.values || 'visibility' in b.values);

// svc: the service; envs: where the version these blocks belong to runs or will run; gateways: the environments each
// gateway service runs in (absent: not read yet, so nothing is said about it)
// delivered: the blocks already run in envs (the service page), so the words say what fails now, never "before you deliver"
// platform: the team that owns the installation's DNS (the certificate offering's owner, 'platform' when unread)
export function prereqsOf(blocks: readonly PBlock[], o: { svc: string; envs: readonly string[]; gateways?: Readonly<Record<string, readonly string[] | undefined>>; delivered?: boolean; platform?: string }): Prereq[] {
  const by = new Map(blocks.map((b) => [b.name, b]));
  const team = o.platform || 'platform', where = o.envs.length ? ` in ${andList([...o.envs])}` : '';
  return blocks.flatMap((b): Prereq[] => {
    const host = b.values.host ?? '', gw = b.values.gateway ?? '', issuer = b.values.issuer ?? '';
    // a certificate's host on a block reached directly (a route's host is its gateway's DNS)
    if (host && issuer && !inCluster(host) && !isRoute(by.get(b.on ?? ''))) {
      const to = b.on || o.svc;
      // the fix Pacto makes itself is offered only when the one host rule accepts it (cold test 15 B1)
      // (never once delivered: a certificate's host is set once, so a running one keeps its name)
      const use = !o.delivered && !hostError(to, issuer, []) ? { block: b.name, host: to } : undefined;
      const fails = o.delivered ? 'TLS fails until it exists' : 'deliver once it exists';
      return [{ code: 'HostNeedsDnsRecord', block: b.name, state: 'open', solved: `${b.name} no longer needs a DNS record for ${host}`, team, action: `Request the DNS record from ${team}`, href: detailHref('team', team),
        request: `Please add a DNS record for ${host} that points at ${to}, the ${b.on ? 'block' : 'service'} of ${o.svc}${where}: its certificate ${b.name} is valid for that name, and Pacto creates no DNS record.`,
        text: `${b.name} is valid for ${host}, and Pacto creates no DNS record for it: until ${team} points ${host} at ${to}, the app cannot reach ${to} by that name and TLS fails.`,
        fix: use ? `Request the DNS record from ${team} (${fails}), or use ${to}, the name the app already reaches it by inside the cluster: it needs no DNS record.` : `Request the DNS record from ${team}: ${fails}.`, ...(use ? { use } : {}) }];
    }
    const runs = gw ? o.gateways?.[gw] : undefined;
    if (!runs) return [];
    const miss = o.envs.filter((e) => !runs.includes(e));
    return miss.length ? [{ code: 'GatewayNotRunning', block: b.name, env: miss.join(','), state: 'open', solved: `${b.name}'s address no longer waits for ${gw} in ${andList(miss)}`, team: gw, action: `Ask the owner of ${gw}`, href: detailHref('svc', gw),
      request: `Please deliver ${gw} to ${andList(miss)}: ${o.svc}'s address${host ? ` https://${host}/` : ''} answers there only once ${gw} runs there.`,
      text: `${b.name}'s address${host ? ` https://${host}/` : ''} answers in ${andList(miss)} only once ${gw} runs there: ${gw} does not run in ${andList(miss)} yet.`, fix: `Ask the owner of ${gw} to deliver it to ${andList(miss)}.` }] : [];
  });
}
// the findings of before that after no longer has, resolved: what a draft fixes, said beside what stays open
export const resolvedBy = (before: readonly Prereq[], after: readonly Prereq[]): Prereq[] =>
  before.filter((p) => !after.some((q) => q.code === p.code && q.block === p.block)).map((p) => ({ ...p, state: 'resolved' as const }));
// the count a result line carries: "1 open prerequisite", '' with none
export const openSaid = (ps: readonly Prereq[]) => { const n = ps.filter((p) => p.state === 'open').length; return n ? `${n} open prerequisite${n > 1 ? 's' : ''}` : ''; };
// whether the address of route block `route` answers in env: the rule's GatewayNotRunning, read by the live link
export const answersIn = (ps: readonly Prereq[], route: string, env: string) => !ps.some((p) => p.code === 'GatewayNotRunning' && p.block === route && (p.env ?? '').split(',').includes(env));
// a published revision's blocks (boxesOf) as the rule reads them: a block goes on the one whose values name it
export const blocksOfRevision = (cfgs: readonly { name: string; values: Readonly<Record<string, string>>; uses: readonly string[] }[]): PBlock[] =>
  cfgs.map((x) => ({ name: x.name, values: x.values, on: cfgs.find((t) => t.uses.includes(x.name))?.name ?? '' }));
