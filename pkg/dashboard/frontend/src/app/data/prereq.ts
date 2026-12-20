// Cold test 14 B3 and C10, the one prerequisite rule: what a block needs that Pacto does not make, as a typed finding.
// Review (the builder's draft), the approve dialog (the version it delivers) and the service page (the version it runs)
// each hand their blocks to prereqsOf and render what it returns, so no surface says OK while another warns. A finding
// stays a warning until the draft or the revision no longer needs it; Pacto cannot observe DNS, so it never clears one
// on its own. The rule reads the values a block carries, never its kind: a host with an issuer is a certificate, a
// gateway value is a route through a shared gateway, whatever their offerings are called.
import { andList } from '../kit/kit.ts';

// name: the block (configuration) name; values: its values as strings; on: the block it goes on ('' or absent: none)
export type PBlock = { name: string; values: Readonly<Record<string, string>>; on?: string };
export type Prereq = { code: 'HostNeedsDnsRecord' | 'GatewayNotRunning'; block: string; env?: string; text: string; fix: string };

// a host the cluster resolves on its own: a bare Service name or one under the cluster's domain
export const inCluster = (host: string) => !host.includes('.') || /\.(svc|svc\.cluster\.local|cluster\.local)$/i.test(host);
const isRoute = (b: PBlock | undefined) => !!b && ('gateway' in b.values || 'visibility' in b.values);

// svc: the service; envs: where the version these blocks belong to runs or will run; gateways: the environments each
// gateway service runs in (absent: not read yet, so nothing is said about it)
export function prereqsOf(blocks: readonly PBlock[], o: { svc: string; envs: readonly string[]; gateways?: Readonly<Record<string, readonly string[] | undefined>> }): Prereq[] {
  const by = new Map(blocks.map((b) => [b.name, b]));
  return blocks.flatMap((b): Prereq[] => {
    const host = b.values.host ?? '', gw = b.values.gateway ?? '';
    // a certificate's host on a block reached directly (a route's host is its gateway's DNS)
    if (host && b.values.issuer && !inCluster(host) && !isRoute(by.get(b.on ?? ''))) {
      const to = b.on || o.svc;
      return [{ code: 'HostNeedsDnsRecord', block: b.name, text: `${b.name} is valid for ${host}, and Pacto creates no DNS record for it: until your platform team points ${host} at ${to}, the app cannot reach ${to} by that name and TLS fails.`, fix: `Ask your platform team for the DNS record of ${host} before you deliver, or give ${b.name} a host inside the cluster.` }];
    }
    const runs = gw ? o.gateways?.[gw] : undefined;
    if (!runs) return [];
    const miss = o.envs.filter((e) => !runs.includes(e));
    return miss.length ? [{ code: 'GatewayNotRunning', block: b.name, env: miss.join(','), text: `${b.name}'s address${host ? ` https://${host}/` : ''} answers in ${andList(miss)} only once ${gw} runs there: ${gw} does not run in ${andList(miss)} yet.`, fix: `Ask the owner of ${gw} to deliver it to ${andList(miss)}.` }] : [];
  });
}
// whether the address of route block `route` answers in env: the rule's GatewayNotRunning, read by the live link
export const answersIn = (ps: readonly Prereq[], route: string, env: string) => !ps.some((p) => p.code === 'GatewayNotRunning' && p.block === route && (p.env ?? '').split(',').includes(env));
// a published revision's blocks (boxesOf) as the rule reads them: a block goes on the one whose values name it
export const blocksOfRevision = (cfgs: readonly { name: string; values: Readonly<Record<string, string>>; uses: readonly string[] }[]): PBlock[] =>
  cfgs.map((x) => ({ name: x.name, values: x.values, on: cfgs.find((t) => t.uses.includes(x.name))?.name ?? '' }));
