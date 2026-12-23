import { describe, it, expect } from 'vitest';
import { paletteGroups, marks, PAL_ACTIONS, PAL_SETTINGS, PAL_TERMS, auditAnswer, TOP, svcCommands, offCommands, asksRestore, restoreTarget, kindLabel, opsApply, commandTarget } from './palette.ts';
import { boxCommands } from './data/api/databox.ts';
import { paletteItem } from './data/api/home.ts';

const items = [
  { k: 'Service', t: 'payments-service', h: '#/services/payments-service', mine: true },
  { k: 'Service', t: 'billing', h: '#/services/billing' },
  { k: 'Team', t: 'payments-team', h: '#/teams/payments-team' },
  { k: 'Action', t: 'Check impact', s: 'impact', h: '#/changes' },
];

describe('paletteGroups', () => {
  it('opens on recent, actions and my services', () => {
    const { groups } = paletteGroups('', items, ['#/services/billing'], () => []);
    expect(groups.map((g) => [g.g, g.list.map((r) => r.t)])).toEqual([['Recent', ['billing']], ['Actions', ['Check impact']], ['Services', ['payments-service']]]);
  });
  it('shows one result per concept and folds the rest, matching action keywords', () => {
    const v = paletteGroups('pay', items, [], () => []);
    expect(v.groups.map((g) => [g.g, g.list.map((r) => r.t)])).toEqual([['Results', ['payments-service', 'payments-team']]]);
    expect(paletteGroups('impact', items, [], () => []).groups[0].list[0].s).toBe('');
    // one name several kinds share is one result, its main page first; the others are folded
    const pg = [{ k: 'Adapter', t: 'postgresql', h: '#/adapters/pg' }, { k: 'Offering', t: 'postgresql', s: 'a database you can request', h: '#/offerings/postgresql' }, { k: 'Interface', t: 'postgresql', h: '#/interfaces/postgresql' }];
    const p = paletteGroups('postgres', pg, [], () => []);
    expect(p.groups[0].list.map((r) => r.h)).toEqual(['#/offerings/postgresql']);
    expect(p.more.map((r) => r.k)).toEqual(['Interface', 'Adapter']);
    const many = Array.from({ length: 20 }, (_, i) => ({ k: 'Service', t: 'svc-' + i, h: '#/services/svc-' + i }));
    const m = paletteGroups('svc', many, [], () => []);
    expect([m.groups[0].list.length, m.more.length]).toEqual([TOP, 20 - TOP]);
  });
  it('ranks names and commands above words found inside a name, and never matches inside an address (cold test minor 7)', () => {
    const its = [
      { k: 'Service', t: 'payments-webhooks', s: 'oci://registry.example.com/payments', h: '#/services/payments-webhooks' },
      { k: 'Offering', t: 'environment-vcluster', s: 'a temporary environment for a change', h: '#/offerings/environment-vcluster' },
      { k: 'Action', t: 'Try a change in a temporary environment', s: 'preview temporary', h: '#/try' },
      { k: 'Service', t: 'entry-gate', h: '#/services/entry-gate' },
      { k: 'Service', t: 'country', h: '#/services/country' },
    ];
    const try_ = paletteGroups('try', its, [], () => []);
    // a name or command that starts with the word leads; a word inside a name comes after; an address never matches
    expect(try_.groups[0].list.map((r) => r.h)).toEqual(['#/try', '#/services/country', '#/services/entry-gate']);
    expect(paletteGroups('regis', its, [], () => []).groups).toEqual([]);
    expect(paletteGroups('temporary', its, [], () => []).groups[0].list[0].h).toBe('#/try');
  });
  it('puts an exact name first, above a pinned command, and every result that signs or approves after the rest (cold test 11 B1)', () => {
    const its = [
      { k: 'Action', t: 'Promote: payments-webhooks 1.8.0 to prod', h: 'act:approve:x', signs: true },
      { k: 'Action', t: 'Go to payments-webhooks', h: '#/pinned', pin: 1 },
      { k: 'Service', t: 'payments-webhooks', h: '#/services/payments-webhooks' },
    ];
    expect(paletteGroups('payments-webhooks', its, [], () => []).groups[0].list.map((r) => r.h)).toEqual(['#/services/payments-webhooks', '#/pinned', 'act:approve:x']);
  });
  it('finds a command to change an offering\'s adapter (cold test 11 m10)', () => {
    expect(paletteGroups('change adapter', PAL_ACTIONS, [], () => []).groups[0].list[0]).toMatchObject({ t: 'Change the adapter of an offering', h: '#/build/catalog' });
    expect(offCommands('postgresql')).toEqual([{ k: 'Action', t: 'Change the adapter of postgresql', h: '#/build/offer/postgresql?tab=built', s: expect.any(String) }]);
  });
  it('answers name@major from the versions callback', () => {
    const v = paletteGroups('billing@1', items, [], (n, m) => [{ k: 'Contract', t: `${n}@${m}.2.0`, h: 'x' }]);
    expect(v.groups[0].list.map((r) => r.t)).toEqual(['billing@1.2.0']);
  });
});

