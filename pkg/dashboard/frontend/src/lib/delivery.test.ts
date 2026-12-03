import { describe, it, expect, beforeEach, vi } from 'vitest';
import { publisherSourceLabel } from './publisherSource.ts';
import { entityMiraURL } from './mira.ts';
import {
  typeLabel, decisionLabel, shortDigest, decisionAsked, cliDecision,
  keepPending, pendingFor, dropPending, miraLink, miraServiceLink, predictionLabel, authTimeText,
  versionLabel, shortDigests, digestParts, sentence, timeLabel,
  verdictBadge, isBreaking, andList, reasonWords, verificationLabel, outcomeTone, reasonAfter, actorBadge, autonomyOf, unknownHelp, undoCause, UNKNOWN_DOCS,
  exceptParam, exceptList, offerLabel, checkText, watchText, progressStamp, isCommand, offerRequest, lifecycleWords,
  causeText, historyRange, rangeBounds, samePerson, classSourceLabel, accessSourceLabel, gateLabel, applierLine, serverNow,
  placementTip, ladderCommand, memberStateLabel, placementSourceLabel, memberRefusalLine, pausedTip, RAMP_TYPE,
} from './delivery.ts';
import { envStateWord } from './envFigure.ts';
import { changeSummary } from './changeFigure.ts';
import {
  parseHash, deliveryInboxUrl, deliveryEnvironmentsUrl, deliveryPublishUrl, deliveryAutonomyUrl, deliveryHistoryUrl, deliveryChangeUrl,
} from './router.ts';

describe('samePerson', () => {
  it('ignores case and padding, and never matches an empty name', () => {
    expect(samePerson('dana@example.com', ' Dana@Example.com ')).toBe(true);
    expect(samePerson('dana', 'carol')).toBe(false);
    expect(samePerson('', '')).toBe(false);
    expect(samePerson(undefined, undefined)).toBe(false);
    expect(samePerson('dana', undefined)).toBe(false);
  });
});

describe('delivery labels', () => {
  it('names types, decisions and predictions in plain words', () => {
    // The CRD, the CLI and the docs say freeze; so does the dashboard.
    expect(typeLabel('delivery.pacto.trianalab.io/unfreeze')).toBe('Unfreeze');
    expect(typeLabel('delivery.pacto.trianalab.io/freeze')).toBe('Freeze');
    expect(typeLabel('delivery.pacto.trianalab.io/acknowledge')).toBe('Acknowledge upstream');
    expect(typeLabel('delivery.pacto.trianalab.io/trust')).toBe('Confirm publisher');
    // A history row names an adopt in a word, not its long type (layout-matrix delivery history).
    expect(typeLabel('delivery.pacto.trianalab.io/adopt')).toBe('Adopt');
    expect(typeLabel('example.com/migrate')).toBe('example.com/migrate');
    expect(typeLabel(undefined)).toBe('Change');
    expect(decisionLabel('accept-unknown')).toBe('Accept the unknown');
    expect(decisionLabel('other')).toBe('other');
    expect(decisionLabel(undefined)).toBe('');
    expect(predictionLabel('Held')).toMatch(/person/);
    expect(predictionLabel('Odd')).toBe('Odd');
    expect(predictionLabel(undefined)).toBe('');
  });

  it('shortens digests and reads sign-in times', () => {
    expect(shortDigest('sha256:0123456789abcdef')).toBe('0123456789ab');
    expect(shortDigest('abc')).toBe('abc');
    expect(shortDigest(undefined)).toBe('');
    // A level name is not a digest: cut, it reads auto-nonbrea.
    expect(shortDigest('auto-nonbreaking')).toBe('auto-nonbreaking');
    expect(authTimeText('1792560000')).toBe(new Date(1792560000 * 1000).toISOString());
    expect(authTimeText('soon')).toBe('soon');
    expect(authTimeText(undefined)).toBe('');
  });
});

describe('decisionAsked', () => {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- fixture
  const op = (status: any): any => ({ metadata: { name: 'x' }, spec: {}, status });
  it('asks what the plan named before the change ships', () => {
    expect(decisionAsked(op({ plan: { floor: { decision: 'approve' } } }))).toBe('approve');
  });
  it('asks to accept the unknown after it shipped or when the plan names nothing', () => {
    expect(decisionAsked(op({ applied: true, plan: { floor: { decision: 'approve' } } }))).toBe('accept-unknown');
    expect(decisionAsked(op({}))).toBe('accept-unknown');
    expect(decisionAsked(undefined)).toBe('accept-unknown');
  });
});

describe('the CLI and the decision kept across a fresh login', () => {
  it('builds the decide command', () => {
    expect(cliDecision('prod', 'op1', 'approve')).toBe('pacto delivery approve -n prod op1 --decision approve');
  });


  describe('the decision kept across a fresh login', () => {
    beforeEach(() => sessionStorage.clear());
    it('is returned only for the same change and can be dropped', () => {
      keepPending({ namespace: 'prod', name: 'op1', decision: 'reject', note: 'no' });
      expect(pendingFor('prod', 'op1')).toEqual({ namespace: 'prod', name: 'op1', decision: 'reject', note: 'no' });
      expect(pendingFor('prod', 'op2')).toBeNull();
      dropPending();
      expect(pendingFor('prod', 'op1')).toBeNull();
    });
    it('survives garbage in storage', () => {
      sessionStorage.setItem('pacto.delivery.pending', '{');
      expect(pendingFor('prod', 'op1')).toBeNull();
    });
  });
});

