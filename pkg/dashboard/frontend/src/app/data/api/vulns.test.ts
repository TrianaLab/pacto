import { describe, it, expect } from 'vitest';
import { vGatesOf, vLine, found, perService, whereOf, ageWords, vulnWords, scanAge, type AffectedItem, reasonWords } from './vulns.ts';
import type { ProductAffected, DeliveryEnvironments, AffectedGate } from '../../../lib/api.ts';
import { fromWire } from '../fact.svelte.ts';
import { gateStrip, vState } from '../flows/vuln.ts';

const item = (o: Partial<AffectedItem>): AffectedItem => ({ service: 's', serviceKey: 'service:s', revision: { key: 's@1' }, status: 'affected', runsIn: [], runsInTotal: 0, consumers: { items: [], total: 0 }, ...o }) as AffectedItem;

describe('vulns', () => {
  it('reads a scan age through durText, and how old a scan was at the snapshot', () => {
    expect([ageWords('168h'), ageWords('72h30m'), ageWords('1h0m0s'), ageWords('7d')]).toEqual(['7 days', '3 days', '1 hour', '7d']);
    expect([ageWords('1h0m30s'), ageWords('45s'), ageWords('0s'), ageWords('1h30m15.5s')]).toEqual(['1 hour', '45 seconds', 'under a second', '1 hour 30 minutes']);
    // RC10: from the served threshold; a severity or scan age the Stage leaves out is the installation's, never a figure made up
    expect(vulnWords({ severity: 'critical', maxScanAge: '168h' })).toBe('No confirmed vulnerability at or above critical unless a VEX statement or an exception covers it; no SBOM or a scan older than 7 days reads Unknown and waits for a person.');
    expect(vulnWords({})).toBe("No confirmed vulnerability at or above the installation's severity unless a VEX statement or an exception covers it; no SBOM or a scan older than the installation's scan age reads Unknown and waits for a person.");
    expect(scanAge('2026-12-06T10:00:00Z', '2026-12-07T16:30:00Z')).toBe('1 day 6 hours old');
    expect([scanAge('2026-12-08T10:00:00Z', '2026-12-07T16:30:00Z'), scanAge('2026-12-06T10:00:00Z', '')]).toEqual(['', '']);
  });
  it('reads each environment whose Stages declare a vulnerability gate once, with the threshold the server serves', () => {
    const rule = 'No open vulnerability at or above high in a signed scan no older than 72h (on 1 of 2 Stages)';
    const env = { ladders: [{ segments: [{ from: 'a', to: 'prod', gates: [{ type: 'check', rule: 'x' }, { type: 'vuln', rule, threshold: { severity: 'high', maxScanAge: '72h' } }] }] }, { segments: [{ from: 'b', to: 'prod', gates: [{ type: 'vuln', rule: 'at or above low', threshold: { severity: 'low' } }] }] }] } as unknown as DeliveryEnvironments;
    expect(vGatesOf(env)).toEqual([{ into: 'prod', th: { severity: 'high', maxScanAge: '72h' }, rule }]);
  });
  it('renders the served gate verdicts: the production environment the server marks, never a judgement of its own (R15-fields)', () => {
    const g = (environment: string, production: boolean, result: AffectedGate['result'], code?: AffectedGate['code']): AffectedGate => ({ environment, production, result, code, message: `${result} words`, minSeverity: 'high', maxScanAge: '72h' });
    // a critical carrier the server passes (an exception it read) stays a pass: the client never re-judges the severity
    const a = item({ service: 'a', severity: 'critical', gates: [g('staging', false, 'Unknown', 'ScanTooOld'), g('eu-prod', true, 'Pass')] });
    const b = item({ service: 'b', severity: 'low', gates: [g('eu-prod', true, 'Fail', 'VulnerabilityBlocksPromotion')] });
    const s = gateStrip([a, b, item({ service: 'c' })]);
    expect(s.env?.environment).toBe('eu-prod');
    expect(s.rows.map((r) => [r.it.service, r.g.result, r.g.code])).toEqual([['a', 'Pass', undefined], ['b', 'Fail', 'VulnerabilityBlocksPromotion']]);
    // no production gate: the first gate the server serves; none: no strip
    expect(gateStrip([item({ gates: [g('staging', false, 'Unknown', 'ScanTooOld')] })]).env?.environment).toBe('staging');
    expect(gateStrip([item({})])).toEqual({ env: null, rows: [] });
  });
  it('groups a revision in production by the served flag, never by its name', () => {
    expect(vState(item({ runsIn: [{ target: 't', environment: 'preprod' }] })).where).toBe('running');
    expect(vState(item({ runsIn: [{ target: 't', environment: 'live' }], production: true })).where).toBe('production');
  });
  it('counts services, not revisions, and never calls an answer of unknown rows found', () => {
    const a = { summary: { affected: 3, notAffected: 1, underInvestigation: 0, unknown: 4, notFound: 0 }, items: [
      item({ service: 'r', serviceKey: 'service:r', owner: 'pay', runsIn: [{ target: 't', environment: 'prod' }], production: true }), item({ service: 'r', serviceKey: 'service:r', revision: { key: 'r@0' } }),
      item({ service: 'b', serviceKey: 'service:b' }), item({ service: 'l', serviceKey: 'service:l', status: 'notAffected' }), item({ service: 'w', serviceKey: 'service:w', status: 'unknown', reason: 'noSbom' })] } as unknown as ProductAffected;
    // the counts are served (pkg/facts cve.*, TestPageFigures); vLine only words them
    const F = (total: number, unit: string, known = true) => fromWire({ key: '', total, known, rows: [], unit, scope: {}, asOf: '' });
    const c = { aff: F(2, 'service'), run: F(1, 'service'), prod: F(1, 'service'), elsewhere: F(0, 'service'), none: F(1, 'service'), vex: F(1, 'service'), unk: F(4, 'revision'), owners: F(1, 'owner') };
    expect(vLine({ ...c, prod: F(0, 'service', false) })).toBe('2 services affected, 1 running; 1 not affected (VEX); 4 revisions with no SBOM or no fresh scan (Unknown, never clean)');
    expect(vLine(c)).toBe('2 services affected, 1 in production; 1 not affected (VEX); 4 revisions with no SBOM or no fresh scan (Unknown, never clean)');
    expect(perService(a.items!).map((x) => x.service)).toEqual(['r', 'b', 'l', 'w']);
    expect(found(a)).toBe(true);
    expect(whereOf(item({ runsIn: [{ target: 'c1/payments-eu/Deployment/r' }, { target: 'c1/payments-us/Deployment/r' }], runsInTotal: 2 }))).toBe('payments-eu, payments-us'); // text diet: no target count beside the names
    expect(whereOf(item({}))).toBe('');
    expect(found({ ...a, summary: { ...a.summary, affected: 0, notAffected: 0 } })).toBe(false);
  });
});

describe('reasonWords', () => {
  it('reads an unknown reason as words and keeps an identifier it does not know', () => {
    expect([reasonWords('noSbom'), reasonWords('scanTooOld'), reasonWords('somethingNew'), reasonWords(undefined)]).toEqual(['no SBOM', 'scan too old', 'somethingNew', 'no evidence']);
  });
});