describe('catalog kinds (#600 M15l D15)', () => {
  it('finds golden paths, interfaces and adapters as themselves, each opening its page, and offers an import per kind', () => {
    const gp = paletteItem({ kind: 'service', key: 'service:http-service', label: 'http-service', template: true, href: '/fleet/services/http-service' } as never);
    const ifc = paletteItem({ kind: 'interface', key: 'postgresql', label: 'postgresql', href: '/fleet/interfaces/postgresql' } as never);
    const adp = paletteItem({ kind: 'adapter', key: 'acme/aws-rds', label: 'aws-rds', href: '/fleet/adapters/aws-rds' } as never);
    expect([gp, ifc, adp].map((x) => [x.k, x.h])).toEqual([['Golden path', '#/golden-paths/http-service'], ['Interface', '#/interfaces/postgresql'], ['Adapter', '#/adapters/aws-rds']]);
    expect(paletteGroups('p', [gp, ifc, adp], [], () => []).groups[0].list.map((r) => r.k)).toEqual(['Interface', 'Golden path']);
    expect(PAL_ACTIONS.filter((a) => /^(Import|Install) /.test(a.t)).map((a) => a.h)).toEqual(['#/build/catalog?import=interface', '#/build/catalog?import=adapter', '#/build/catalog?import=producer', '#/build/catalog?import=catalog']);
    expect(PAL_ACTIONS.find((a) => a.t === 'Request an offering for a service')?.h).toBe('#/offerings?tab=add');
  });
});

describe('marks', () => {
  it('marks the first occurrence of each word', () =>
    expect(marks('payments-service', ['pay', 'serv'])).toEqual([{ t: 'pay', mark: true }, { t: 'ments-' }, { t: 'serv', mark: true }, { t: 'ice' }]));
});

// metrics-01: the palette runs commands, not only searches: an empty query lists actions and the command words answer
describe('palette commands', async () => {
  const { paletteGroups: pg, PAL_ACTIONS } = await import('./palette.ts');
  const first = (q: string) => { const v = pg(q, PAL_ACTIONS, [], () => []); return [...(q ? v.groups[0]?.list ?? [] : v.groups.find((g) => g.g === 'Actions')?.list ?? []), ...v.more].map((r) => r.h); };
  it('lists actions on an empty query', () => expect(first('').length).toBe(6));
  it.each([['settings', '#/settings'], ['approve', '#/delivery'], ['theme', 'theme'], ['create', '#/build/new?goal=offer&step=1'], ['agents', 'ap:agents'], ['metrics', '#/metrics'], ['connect', '#/sources/connect?step=1'], ['add a cluster', '#/sources/add-cluster'], ['agent access', '#/build/new?goal=agent&step=1']])('answers %s', (q, h) => expect(first(q)).toContain(h));
});