describe('miraLink', () => {
  const query = JSON.stringify({ signal: 'traces', where: [{ attr: 'service.name', eq: 'payments' }, { field: 'status_code', eq: 2 }, { attr: 'x', gte: 3 }, { nothing: 1 }] });
  it('links to Mira with the same filter', () => {
    const href = miraLink({ query }, 'https://mira.example/')!;
    expect(href.startsWith('https://mira.example/#/traces?q=')).toBe(true);
    expect(decodeURIComponent(href.split('q=')[1].split('&')[0])).toBe('service.name="payments" status_code=2 x>=3');
    expect(href.endsWith('&range=all')).toBe(true);
  });
  it('gives no link without a web address or a Mira query', () => {
    expect(miraLink({ query }, '')).toBeNull();
    expect(miraLink({ query }, 'javascript:alert(1)')).toBeNull();
    expect(miraLink({}, 'https://m')).toBeNull();
    expect(miraLink(undefined, 'https://m')).toBeNull();
    expect(miraLink({ query: 'not json' }, 'https://m')).toBeNull();
    expect(miraLink({ query: '{"where":[]}' }, 'https://m')).toBeNull();
    expect(miraLink({ query: '{"signal":"logs"}' }, 'https://m')).toBe('https://m/#/logs?q=&range=all');
  });
});

describe('delivery routes', () => {
  it('parse and build every delivery view', () => {
    expect(parseHash('#/delivery')).toEqual({ view: 'delivery-inbox', params: {} });
    expect(parseHash(deliveryInboxUrl()).view).toBe('delivery-inbox');
    expect(parseHash('#/delivery/nonsense').view).toBe('not-found');
    expect(parseHash(deliveryEnvironmentsUrl()).view).toBe('delivery-environments');
    expect(parseHash(deliveryPublishUrl()).view).toBe('delivery-publish');
    expect(parseHash(deliveryHistoryUrl())).toEqual({ view: 'delivery-history', params: {} });
    expect(deliveryHistoryUrl({ namespace: 'prod' })).toBe('#/delivery/history');
    expect(parseHash(deliveryHistoryUrl({ namespace: 'prod', stage: 'pay ments' }))).toEqual({
      view: 'delivery-history', params: { namespace: 'prod', stage: 'pay ments' },
    });
    expect(parseHash(deliveryChangeUrl('prod', 'a/b'))).toEqual({ view: 'delivery-change', params: { namespace: 'prod', name: 'a/b' } });
  });

  it('keep the page and the filter of every list in the URL', () => {
    expect(parseHash(deliveryInboxUrl({ held: 25, q: 'pay' }))).toEqual({ view: 'delivery-inbox', params: { held: '25', q: 'pay' } });
    expect(parseHash(deliveryAutonomyUrl({ offset: 50, blockers: 25 })).params).toEqual({ offset: '50', blockers: '25' });
    expect(parseHash(deliveryPublishUrl({ limit: 100 })).params).toEqual({ limit: '100' });
    expect(parseHash('#/delivery/environments?namespace=prod&offset=25&junk=1').params).toEqual({ offset: '25' });
    expect(deliveryHistoryUrl({ namespace: 'prod', stage: 'pay', offset: 50 })).toBe('#/delivery/history?namespace=prod&stage=pay&offset=50');
    expect(deliveryHistoryUrl({ offset: 10, q: '' })).toBe('#/delivery/history?offset=10');
    // A service page's exact service and domain survive the round trip; a
    // domain without a service narrows nothing.
    expect(parseHash(deliveryEnvironmentsUrl({ service: 'pay', domain: 'ghcr.io/a' })).params).toEqual({ service: 'pay', domain: 'ghcr.io/a' });
    expect(parseHash(deliveryHistoryUrl({ service: 'pay' })).params).toEqual({ service: 'pay' });
    expect(parseHash('#/delivery/history?domain=ghcr.io%2Fa').params).toEqual({});
    // A figure's links carry the Autonomy level and the folded station's except.
    expect(parseHash(deliveryAutonomyUrl({ level: 'advise' })).params).toEqual({ level: 'advise' });
    const except = exceptParam(['prod', 'a,b']);
    expect(parseHash(deliveryEnvironmentsUrl({ except })).params).toEqual({ except });
    expect(parseHash(deliveryInboxUrl({ except })).params).toEqual({ except });
  });
});

