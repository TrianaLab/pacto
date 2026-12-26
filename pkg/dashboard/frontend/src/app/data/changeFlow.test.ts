// cold test 13 C15 and M3: one publish label and one route ownership sentence, read by every review
import { it, expect } from 'vitest';
import { publishLabel, routeSign } from './changeFlow.ts';

it('builds every publish label with one rule: the version it makes, else what it adds, else how many changes', () => {
  expect(publishLabel('Publish', { n: 2, name: 'payments-webhooks', ver: '1.9.0', what: 'cache for payments-webhooks' })).toBe('Publish payments-webhooks 1.9.0');
  expect(publishLabel('Request', { n: 1, what: 'database' })).toBe('Request database');
  // r13: a wizard that makes one object (Connect's source) names it, never counting its sentences as changes
  expect(publishLabel('Publish', { n: 5, name: 'argocd', one: true })).toBe('Publish argocd');
  expect(publishLabel('Publish', { n: 5, name: 'payments' })).toBe('Publish 5 changes');
  expect(publishLabel('Publish', { n: 1 })).toBe('Publish 1 change');
  expect(publishLabel('Publish', { n: 2 })).toBe('Publish 2 changes');
  expect(publishLabel('Publish', { n: 1, name: 'x' }), 'no version planned yet: the count').toBe('Publish 1 change');
});

it('says a route belongs to the service the gateway sends traffic to, and what the gateway team keeps', () => {
  expect(routeSign({ name: 'edge-gateway', owner: 'bookings' })).toBe('edge-gateway belongs to team bookings, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team bookings keeps the shared gateway running for every service that routes through it');
});

// V03 (RC02): Who publishes reads the one permission result: never 'You' for a view-only person
import { whoPublishes as wp, VIEW_ONLY_WHY as VOW } from './changeFlow.ts';
import { it as itV, expect as exV } from 'vitest';
itV('V03: a view-only person is never told they publish', () => {
  exV(wp({ view: true })).not.toMatch(/^You\b/);
  exV(wp({ view: true })).toContain('view-only');
  exV(VOW).toContain('Ask them');
  exV(wp({})).toMatch(/^You\./);
});

// R7-08 (RC03): what a write became, one wording for every surface: sent to a team waits for it, never Published
import { writtenSaid, waitsFor } from './changeFlow.ts';
import { it as it2, expect as expect2 } from 'vitest';
it2('R7-08: a change sent to a team says it waits for that team; only a read-back publish says Published', () => {
  const p = [{ ref: 'oci://reg/settings:4@sha256:aa', draft: true }];
  expect2(writtenSaid({ published: p, unconfirmed: [], proposed: 'platform' })).toBe('Proposed, not published yet: it waits for team platform to accept it');
  expect2(writtenSaid({ published: p, unconfirmed: [], proposed: '' })).toBe('Saved as a draft, not published yet: a person accepts it with their own signature');
  expect2(writtenSaid({ published: [{ ref: 'r', draft: false }], unconfirmed: ['r'], proposed: '' })).toBe('Sent, not read back yet: Pacto does not show it as published');
  expect2(writtenSaid({ published: [{ ref: 'r', draft: false }], unconfirmed: [], proposed: '' })).toBe('Published');
  expect2(writtenSaid({ published: [], unconfirmed: [], proposed: '' })).toBe('');
  expect2(waitsFor('team-platform')).toBe('waits for team platform');
});
it2('R7-08: the surfaces that say a write read the one wording', async () => {
  const { readFileSync } = await import('node:fs'); const { join } = await import('node:path');
  const at = (f: string) => readFileSync(join(__dirname, '..', f), 'utf8');
  expect2(at('views/arrives/CfView.svelte')).toMatch(/id="cf-live">\{published \? writtenSaid\(flow\)/);
  expect2(at('views/arrives/ViewSettings.svelte')).toMatch(/waitsOn\('settings:settings'\)/);
  expect2(at('views/arrives/ViewSettings.svelte')).toMatch(/waitsFor\(waiting\)/);
});

// R8-22 (RC58): Show the change (YAML) is YAML: a declaration the server answers as JSON text is written as YAML
import { planFiles as pf } from './changeFlow.ts';
it('shows a JSON declaration as the YAML it is', () => {
  const y = pf({ declarations: '{"acceptVulnerability":{"id":"CVE-1","until":"2026-11-20"},"version":"2.0.0"}' });
  expect(y).toBe('acceptVulnerability:\n  id: CVE-1\n  until: "2026-11-20"\nversion: "2.0.0"');
  expect(pf({ declarations: 'kind: x\n' })).toBe('kind: x\n');
});