// #600 M16 phase 3: search answers glossary words, audit questions and people by email or handle
describe('palette answers (#600 M16 phase 3)', () => {
  it('finds a glossary word by its old name: rung is Step', () => {
    const v = paletteGroups('rung', PAL_TERMS, [], () => []);
    expect(v.groups[0].list[0]).toMatchObject({ k: 'Term', t: 'Step', h: 'gloss:step' });
  });
  it('answers who changed prod with the Audit log filtered to prod', () => {
    expect(auditAnswer('who changed prod')).toMatchObject({ t: 'Audit log: who changed, in prod', h: '#/audit?env=prod' });
    expect(auditAnswer('Who approved payments-service yesterday?')?.h).toBe('#/audit?range=yesterday&q=payments-service');
    expect(auditAnswer('who changed prod yesterday')).toMatchObject({ t: 'Audit log: who changed, in prod, yesterday', h: '#/audit?env=prod&range=yesterday' });
    expect(auditAnswer('payments')).toBeNull();
    expect(paletteGroups('who changed prod', PAL_ACTIONS, [], () => []).groups[0].list[0].h).toBe('#/audit?env=prod');
  });
  it('keeps a team and a domain that share a name as two results, and never pulls a word in by its sentence', () => {
    const v = paletteGroups('payments', [{ k: 'Team', t: 'payments', h: '#/teams/payments' }, { k: 'Domain', t: 'payments', h: '#/domains/payments' }, ...PAL_TERMS], [], () => []);
    expect(v.groups[0].list.map((r) => r.k)).toEqual(['Team', 'Domain']);
    // an exact name comes before your own services that only start with it
    const ex = paletteGroups('payments', [{ k: 'Service', t: 'payments-batch', h: '#/services/payments-batch', mine: true }, { k: 'Domain', t: 'payments', h: '#/domains/payments' }], [], () => []);
    expect(ex.groups[0].list[0].h).toBe('#/domains/payments');
    expect(paletteGroups('settings', [...PAL_ACTIONS, ...PAL_TERMS], [], () => []).groups[0].list[0].h).toBe('#/settings');
  });
  it('opens a person by email address or @handle', () => {
    expect(paletteGroups('alice@example.com', [], [], () => []).groups[0].list[0]).toMatchObject({ k: 'Person', h: '#/people/alice%40example.com' });
    expect(paletteGroups('@alice', [], [], () => []).groups[0].list[0]).toMatchObject({ k: 'Person', t: 'alice', h: '#/people/alice' });
  });
});

