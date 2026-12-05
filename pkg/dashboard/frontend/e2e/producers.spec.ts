import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// What makes the offerings (515-S5b), against the built WASM demo
// (examples/demo/source_producers.go). The Data sources and offering blocks are
// drawn by the #600 port; this proves the data it reads: GET /api/block/list and
// /api/block/get (detail install, detail schema and the summary) through the
// demo's in-tab server, over the same kernel the CLI and MCP read.

type Identity = { cloud: string; source: string; principal?: string; policy?: unknown; unknown?: string[]; providerConfig: string; check: string };
type Cluster = { member: string; state: string; code?: string; next: string; prompt: string; identity?: Identity };
type Install = { producer: string; name: string; level: string; completeness: string; asOf: string; usedBy: string[]; clusters: Cluster[] };
type Need = { kind: string; name: string; ref?: string; environments?: string[] };

async function serve(page: Page, path: string): Promise<{ status: number; raw: string; body: Record<string, unknown> }> {
  return page.evaluate(async (p) => {
    const s = (window as unknown as { __pactoServe: (m: string, p: string, b: null, h: object) => Promise<{ status: number; body: string }> }).__pactoServe;
    const r = await s('GET', p, null, {});
    return { status: r.status, raw: r.body, body: JSON.parse(r.body) };
  }, path);
}

/** producers lists the demo's producers, then reads each one's install detail. */
async function producers(page: Page): Promise<{ raw: string; installs: Install[] }> {
  await appReady(page);
  const list = await serve(page, '/api/block/list?kind=producer');
  expect(list.status).toBe(200);
  const refs = (list.body.blocks as { ref: string }[]).map((b) => b.ref);
  let raw = '';
  const installs: Install[] = [];
  for (const ref of refs) {
    const r = await serve(page, `/api/block/get?detail=install&ref=${encodeURIComponent(ref)}`);
    expect(r.status).toBe(200);
    raw += r.raw;
    installs.push(r.body.install as Install);
  }
  return { raw, installs };
}

test.describe('what makes the offerings', () => {
  test('two producers: one installed on the hub only, one missing on eu-prod', async ({ page }) => {
    const { installs } = await producers(page);
    expect(installs.map((p) => p.name)).toEqual(['cloudnative-pg', 'provider-aws']);
    const [cnpg, aws] = installs;
    for (const p of installs) {
      expect([p.completeness, p.level, p.usedBy]).toEqual(['complete', 'govern', ['postgresql']]);
      expect(p.asOf).not.toBe('');
    }
    expect(cnpg.clusters.map((c) => [c.member, c.state])).toEqual([['production', 'installed']]);
    const eu = aws.clusters.find((c) => c.member === 'eu-prod')!;
    expect([eu.state, eu.code]).toEqual(['missing', 'ProducerNotInstalled']);
    // The install command names each cluster.
    for (const c of aws.clusters) expect(c.next).toBe(`pacto block get ${aws.producer} --detail install --cluster ${c.member}`);
  });

  test('the cloud identity of provider-aws differs per cluster and holds no credential', async ({ page }) => {
    const { raw, installs } = await producers(page);
    const ids = installs[1].clusters.map((c) => c.identity!);
    expect(ids.map((i) => i.principal)).toEqual([
      'arn:aws:iam::123456789012:role/pacto-provider-aws-production', 'arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod']);
    for (const i of ids) {
      expect(JSON.stringify(i.policy)).toContain('rds:CreateDBInstance');
      expect(i.check).toContain('--attached-policy');
    }
    expect(JSON.stringify(ids[0].policy)).toContain('123456789012');
    expect(JSON.stringify(ids[1].policy)).toContain('210987654321');
    expect(raw).not.toMatch(/secretAccessKey|aws_secret|BEGIN [A-Z ]*PRIVATE KEY/i);
  });

  test('one cluster narrows the install detail', async ({ page }) => {
    const { installs } = await producers(page);
    const r = await serve(page, `/api/block/get?detail=install&cluster=eu-prod&ref=${encodeURIComponent(installs[1].producer)}`);
    expect((r.body.install as Install).clusters.map((c) => c.member)).toEqual(['eu-prod']);
  });

  test('postgresql names a producer per environment', async ({ page }) => {
    await appReady(page);
    const list = await serve(page, '/api/block/list?kind=offering');
    const pg = (list.body.blocks as { name: string; ref: string }[]).find((b) => b.name === 'postgresql')!;
    const r = await serve(page, `/api/block/get?ref=${encodeURIComponent(pg.ref)}`);
    expect(r.body.rendersOn).toBe('workload');
    const needs = (r.body.requires as Need[]).filter((n) => n.kind === 'producer');
    expect(needs.map((n) => [n.environments, n.ref!.split('@')[0].split('/').pop()])).toEqual([
      [['prod'], 'provider-aws:1.14.0'], [['test'], 'cloudnative-pg:0.23.0']]);
    for (const n of needs) expect(n.ref).toMatch(/@sha256:[0-9a-f]{64}$/);
  });
});