describe('names and versions', () => {
  const D = 'sha256:' + 'ab'.repeat(32);
  it('names a digest by its version when known', () => {
    expect(versionLabel(D, { [D]: '2.4.0' })).toBe('2.4.0');
    expect(versionLabel(D, {})).toBe('abababababab');
    expect(versionLabel(D, null)).toBe('abababababab');
    expect(versionLabel(undefined, { [D]: '1' })).toBe('');
  });

  it('shortens full digests inside sentences and turns notes into sentences', () => {
    expect(shortDigests(`promote ${D} on Stage x`)).toBe('promote sha256:abababa on Stage x');
    expect(shortDigests(undefined)).toBe('');
    expect(shortDigests(`${D} -> x`, { [D]: '2.4.0' })).toBe('2.4.0 (abababababab) -> x');
    expect(sentence(`the Stage runs ${D}`)).toBe('The Stage runs sha256:abababa.');
    expect(sentence('Done!')).toBe('Done!');
    expect(sentence('  ')).toBe('');
    expect(sentence(undefined)).toBe('');
    expect(sentence('k8s:pay/x calls fraud')).toBe('k8s:pay/x calls fraud.');
    expect(sentence('records, verified')).toBe('Records, verified.');
  });

  it('says how a change ended once, with no code twice', () => {
    expect(verificationLabel('AcceptedUnknown')).toBe('A person accepted the unknown');
    expect(verificationLabel('Odd')).toBe('Odd');
    expect(verificationLabel(undefined)).toBe('');
    expect(outcomeTone('Succeeded')).toBe('badge-ok');
    expect(outcomeTone('Rejected')).toBe('badge-err');
    expect(outcomeTone(undefined)).toBe('badge-neutral');
    expect(reasonAfter('AcceptedUnknown: AcceptedUnknown: carol: low traffic', 'Succeeded', 'AcceptedUnknown')).toBe('carol: low traffic');
    expect(reasonAfter('Succeeded', 'Succeeded')).toBe('');
    expect(reasonAfter('VerifyFailed: health', 'Failed', undefined)).toBe('VerifyFailed: health');
    expect(reasonAfter(undefined)).toBe('');
  });

  it('splits digests out of a sentence, resolving short ones only when one known id starts them', () => {
    const E = 'sha256:' + 'ab'.repeat(6) + 'cd'.repeat(26);
    expect(digestParts(`from ${D} on`)).toEqual([{ text: 'from ' }, { text: 'abababababab', full: D }, { text: ' on' }]);
    expect(digestParts('seq 2 from sha256:abababababab', [D, undefined, 'x'])).toEqual([{ text: 'seq 2 from ' }, { text: 'abababababab', full: D }]);
    expect(digestParts('sha256:abababababab', [D, E])).toEqual([{ text: 'sha256:abababa' }]);
    expect(digestParts('sha256:abababababab', [D, D])).toEqual([{ text: 'abababababab', full: D }]);
    expect(digestParts('sha256:ababababababab is not one')).toEqual([{ text: 'sha256:abababa is not one' }]);
    expect(digestParts(undefined)).toEqual([]);
    // A fork: the record the history kept is known by its short id; a whole id in the text is cut short too.
    const F = 'sha256:' + 'ef'.repeat(32);
    expect(digestParts(`seq 2 has two records, sha256:abababababab and ${F}: the stream forked`, [D])).toEqual([
      { text: 'seq 2 has two records, ' }, { text: 'abababababab', full: D }, { text: ' and ' },
      { text: 'efefefefefef', full: F }, { text: ': the stream forked' }]);
  });

  it('shows times to the minute', () => {
    expect(timeLabel('2026-10-21T11:00:05Z')).toBe('2026-10-21 11:00 UTC');
    expect(timeLabel('2026-10-21T11:00:05.123Z')).toBe('2026-10-21 11:00 UTC');
    expect(timeLabel('2026-10-21T11:00Z')).toBe('2026-10-21 11:00 UTC');
    expect(timeLabel('2026-10-21T11:00:05+02:00')).toBe('2026-10-21T11:00:05+02:00');
    expect(timeLabel(undefined)).toBe('');
  });

});

describe('what a check concluded', () => {
  it('reads a passed evidence check as Checked, with a chip for what can break', () => {
    expect(verdictBadge({ gate: 'pacto.diff', result: 'Pass', citation: { classification: 'BREAKING' } })).toEqual({ label: 'Checked', tone: 'badge-neutral', chip: 'Breaking' });
    expect(verdictBadge({ gate: 'pacto.impact', result: 'Pass', citation: { classification: 'POTENTIAL_BREAKING' } })).toEqual({ label: 'Checked', tone: 'badge-neutral', chip: 'May break' });
    expect(verdictBadge({ gate: 'pacto.diff', result: 'Pass', citation: { classification: 'NON_BREAKING' } })).toEqual({ label: 'Checked', tone: 'badge-neutral', chip: '' });
    expect(verdictBadge({ gate: 'pacto.diff', result: 'Unknown' })).toEqual({ label: 'Unknown', tone: 'badge-neutral', chip: '' });
    expect(verdictBadge({ gate: 'pacto.published', result: 'Pass' })).toEqual({ label: 'Pass', tone: 'badge-ok', chip: '' });
    expect(verdictBadge({ gate: 'mira.health', result: 'Fail' })).toEqual({ label: 'Fail', tone: 'badge-err', chip: '' });
    expect(verdictBadge({ gate: 'pacto.environment', result: 'Pass', citation: { applicable: 'false' } })).toEqual({ label: 'N/A', tone: 'badge-neutral', chip: '' });
    expect(verdictBadge({ gate: 'pacto.environment', result: 'Pass' })).toEqual({ label: 'Checked', tone: 'badge-neutral', chip: '' });
    expect(verdictBadge({})).toEqual({ label: '', tone: 'badge-neutral', chip: '' });
  });

  it('labels the pacto.readiness gate', () => {
    expect(gateLabel('pacto.readiness')).toBe('Production readiness');
  });

  it('explains an Unknown pacto.readiness verdict', () => {
    const help = unknownHelp({ gate: 'pacto.readiness', citation: { code: 'READINESS_UNKNOWN', status: 'GATE_UNVERIFIED' } });
    expect(help).toContain('Declare readiness in the contract');
    expect(help).toContain('readiness.expires');
  });

  it('a passing pacto.readiness reads Pass', () => {
    expect(verdictBadge({ gate: 'pacto.readiness', result: 'Pass', citation: { score: '95', minScore: '90', provenance: 'declared' } })).toEqual({ label: 'Pass', tone: 'badge-ok', chip: '' });
    expect(verdictBadge({ gate: 'pacto.readiness', result: 'Fail', citation: { code: 'READINESS_BELOW_MINIMUM' } })).toEqual({ label: 'Fail', tone: 'badge-err', chip: '' });
  });

  it('says whether a plan is breaking and lists names with no serial comma', () => {
    expect(isBreaking([{}, { citation: { classification: 'BREAKING' } }])).toBe(true);
    expect(isBreaking([{ citation: { classification: 'POTENTIAL_BREAKING' } }])).toBe(false);
    expect(isBreaking(undefined)).toBe(false);
    expect(andList([])).toBe('');
    expect(andList(['a'])).toBe('a');
    expect(andList(['a', 'b'])).toBe('a and b');
    expect(andList(['a', 'b', 'c'])).toBe('a, b and c');
    // The folded station's filter survives any name, and a bad value is no filter.
    expect(exceptList(exceptParam(['prod,eu', '', 'test'])!)).toEqual(['prod,eu', '', 'test']);
    expect(exceptParam([])).toBeUndefined();
    expect(exceptList('nope')).toEqual([]);
    expect(exceptList('[1]')).toEqual([]);
    expect(exceptList('{}')).toEqual([]);
    expect(reasonWords('ApprovalRequired')).toBe('Waiting for a person to approve');
    expect(reasonWords('ExecutionDeadline')).toBe('Execution deadline');
    expect(reasonWords('the plan changed')).toBe('the plan changed');
    expect(andList(['a', 'b', 'c', 'd'], 3)).toBe('a, b, c and d');
    expect(andList(['a', 'b', 'c', 'd', 'e'], 3, 'or')).toBe('a, b, c or 2 others');
    expect(andList(Array.from({ length: 1003 }, (_, i) => `s${i}`), 3)).toBe('s0, s1, s2 and 1,000 others');
  });
});