describe('cold test 1: a service\'s commands (B4, B5)', () => {
  const items = [...PAL_ACTIONS, ...svcCommands('payments-webhooks')];
  const titles = (q: string) => paletteGroups(q, items, [], () => []).groups.flatMap((g) => g.list.map((r) => r.t));
  it('finds Change, Add a database and Preview a change for the service, each opening its builder', () => {
    expect(titles('change payments')).toContain('Change payments-webhooks');
    expect(titles('database')).toContain('Add a database to payments-webhooks');
    // unified audit U19: the palette names the action as the builder's button does
    expect(titles('preview')).toEqual(expect.arrayContaining(['Try in a temporary environment', 'Try in a temporary environment: payments-webhooks']));
    expect(titles('temporary')).toContain('Try in a temporary environment: payments-webhooks');
    expect(svcCommands('payments-webhooks')[1].h).toBe('#/services/payments-webhooks?edit=1&find=database');
  });
  it('M22 (cold test 3): deliver and promote find the service\'s delivery under the product\'s own verbs', () => {
    for (const q of ['deliver payments-webhooks', 'promote payments-webhooks']) expect(titles(q)[0], q).toBe('Deliver payments-webhooks');
    expect(svcCommands('payments-webhooks').find((x) => x.t === 'Deliver payments-webhooks')!.h, 'its page, where the decision and what runs where are').toBe('#/services/payments-webhooks');
  });
  it('offers Restore only on a data box with a backup, opening the restore on that box\'s page (cold test 2, B4)', () => {
    expect(PAL_ACTIONS.map((x) => x.t).filter((t) => /restore/i.test(t)), 'no restore that names no backed-up box').toEqual([]);
    expect(svcCommands('edge-gateway').map((x) => x.t).filter((t) => /restore|backup/i.test(t)), 'a service names no restore by itself').toEqual([]);
    expect(boxCommands('edge-gateway', []), 'a service with no data store offers no backup command').toEqual([]);
    const stores = [{ name: 'database', offering: 'postgresql', status: 'backed up', tone: 'ok' as const, backed: true }, { name: 'reports', offering: 'postgresql', status: 'no backup', tone: 'wait' as const, backed: false }];
    const cmds = boxCommands('subscriptions', stores);
    expect(cmds.map((x) => [x.t, x.h])).toEqual([
      ['Restore the postgresql database of subscriptions', '#/services/subscriptions/data/database?op=restore'],
      ['Backups of the postgresql database of subscriptions', '#/services/subscriptions/data/database'],
      ['Add a backup to the postgresql reports of subscriptions', '#/services/subscriptions?edit=1&focus=reports']]);
    expect(boxCommands('subscriptions', stores, true).map((x) => x.t), 'with no service named, only the backed-up boxes').toEqual(['Restore the postgresql database of subscriptions', 'Backups of the postgresql database of subscriptions']);
    const titles = (q: string) => paletteGroups(q, [...PAL_ACTIONS, ...cmds], [], () => []).groups.flatMap((g) => g.list.map((r) => r.t));
    for (const q of ['restore', 'recover', 'point in time', 'snapshot', 'restore database', 'last backup']) expect(titles(q).some((t) => t.includes('of subscriptions')), q).toBe(true);
    for (const q of ['restore', 'recover', 'Back up', 'backup', 'snapshot', 'point in time']) expect(asksRestore(q), q).toBe(true);
    expect(asksRestore('payments')).toBe(false);
  });
});

// cold test 4 M11: another team's service brings only its delivery, never Change or Add; cold test 5 C1: a restore search
// names its service besides the verb
describe('svcCommands and restoreTarget', () => {
  it('offers Change, Add and Preview only on a service the person may change', () => {
    expect(svcCommands('gw', false).map((x) => x.t)).toEqual(['Runtime of gw', 'Deliver gw']);
    expect(svcCommands('mine', true, { frozen: false }).map((x) => x.t)).toEqual(['Change mine', 'Add a database to mine', 'Add a cache to mine', 'Try in a temporary environment: mine', 'Restart mine', 'Freeze mine', 'Scale mine', 'Runtime of mine', 'Deliver mine']);
  });
  // W21 RC11: an operation is offered only when it applies to the service's Stage now
  it('offers only the operations that apply to the Stage', () => {
    const ops = (st?: { frozen?: boolean | null } | null) => svcCommands('s', true, st).map((x) => x.t).filter((t) => /^(Restart|Freeze|Unfreeze|Scale) /.test(t));
    expect(ops()).toEqual([]);
    expect(ops(null)).toEqual([]);
    expect(ops({ frozen: false })).toEqual(['Restart s', 'Freeze s', 'Scale s']);
    expect(ops({ frozen: true })).toEqual(['Restart s', 'Unfreeze s', 'Scale s']);
    expect(ops({ frozen: null })).toEqual(['Restart s', 'Scale s']);
    expect(opsApply({ frozen: true })).not.toContain('pause');
    expect(commandTarget('restart orders')).toBe('orders');
  });
  it('reads the service a restore search names', () => {
    expect(restoreTarget('restore payments-webhooks')).toBe('payments-webhooks');
    expect(restoreTarget('back up orders')).toBe('orders');
  });
});

