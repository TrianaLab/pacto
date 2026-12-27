// R14-17 (RC67) class property: a route that goes through a shared gateway is edited through one rule (canvas gwCovered).
// For every field the gateway covers, the form never asks it, the block's Add actions and the drawing's attach targets
// never offer its attachable, and the panel's sentence names it, so no surface offers what another says is covered. The
// host leaves the form with a stated reason (Public address), never silently.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { GW_COVERS, gwCovered, coveredSchema, attachablesOn, targetsOf, type Canvas, type AttachPair } from './canvas.ts';

const schema = { properties: { host: {}, visibility: {}, tls: {}, dns: {}, auth: {}, path: {} }, required: ['host', 'visibility'] };
const pairs: AttachPair[] = GW_COVERS.map((x) => ({ attachable: x.attach, target: 'http-route', input: '' }));
const canvas = (gateway: string): Canvas => ({ id: 'c', env: 'dev', scope: 'pay', nodes: [
  { id: 's', kind: 'service', name: 'pay', start: { k: 'existing' }, pub: true },
  { id: 'r', kind: 'offering', name: 'route', offering: 'http-route', values: gateway ? { gateway } : {} },
], edges: [{ id: 'e', kind: 'claim', from: 's', to: 'r' }] } as unknown as Canvas);

it('hides, for every covered field, the field, its attachable and its drawing target, and says why once', () => {
  const c = canvas('edge-gateway'), r = c.nodes[1];
  const cov = gwCovered(r)!;
  expect(cov.gw).toBe('edge-gateway');
  const form = coveredSchema(schema, cov);
  const offered = attachablesOn(c, r, pairs, () => true);
  for (const x of GW_COVERS) {
    expect(form.properties, x.field).not.toHaveProperty(x.field);
    expect(offered, x.attach).not.toContain(x.attach);
    expect(targetsOf(c, x.attach, pairs), x.attach).not.toContain('r');
    expect(cov.why, x.said).toContain(x.said);
  }
  expect(form.properties).not.toHaveProperty('host');
  expect(form.required).toEqual(['visibility']);
  expect(cov.why, 'the host is moved, never removed silently').toMatch(/host is set for each environment under Public address/);
});

it('offers every one of them again on a route with its own gateway', () => {
  const c = canvas(''), r = c.nodes[1];
  expect(gwCovered(r)).toBeNull();
  expect(coveredSchema(schema, null)).toBe(schema);
  expect(attachablesOn(c, r, pairs, () => true).sort()).toEqual(GW_COVERS.map((x) => x.attach).sort());
  for (const x of GW_COVERS) expect(targetsOf(c, x.attach, pairs)).toContain('r');
});

it('reads the rule in every builder surface: the form, the panel sentence and the preview\'s variables', () => {
  const sb = readFileSync(join(__dirname, 'ServiceBuilder.svelte'), 'utf8'), ce = readFileSync(join(__dirname, 'ConnectionEnv.svelte'), 'utf8');
  expect(sb).toMatch(/sc = coveredSchema\(sc, gwCovered\(n\)\)/);
  expect(sb).toMatch(/data-cb-viagw>\{gwCovered\(selN\)\?\.why\}/);
  expect(sb).not.toMatch(/so those stay empty here/);
  // R15-fields: both read the TLS variables from the served record (GET /api/block/connection tls)
  expect(sb).toMatch(/certsOf\(tlsOf\(c, u\.n\.id\)\)/);
  expect(ce).toMatch(/tlsVarsAll = \$derived\(\(conn\?\.tls/);
});