describe('what a change says about itself', () => {
  const D1 = 'sha256:' + '1'.repeat(64);
  const D2 = 'sha256:' + '2'.repeat(64);
  const promote = (status: Record<string, string>) => ({ spec: { type: 'delivery.pacto.trianalab.io/promote', stage: 'payments', params: { from: D1, to: D2 } }, status });

  it('says what a change asked and where it stands, with no empty fields or raw words', () => {
    const versions = { [D1]: '2.3.0', [D2]: '2.4.0' };
    expect(changeSummary(promote({ phase: 'Concluded', outcome: 'Failed', verification: 'Unverified' }), 'prod', versions))
      .toBe('Promote payments in prod from 2.3.0 to 2.4.0 ended: it failed, not verified.');
    expect(changeSummary(promote({ phase: 'Concluded', outcome: 'Succeeded', verification: 'AcceptedUnknown' }), 'prod', versions))
      .toBe('Promote payments in prod from 2.3.0 to 2.4.0 ended: it succeeded, a person accepted the unknown.');
    expect(changeSummary(promote({ phase: 'Concluded', outcome: 'Rejected' }), 'prod', versions)).toBe('Promote payments in prod from 2.3.0 to 2.4.0 ended: it was rejected.');
    expect(changeSummary(promote({ phase: 'Concluded' }), 'prod', versions)).toBe('Promote payments in prod from 2.3.0 to 2.4.0 ended.');
    expect(changeSummary(promote({ phase: 'Held' }), 'prod')).toBe('Promote payments in prod from 111111111111 to 222222222222 waits for a person.');
    expect(changeSummary(promote({ phase: '' }), 'prod', versions)).toBe('Promote payments in prod from 2.3.0 to 2.4.0 is not admitted yet.');
    expect(changeSummary(promote({ phase: 'Odd' }), 'prod', versions)).toBe('Promote payments in prod from 2.3.0 to 2.4.0 is odd.');
    expect(changeSummary({ spec: { type: 'delivery.pacto.trianalab.io/rollback', stage: 'payments', params: { to: D1 } }, status: { phase: 'Running' } }, 'prod', versions))
      .toBe('Roll back payments in prod to 2.3.0 is running.');
    expect(changeSummary({ spec: { type: 'delivery.pacto.trianalab.io/unfreeze', stage: 'payments' } }, 'prod')).toBe('Unfreeze payments in prod is not admitted yet.');
    expect(changeSummary(null, 'prod')).toBe('');
    expect(changeSummary(promote({ phase: 'Concluded', outcome: 'Failed', verification: 'Unverified' }), 'prod')).not.toMatch(/: :|pacto\.trianalab\.io|->/);
  });

  it('says a trust change confirms a signer, with no version and no verification word', () => {
    const trust = (status: Record<string, string>) => ({ spec: { type: 'delivery.pacto.trianalab.io/trust', stage: 'audit-log', params: { from: 'sha256:a', to: 'sha256:b', publisher: { subject: 'https://github.com/acme/a/.github/workflows/hotfix.yml@refs/heads/main' } } }, status });
    expect(changeSummary(trust({ phase: 'Concluded', outcome: 'Succeeded', verification: 'Unverified' }), 'prod'))
      .toBe('Confirm https://github.com/acme/a/.github/workflows/hotfix.yml@refs/heads/main may publish what audit-log in prod delivers: ended, a person confirmed it.');
    expect(changeSummary(trust({ phase: 'Concluded', outcome: 'Rejected' }), 'prod')).toMatch(/: ended, a person refused it\.$/);
    expect(changeSummary(trust({ phase: 'Concluded', outcome: 'Expired' }), 'prod')).toMatch(/: ended, Expired\.$/);
    expect(changeSummary(trust({ phase: 'Concluded' }), 'prod')).toMatch(/: ended\.$/);
    expect(changeSummary(trust({ phase: 'Held' }), 'prod')).toMatch(/delivers: waits for a person\.$/);
    expect(changeSummary(trust({ phase: 'Odd' }), 'prod')).toMatch(/: is odd\.$/);
    expect(changeSummary({ spec: { type: 'delivery.pacto.trianalab.io/trust', stage: 's' } }, 'prod')).toBe('Confirm a signer may publish what s in prod delivers: is not admitted yet.');
  });

  it('names a person, an agent or the controller with a chip', () => {
    expect(actorBadge('human')?.label).toBe('Person');
    expect(actorBadge('agent')?.label).toBe('Agent');
    expect(actorBadge('controller')?.label).toBe('Controller');
    expect(actorBadge('')).toBeNull();
    expect(actorBadge(undefined)).toBeNull();
  });

  it('says how to resolve each kind of Unknown', () => {
    expect(unknownHelp({ gate: 'health', citation: { provider: 'mira' } })).toContain('Mira');
    expect(unknownHelp({ gate: 'pacto.runtime' })).toContain('contract status');
    expect(unknownHelp({ gate: 'pacto.contract' })).toContain('contract status');
    expect(unknownHelp({ gate: 'pacto.impact' })).toContain('Publish a contract');
    expect(unknownHelp({ gate: 'custom' })).toContain('configured and reachable');
    expect(UNKNOWN_DOCS).toMatch(/^https:\/\/pacto\.run\/latest\/.*#what-unknown-means$/);
  });

  it('says what a person decides for each provision gate, and the provision impact text', () => {
    expect(unknownHelp({ gate: 'pacto.destructive' })).toBe('Deleting or shrinking a stateful resource waits for a person.');
    expect(unknownHelp({ gate: 'pacto.offering' })).toBe('Accept the offering or pin it with pacto lock.');
    expect(unknownHelp({ gate: 'pacto.parameters' })).toBe('The offering schema could not be read.');
    expect(unknownHelp({ gate: 'pacto.impact' }, true)).toBe('Pacto could not see every report about this resource; a person decides.');
    expect(unknownHelp({ gate: 'pacto.impact' }, false)).toContain('Publish a contract');
    expect(gateLabel('pacto.provisionTarget')).toBe('Provisions the running revision');
    expect(gateLabel('pacto.offering')).toBe('Offering accepted and pinned');
    expect(gateLabel('pacto.parameters')).toBe('Values inside the offering parameters');
    expect(gateLabel('pacto.destructive')).toBe('Destructive changes need a person');
  });

  it('says a succeeded provision was handed off, not yet reported', () => {
    const prov = (status: Record<string, string>) => ({ spec: { type: 'delivery.pacto.trianalab.io/provision', stage: 'invoices' }, status });
    expect(changeSummary(prov({ phase: 'Concluded', outcome: 'Succeeded', verification: 'Unknown' }), 'pay')).toBe('Provision invoices in pay ended: it was handed off, not yet reported.');
    expect(changeSummary(prov({ phase: 'Concluded', outcome: 'Rejected' }), 'pay')).toBe('Provision invoices in pay ended: it was rejected.');
  });

  it('counts how far delivery ran with no person, and what only Unknown held', () => {
    const p = (over: Record<string, unknown>) => ({ type: 'delivery.pacto.trianalab.io/promote', phase: 'Concluded', actorClass: 'agent', approvals: null, ...over });
    expect(autonomyOf([
      p({}), p({ actorClass: 'controller' }),
      p({ approvals: [{ decision: 'approve' }] }),
      p({ verification: 'AcceptedUnknown', approvals: [{ decision: 'accept-unknown' }] }),
      p({ approvals: [{ decision: 'approve' }, { decision: 'accept-unknown' }] }),
      p({ actorClass: 'human' }),
      p({ phase: 'Held' }), p({ type: 'delivery.pacto.trianalab.io/rollback' }), p({ kind: 'gap' }), p({ kind: 'unrecordable' }),
    ])).toEqual({ total: 6, noPerson: 2, onlyUnknown: 1 });
    expect(autonomyOf([])).toEqual({ total: 0, noPerson: 0, onlyUnknown: 0 });
    // A promotion whose line does not say who approved it cannot be counted:
    // a person may have approved it.
    expect(autonomyOf([p({ approvals: null }), { type: 'delivery.pacto.trianalab.io/promote', phase: 'Concluded', actorClass: 'agent' }])).toBeNull();
  });

  it('reads why the controller undid a change from its reason', () => {
    expect(undoCause('RejectedByHuman', 'carol: risky')).toEqual({ by: 'carol' });
    expect(undoCause('RejectedByHuman: carol: risky')).toEqual({ by: 'carol' });
    expect(undoCause('RejectedByHuman')).toEqual({ text: 'a person rejected the unknown' });
    expect(undoCause('VerifyFailed', 'health: x')).toEqual({ text: 'a check failed after release' });
    expect(undoCause('ApplyFailed', 'boom')).toEqual({ text: 'the release did not apply' });
    expect(undoCause()).toEqual({});
  });
});

import { blockerReason, isProvision, PROVISION_TYPE, refusalRows } from './delivery.ts';
describe('blockerReason', () => {
  it('drops the subject the row already prints', () => {
    expect(blockerReason('orders calls cart at runtime but has no contract', 'orders')).toBe('It calls cart at runtime but has no contract');
    expect(blockerReason('simulated: incident for aml-media.', 'aml-media')).toBe('simulated: incident.');
    expect(blockerReason('a release failed here', 'orders')).toBe('a release failed here');
    expect(blockerReason('incident for orders-api', 'orders')).toBe('incident for orders-api');
  });
});

describe('miraServiceLink', () => {
  it("opens a service's spans in Mira's trace view", () => {
    expect(miraServiceLink('payments', 'https://mira.example/')).toBe('https://mira.example/#/traces?q=service.name%3D%22payments%22&range=-1h');
    expect(miraServiceLink('payments', 'https://m', '-6h')).toBe('https://m/#/traces?q=service.name%3D%22payments%22&range=-6h');
    expect(miraServiceLink('a"b', 'https://m')).toBe('https://m/#/traces?q=service.name%3D%22a%22b%22&range=-1h');
  });
  it('is null without a web address', () => {
    expect(miraServiceLink('payments', 'javascript:alert(1)')).toBeNull();
    expect(miraServiceLink('payments', '')).toBeNull();
    expect(miraServiceLink('payments', undefined)).toBeNull();
  });
});

describe('entityMiraURL', () => {
  it('gives the Mira address only to a caller with nothing hidden', () => {
    expect(entityMiraURL({ miraURL: 'https://m', auth: { hidden: false } })).toBe('https://m');
    expect(entityMiraURL({ miraURL: 'https://m', auth: { hidden: true } })).toBe('');
    expect(entityMiraURL(undefined)).toBe('');
    expect(entityMiraURL(null)).toBe('');
  });
});

describe('what a Stage row says', () => {
  it('names each offer', () => {
    expect(offerLabel('promote')).toBe('Promote');
    expect(offerLabel('unfreeze')).toBe('Unfreeze');
    expect(offerLabel('freeze')).toBe('Freeze');
    expect(offerLabel('undo')).toBe('Undo');
    expect(offerLabel('other')).toBe('other');
  });
  it('turns an offer into the request it plans, naming the version only for the candidate', () => {
    const r = { namespace: 'prod', stage: 'pay', pointer: 'sha256:a', candidate: 'sha256:b', candidateVersion: '2.0.0' };
    expect(offerRequest(r, { action: 'promote', available: true, reason: '', to: 'sha256:b' })).toEqual({
      request: { namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:b', from: 'sha256:a' }, version: '2.0.0' });
    expect(offerRequest({ ...r, pointer: '' }, { action: 'promote', available: true, reason: '', to: 'sha256:c' })).toEqual({
      request: { namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:c', from: undefined }, version: '' });
    expect(offerRequest(r, { action: 'freeze', available: true, reason: '' })).toEqual({ request: { namespace: 'prod', stage: 'pay', type: 'delivery.pacto.trianalab.io/freeze' }, version: '' });
  });
  it('words a lifecycle answer: unknown never reads as yes or no', () => {
    expect(lifecycleWords.signature.signed).toBe('Signature checked');
    expect(lifecycleWords.signature.unsigned).toBe('Not signed');
    expect(lifecycleWords.signature.unknown).toBe('Signature not known here');
    expect(lifecycleWords.verified.unknown).toBe('verified: not known');
    expect(lifecycleWords.failed.unknown).toBe('failed: not known');
    expect(lifecycleWords.role.left).toBe('moved off it');
  });
  it('says when the newest re-check ran and what it found, and when it is stale', () => {
    expect(checkText({ at: '2026-11-04T09:58:00Z', result: 'Unknown', current: true })).toBe('Re-checked 2026-11-04 09:58 UTC, Unknown');
    expect(checkText({ at: '2026-11-04T09:58:00Z', result: 'Pass', current: false })).toBe('Re-checked 2026-11-04 09:58 UTC, Pass, stale: about an earlier version');
    expect(checkText(undefined)).toBe('');
  });
  it('never reads an old re-check as a pass about the running version', () => {
    expect(watchText({ status: 'Unknown', reason: 'NotRechecked' })).toBe('Not re-checked since it shipped');
    expect(watchText({ status: 'True', reason: 'Rechecked' })).toBe('Watched: the newest re-check passed');
    expect(watchText({ status: 'False', reason: 'RecheckFailed' })).toBe('The newest re-check failed');
    expect(watchText({ status: 'Unknown', reason: 'RecheckUnknown' })).toBe('The newest re-check could not decide');
    expect(watchText(undefined)).toBe('');
  });
  it('stamps where a Stage stands against its candidate, unknown never positive', () => {
    expect(progressStamp('up-to-date')).toEqual({ label: 'Up to date', tone: 'ok' });
    expect(progressStamp('can-promote')).toEqual({ label: 'Can promote', tone: 'accent' });
    expect(progressStamp('needs-person')).toEqual({ label: 'Needs a person', tone: 'warn' });
    expect(progressStamp('blocked')).toEqual({ label: 'Blocked', tone: 'err' });
    expect(progressStamp('unknown')).toEqual({ label: 'Not known', tone: 'neutral' });
    expect(progressStamp('other')).toEqual({ label: 'Not known', tone: 'neutral' });
  });
  it('tells a command to copy from a fix in words', () => {
    expect(isCommand('pacto delivery approve -n prod op-1')).toBe(true);
    expect(isCommand('a person of team-a approves it themselves; you cannot answer it')).toBe(false);
    expect(isCommand('pacto delivery plan --service <service> --environment <environment> --to <digest>')).toBe(false);
    expect(isCommand(undefined)).toBe(false);
  });
});

describe('history filters (B3)', () => {
  it('says why a change was raised: its reason, else the check, else the change that caused it', () => {
    expect(causeText({ reason: 'incident 42', operation: 'u1' })).toBe('incident 42');
    expect(causeText({ operation: 'u1', verdict: { gate: 'pacto.health', message: 'error rate 9%' } })).toBe('pacto.health: error rate 9%');
    expect(causeText({ verdict: { gate: 'pacto.health' } })).toBe('pacto.health');
    expect(causeText({ operation: 'u1' })).toBe('operation u1');
    expect(causeText(undefined)).toBe('');
  });
  it('reads the window a URL holds as the shared time range, custom for a timeline slice', () => {
    const now = Date.parse('2026-11-11T12:00:00Z');
    expect(historyRange('', '', '', now)).toBe('all');
    expect(historyRange('2026-11-04T12:00:00Z', '', '', now)).toBe('7d');
    expect(historyRange('2026-11-10T12:00:00Z', '', '', now)).toBe('24h');
    expect(historyRange('2026-10-12T12:00:00Z', '', '', now)).toBe('30d');
    expect(historyRange('2026-11-11T08:00:00Z', '', '', now)).toBe('2026-11-11T08:00Z..');
    expect(historyRange('2026-11-10T12:00:00Z', '2026-11-11T00:00:00Z', '', now)).toBe('2026-11-10T12:00Z..2026-11-11T00:00Z');
    expect(historyRange('2026-11-10T12:00:00Z', '', '1', now)).toBe('2026-11-10T12:00Z..');
    expect(historyRange('', '2026-11-11T00:00:00Z', '', now)).toBe('..2026-11-11T00:00Z');
    expect(rangeBounds('7d', now)).toEqual({ since: '2026-11-04T12:00:00Z', until: undefined });
    expect(rangeBounds('2026-11-10T12:00Z..2026-11-11T00:00Z', now)).toEqual({ since: '2026-11-10T12:00:00Z', until: '2026-11-11T00:00:00Z' });
    expect(rangeBounds('all', now)).toEqual({ since: undefined, until: undefined });
  });
});

describe('classSourceLabel and accessSourceLabel', () => {
  it('names how an actor was classified, and says when a record does not', () => {
    expect(classSourceLabel('service-account')).toBe('service account');
    expect(classSourceLabel('agent-group')).toBe('agent group');
    expect(classSourceLabel('outside-human-groups')).toBe('outside humanGroups');
    expect(classSourceLabel('break-glass-group')).toBe('break-glass group');
    expect(classSourceLabel('controller')).toBe('the promoter');
    expect(classSourceLabel('system-user')).toBe('system user');
    expect(classSourceLabel('user')).toBe('signed-in user');
    expect(classSourceLabel('')).toBe('classification not recorded');
    expect(classSourceLabel(undefined)).toBe('classification not recorded');
    expect(classSourceLabel('later')).toBe('later');
  });
  it('names who checked the access, and says when a record does not', () => {
    expect(accessSourceLabel('subject-access-review')).toBe('checked by the promoter');
    expect(accessSourceLabel('self-subject-access-review')).toBe("checked with the caller's own credentials");
    expect(accessSourceLabel('')).toBe('not recorded');
    expect(accessSourceLabel(undefined)).toBe('not recorded');
    expect(accessSourceLabel('registry-policy')).toBe('registry-policy');
  });
});

describe('applier', () => {
  it('labels the pacto.manifests gate', () => {
    expect(gateLabel('pacto.manifests')).toBe('Objects stay in the Stage namespace');
  });

  it('explains an Unknown pacto.manifests verdict', () => {
    const h = unknownHelp({ gate: 'pacto.manifests' });
    expect(h).toContain('could not tell what this version applies');
    expect(h).not.toContain('configured and reachable');
  });

  it('labels the pacto.applier gate', () => {
    expect(gateLabel('pacto.applier')).toBe('Applier owns the workloads');
  });

  it('says the applier in one line: the manager, what is wrong in words, and when the promoter last looked', () => {
    const now = Date.parse('2026-11-15T10:00:00Z');
    expect(applierLine(undefined, now)).toBeNull();
    const ok = applierLine({ state: 'Adopted', display: 'Argo CD (Application payments, tracking annotation)', asOf: '2026-11-15T09:59:30Z' }, now);
    expect(ok).toEqual({ display: 'Argo CD (Application payments, tracking annotation)', problem: '', asOf: 'as of 2026-11-15 09:59 UTC', values: '', valuesTitle: '', warn: false,
      text: 'Applier: Argo CD (Application payments, tracking annotation) (as of 2026-11-15 09:59 UTC)' });
    const bad = applierLine({ state: 'Conflict', display: 'Helm (release payments, release annotations)', message: 'Helm release payments owns Deployment payments',
      asOf: '2026-11-15T09:50:00Z' }, now);
    expect(bad?.warn).toBe(true);
    expect(bad?.text).toBe('Applier: Helm (release payments, release annotations), conflict: Helm release payments owns Deployment payments ' +
      '(as of 2026-11-15 09:50 UTC, stale: the promoter has not checked since)');
    const stale = applierLine({ state: 'Unmanaged', display: 'unmanaged', asOf: '2026-11-15T09:50:00Z' }, now);
    expect(stale?.warn).toBe(true);
    expect(applierLine({ state: 'Unknown', manager: 'none', message: 'cannot tell' }, now)?.text).toBe('Applier: none, unknown: cannot tell');
  });

  it('TestApplierLineCarriesValues: the values file the applier selects, observed on it', () => {
    const now = Date.parse('2026-11-15T10:00:00Z');
    const line = applierLine({ state: 'Adopted', display: 'Argo CD (Application payments)', values: 'values-production.yaml', asOf: '2026-11-15T09:59:30Z' }, now);
    expect(line?.values).toBe('values-production.yaml');
    expect(line?.valuesTitle).toBe('observed on Argo CD (Application payments) as of 2026-11-15 09:59 UTC');
    expect(line?.text).toBe('Applier: Argo CD (Application payments), values values-production.yaml (as of 2026-11-15 09:59 UTC)');
    expect(applierLine({ state: 'Adopted', display: 'Flux', values: 'overlays/production' }, now)?.valuesTitle).toBe('observed on Flux');
  });

  it('judges staleness by the promoter\'s staleAt and the server clock', () => {
    const now = serverNow('2026-11-15T10:00:00Z');
    expect(now).toBe(Date.parse('2026-11-15T10:00:00Z'));
    // --resync=5m: an asOf four minutes old is fresh until its staleAt.
    expect(applierLine({ state: 'Adopted', display: 'd', asOf: '2026-11-15T09:56:00Z', staleAt: '2026-11-15T10:06:00Z' }, now)?.warn).toBe(false);
    expect(applierLine({ state: 'Adopted', display: 'd', asOf: '2026-11-15T09:56:00Z', staleAt: '2026-11-15T09:58:00Z' }, now)?.warn).toBe(true);
    expect(serverNow(undefined)).toBeGreaterThan(0);
  });

  it('does not repeat the problem when the applier is the Ready reason', () => {
    const now = Date.parse('2026-11-15T10:00:00Z');
    const a = { state: 'Conflict', display: 'Helm (release payments)', message: 'Helm release payments owns Deployment payments', asOf: '2026-11-15T09:59:30Z' };
    for (const ready of ['False: ApplierConflict', 'False: ApplierUnknown']) {
      const line = applierLine(a, now, ready);
      expect(line?.problem).toBe('');
      expect(line?.text).not.toContain('owns Deployment payments');
      expect(line?.warn).toBe(true);
    }
    expect(applierLine(a, now, 'False: CandidateUnverified')?.problem).toBe('conflict: Helm release payments owns Deployment payments');
  });
});


describe('publisherSourceLabel', () => {
  it('names what accepted a version in one word, and nothing as no publisher check', () => {
    expect(['rule', 'pin', 'policy', 'inferred', 'release'].map(publisherSourceLabel)).toEqual(['rule', 'pin', 'policy', 'inferred', 'release']);
    expect(publisherSourceLabel('none')).toBe('no publisher check');
    expect(publisherSourceLabel(undefined)).toBe('no publisher check');
  });
});

describe('placementTip', () => {
  it('says where the environment comes from and where the service runs and why', () => {
    expect(placementTip({ source: 'inferred-confirmed', placement: { namespace: 'payments-staging', provenance: 'inferred', evidence: 'Argo CD source github.com/acme/payments', confirmedBy: 'bob' } }))
      .toBe('From an inferred rung of the installation ladder a person confirmed. In namespace payments-staging, placement inferred (Argo CD source github.com/acme/payments), confirmed by bob.');
  });
  it('drops what the promoter did not write and is empty with no installation ladder', () => {
    expect(placementTip({ source: 'ladder', placement: { provenance: 'default' } })).toBe('From the installation ladder the chart declares. Placement default.');
    expect(placementTip({ source: 'hand-written' })).toBe('From a Stage a person wrote.');
    expect(placementTip({ source: 'declared', placement: { provenance: '' as never } })).toBe("From the contract's environments[].");
    expect(placementTip({})).toBe('');
  });
});

describe('ladderCommand', () => {
  it('is the command the server names, else the one for the proposal digest', () => {
    const d = `sha256:${'5be1'.repeat(16)}`;
    expect(ladderCommand({ command: `pacto delivery ladder confirm --proposal ${d}`, proposalDigest: d })).toBe(`pacto delivery ladder confirm --proposal ${d}`);
    expect(ladderCommand({ command: '', proposalDigest: d })).toBe(`pacto delivery ladder confirm --proposal ${d}`);
  });
});

describe('memberStateLabel', () => {
  it('names every state a member answers in plain words, and keeps one it does not know', () => {
    expect(memberStateLabel('applied')).toBe('Applied');
    expect(memberStateLabel('held')).toBe('Held for a person');
    expect(memberStateLabel('no request')).toBe('No request yet');
    expect(memberStateLabel('unknown')).toBe('Unknown: no answer in time');
    expect(memberStateLabel('concluded')).toBe('Ended without applying');
    expect(memberStateLabel('later')).toBe('later');
  });
});

describe('placementSourceLabel', () => {
  it('says whether a rule, the advertised environments or a person placed it', () => {
    expect(placementSourceLabel({ source: 'policy' })).toBe('From a signed placement rule');
    expect(placementSourceLabel({ source: 'unconfirmed' })).toBe('Proposed from advertised environments');
    expect(placementSourceLabel({ source: 'advertised', confirmedBy: 'oidc:bob@acme.com' })).toBe('Confirmed by oidc:bob@acme.com');
    expect(placementSourceLabel({ source: 'provisioned', confirmedBy: 'provision:pacto-delivery/pr-482-provision-x' }))
      .toBe('Produced for this environment, joined by provision:pacto-delivery/pr-482-provision-x');
  });
});

describe('memberRefusalLine', () => {
  it('says whether the member refused the request or its gates rejected the promote', () => {
    expect(memberRefusalLine({ code: 'NotAllowedHere', reason: 'alice may not create operations in billing' })).toBe('The member refused the request (NotAllowedHere): alice may not create operations in billing.');
    expect(memberRefusalLine({ code: 'Rejected', reason: 'pacto.published: no publisher signature' })).toBe("The member's gates rejected the promote: pacto.published: no publisher signature.");
    expect(memberRefusalLine({ code: 'Refused', reason: 'pacto.published: no publisher signature' })).toBe("The member's gates rejected the promote: pacto.published: no publisher signature.");
    expect(memberRefusalLine({ reason: 'x' })).toBe('The member refused the request: x.');
  });
});

describe('paused', () => {
  it('words the paused state', () => {
    expect(envStateWord('paused')).toBe('paused: the promoter is down or degraded, so this may be stale');
    expect(pausedTip({ message: 'promoter not seen for 6m0s', asOf: '2026-11-25T12:04:00Z' })).toBe('Promoter not seen for 6m0s. (asOf 2026-11-25 12:04 UTC)');
    // An unread heartbeat claims no time.
    expect(pausedTip({ message: 'Pacto cannot read the promoter heartbeat', asOf: '' })).toBe('Pacto cannot read the promoter heartbeat.');
    expect(typeLabel(RAMP_TYPE)).toBe('Service-wide raise');
  });
});

describe('unknownHelp on a promote that previews provisioning', () => {
  it('keeps the consumer advice: the wording follows the operation type, not the preview', () => {
    expect(unknownHelp({ gate: 'pacto.impact' }, isProvision('delivery.pacto.trianalab.io/promote'))).toContain('Publish a contract for each service that calls this one');
    expect(unknownHelp({ gate: 'pacto.impact' }, isProvision(PROVISION_TYPE))).toContain('every report about this resource');
  });
});

describe('refusalRows', () => {
  it('merges refused provisions with publishes newest first', () => {
    const rows = refusalRows([{ at: '2026-10-01T00:00:00Z', id: 'old-publish' }, { at: 'garbage', id: 'unreadable' }],
      [{ at: '2026-11-26T10:00:00Z', id: 'new-provision' }]);
    expect(rows.map((x) => `${x.kind}:${x.r.id}`)).toEqual(['provision:new-provision', 'publish:old-publish', 'publish:unreadable']);
  });
});