// U16 (RC15): one index holds every entity, command, operation and setting, each found by its label, key and aliases
describe('unified audit round 1, U16: the palette answers every word a tester tried', () => {
  it.each([
    ['vulnerab', 'Security: vulnerabilities across the fleet'], ['security', 'Security: vulnerabilities across the fleet'],
    ['switch person', 'Switch person'], ['change failure rate', 'Go to Metrics'], ['undeclared', 'Services found running with no contract'],
    ['break glass', 'Emergency access'], ['restart orders', 'Restart orders'], ['orders runtime', 'Runtime of orders'], ['add cache orders', 'Add a cache to orders'],
    // W20: a hyphen joins words either way, a kind word finds that kind, and a bare cache word leads with adding one
    ['break-glass', 'Open settings'], ['payments team', 'payments'], ['cache', 'Add a cache to a service'],
  ])('%s finds %s', (q, want) => {
    const items = [...PAL_ACTIONS, ...PAL_SETTINGS, ...svcCommands('orders', true, { frozen: false }), { k: 'Team', t: 'payments', h: '#/teams/payments' }];
    const { groups } = paletteGroups(q, items, [], () => []);
    expect(groups[0]?.list.map((x) => x.t)).toContain(want);
  });
});

describe('flow audit C10 and M5', () => {
  it('shows one row per object, even when two searches reach it', () => {
    const v = paletteGroups('stripe', [{ k: 'External system', t: 'stripe', h: '#/externals/stripe' }, { k: 'External system', t: 'Stripe', h: '#/fleet/externals/stripe' }], [], () => []);
    expect(v.groups[0].list.length + v.more.length).toBe(1);
  });
  it('finds the words people search with: build a service, add environment, break glass, restart, share, data box', () => {
    const first = (q: string) => paletteGroups(q, PAL_ACTIONS, [], () => [])['groups'][0]?.list[0]?.h;
    expect(first('build a service')).toBe('#/build/service');
    expect(first('add environment')).toBe('#/build/path?focus=new:env');
    expect(first('break glass')).toBe('#/settings');
    expect(first('restart')).toBe('#/delivery');
    expect(first('share')).toBe('#/build/registry?share=1'); // flow audit B12: sharing the catalog has its own path
    expect(asksRestore('data box'), 'a data box search lists the backed-up boxes').toBe(true);
  });
  it('names every kind in the right column in the lexicon\'s words', () => {
    expect([kindLabel('Team'), kindLabel('Action'), kindLabel('Inferred service'), kindLabel('Advisory')]).toEqual(['Team', '', 'Found running', 'Vulnerability']);
  });
});

// V25 (RC15): one index answers the words people type, and every search input's no-match offers the next step
describe('V25: the palette answers the words people use', () => {
  const all = [...PAL_ACTIONS, ...PAL_SETTINGS, ...PAL_TERMS];
  const first = (q: string) => paletteGroups(q, all, [], () => []).groups[0]?.list[0]?.t ?? '';
  it('finds unowned, unclaimed, add a cache and break glass, and ranks a command before a setting', () => {
    expect(first('unowned')).toBe('Services with no owner');
    expect(first('unclaimed')).toBe('Services with no owner');
    expect(first('add a cache')).toBe('Add a cache to a service');
    expect(first('argo')).toBe('Connect a data source');
    expect(paletteGroups('break glass', all, [], () => []).groups[0].list.some((r) => r.k === 'Setting' && /Emergency access/.test(r.t))).toBe(true);
  });
  it('the settings search reads the palette\'s own setting matcher, and every search input offers NoMatch', async () => {
    const { readFileSync } = await import('node:fs');
    const set = readFileSync('src/app/views/arrives/ViewSettings.svelte', 'utf8');
    expect(set).toMatch(/const hit = \(it: SetItem\) => setMatch\(it, find\)/);
    for (const f of ['src/app/views/arrives/ViewSettings.svelte', 'src/app/GlossaryDialog.svelte', 'src/app/views/home/OvFolds.svelte']) expect(readFileSync(f, 'utf8'), f).toContain('<NoMatch');
    const { setMatch, SETI } = await import('./data/api/settings.ts');
    expect(SETI.filter((it) => setMatch(it, 'break glass')).length).toBeGreaterThan(0);
  });
});
