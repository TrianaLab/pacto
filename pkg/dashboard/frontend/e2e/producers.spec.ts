import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// What makes the offerings (515-S5b), against the built WASM demo
// (examples/demo/source_producers.go). The Data sources and offering blocks are
// drawn by the #600 port; this proves the data it reads: /api/fleet/producers
// through the demo's in-tab server, with the same answer the SDK types.

type Identity = { cloud: string; source: string; principal?: string; policy?: string; unknown?: string[]; providerConfig: string; check: string };
type Cluster = { member: string; state: string; needed?: boolean; code?: string; next: string; prompt: string; identity?: Identity };
type Producer = { ref: string; name: string; version: string; type: string; usedBy: string[]; clusters: Cluster[] };
type List = { level: string; completeness: string; asOf: string; producers: Producer[];
  offerings: { offering: string; rendersOn: string; producers: { environment: string; producer: string }[] }[] };

async function producers(page: Page): Promise<{ status: number; raw: string; list: List }> {
  await appReady(page);
  return page.evaluate(async () => {
    const serve = (window as unknown as { __pactoServe: (m: string, p: string, b: null, h: object) => Promise<{ status: number; body: string }> }).__pactoServe;
    const r = await serve('GET', '/api/fleet/producers', null, {});
    return { status: r.status, raw: r.body, list: JSON.parse(r.body) };
  });
}

test.describe('what makes the offerings', () => {
  test('two producers: one installed on the hub only, one missing on eu-prod where it is needed', async ({ page }) => {
    const { status, list } = await producers(page);
    expect(status).toBe(200);
    expect(list.completeness).toBe('complete');
    expect(list.asOf).not.toBe('');
    expect(list.producers.map((p) => p.name)).toEqual(['cloudnative-pg', 'provider-aws']);
    const [cnpg, aws] = list.producers;
    expect(cnpg.clusters.map((c) => [c.member, c.state])).toEqual([['production', 'installed']]);
    const eu = aws.clusters.find((c) => c.member === 'eu-prod')!;
    expect([eu.state, eu.needed, eu.code]).toEqual(['missing', true, 'ProducerNotInstalled']);
    // The install command names each cluster.
    for (const c of aws.clusters) expect(c.next).toBe(`pacto block get ${aws.ref} --detail install --cluster ${c.member}`);
  });

  test('the cloud identity of provider-aws differs per cluster and holds no credential', async ({ page }) => {
    const { raw, list } = await producers(page);
    const ids = list.producers[1].clusters.map((c) => c.identity!);
    expect(ids.map((i) => i.principal)).toEqual([
      'arn:aws:iam::123456789012:role/pacto-provider-aws-production', 'arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod']);
    for (const i of ids) {
      expect(i.policy).toContain('rds:CreateDBInstance');
      expect(i.check).toContain('--attached-policy');
    }
    expect(ids[0].policy).toContain('123456789012');
    expect(ids[1].policy).toContain('210987654321');
    expect(raw).not.toMatch(/secretAccessKey|aws_secret|BEGIN [A-Z ]*PRIVATE KEY/i);
  });

  test('postgresql names a producer per environment', async ({ page }) => {
    const { list } = await producers(page);
    const pg = list.offerings.find((o) => o.offering === 'postgresql')!;
    expect(pg.rendersOn).toBe('workload');
    expect(pg.producers.map((e) => [e.environment, e.producer.split('@')[0].split('/').pop()])).toEqual([
      ['test', 'cloudnative-pg:0.23.0'], ['prod', 'provider-aws:1.14.0']]);
    for (const e of pg.producers) expect(e.producer).toMatch(/@sha256:[0-9a-f]{64}$/);
  });
});
