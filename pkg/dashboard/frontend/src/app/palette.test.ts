import { describe, it, expect } from 'vitest';
import { ASKS, askOf, opCommands, paletteGroups, marks, PAL_ACTIONS, PAL_SETTINGS, PAL_TERMS, auditAnswer, TOP, svcCommands, offCommands, asksRestore, restoreTarget, kindLabel } from './palette.ts';
import { builderHref } from './kit/doors.ts';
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
    expect(PAL_ACTIONS.filter((a) => /^(Import|Install) /.test(a.t)).map((a) => a.h)).toEqual(['#/build/catalog?import=interface', '#/build/catalog?import=adapter', '#/build/catalog?open=producers&install=1', '#/build/catalog?import=catalog']);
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
    expect(auditAnswer('Who approved payments-service yesterday?')?.h).toBe('#/audit?range=yesterday&obj=payments-service&did=approved');
    // RC33: the subject is one object, exactly, never a list of its words
    expect(auditAnswer('who changed payments api')).toMatchObject({ t: 'Audit log: who changed, about payments-api', h: '#/audit?obj=payments-api' });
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
    // R12-20 (RC15): on another team's service Change and Add keep their verb, shown only when it is typed
    expect(svcCommands('gw', false).filter((x) => !x.verb).map((x) => x.t)).toEqual(['Runtime of gw', 'Why gw has problems', 'Deliver gw']);
    expect(svcCommands('gw', false).filter((x) => x.verb).map((x) => x.t)).toEqual(['Change gw', 'Add a database to gw', 'Add a cache to gw']);
    const items = [...PAL_ACTIONS, ...svcCommands('payments-worker', false), { k: 'Service', t: 'payments-worker', h: '#/services/payments-worker' }];
    expect(paletteGroups('add cache to payments-worker', items, [], () => []).groups[0].list[0].t).toBe('Add a cache to payments-worker');
    expect(paletteGroups('payments-worker', items, [], () => []).groups[0].list.map((x) => x.t)).not.toContain('Change payments-worker');
    // the Stage's state decides its operations (W21 RC11, data/stageOps.test.ts iterates every state)
    expect(svcCommands('mine', true, { stage: true, frozen: false, env: 'prod' }).map((x) => x.t)).toEqual(['Change mine', 'Add a database to mine', 'Add a cache to mine', 'Try in a temporary environment: mine', 'Restart mine in prod', 'Scale mine in prod', 'Rotate a secret of mine in prod', 'Freeze mine in prod', 'Emergency access to mine in prod', 'Runtime of mine', 'Why mine has problems', 'Deliver mine']);
  });
  it('reads the service a restore search names', () => {
    expect(restoreTarget('restore payments-webhooks')).toBe('payments-webhooks');
    expect(restoreTarget('back up orders')).toBe('orders');
  });
});

// U16 (RC15): one index holds every entity, command, operation and setting, each found by its label, key and aliases
describe('unified audit round 1, U16: the palette answers every word a tester tried', () => {
  it.each([
    ['vulnerab', 'Security lens: services with open vulnerabilities'], ['security', 'Security lens: services with open vulnerabilities'],
    ['switch person', 'Switch person'], ['change failure rate', 'Change failure rate: the changes that failed'], ['deploy frequency', 'Deploy frequency: the promotions'], ['release check', 'Add a gate on a step'], ['undeclared', 'Services found running with no contract'],
    ['break glass', 'Emergency access'], ['restart orders', 'Restart orders in prod'], ['orders runtime', 'Runtime of orders'], ['add cache orders', 'Add a cache to orders'],
    // W20: a hyphen joins words either way, a kind word finds that kind, and a bare cache word leads with adding one
    ['break-glass', 'Open settings'], ['payments team', 'payments'], ['cache', 'Add a cache to a service'],
  ])('%s finds %s', (q, want) => {
    const items = [...PAL_ACTIONS, ...PAL_SETTINGS, ...svcCommands('orders', true, { stage: true, frozen: false, env: 'prod' }), { k: 'Team', t: 'payments', h: '#/teams/payments' }];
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
    expect(first('build a service')).toBe(builderHref({}, 'build'));
    expect(first('add environment')).toBe('#/build/path?focus=new:env');
    expect(first('break glass')).toBe('#/settings');
    expect(first('restart'), 'R5-19: asks which service, then opens its own Restart').toBe('ask:restart ');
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
    expect(first('argo')).toBe('Connect Argo CD');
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

describe('searchWords (W20, RC15): every search box sends the server the words that name an object', () => {
  it.each([['payments team', 'payments'], ['restart orders', 'orders'], ['restore payments-webhooks', 'payments-webhooks'], ['add a cache to orders', 'orders'], ['break-glass', 'break-glass'], ['team', 'team'], ['orders-service', 'orders-service']])('%s searches %s', async (q, want) => {
    const { searchWords } = await import('./palette.ts');
    expect(searchWords(q)).toBe(want);
  });
});

// R4-21 (RC15): one index for every search box: multi-word, question words, verbs with no object, identity-deduped teams
import { searchWords, CONNECT } from './palette.ts';
import { SRC_DOC } from './views/ops/ops.ts';
import { setMatch, SETI } from './data/api/settings.ts';
describe('R4-21: the one palette index', () => {
  it('reads a question or verb word before a name as the name', () => {
    for (const q of ['runtime orders-service', 'why orders-service', 'stripe callers', 'who owns orders-service', 'restart orders-service']) expect(searchWords(q), q).toMatch(/^(orders-service|stripe)$/);
    expect(paletteGroups('why orders-service', svcCommands('orders-service', false), [], () => []).groups[0].list[0].t).toBe('Why orders-service has problems');
    expect(paletteGroups('runtime orders-service', svcCommands('orders-service', false), [], () => []).groups[0].list[0].t).toBe('Runtime of orders-service');
  });
  it('answers a verb with no object and connect <kind> with that kind\'s own step', () => {
    const first = (q: string) => paletteGroups(q, PAL_ACTIONS, [], () => []).groups[0]?.list[0];
    expect(first('freeze')?.t).toBe('Freeze a Stage');
    expect(first('restart')?.t).toBe('Restart a service');
    expect(first('connect argo')).toMatchObject({ t: 'Connect Argo CD', h: '#/sources/connect?kind=argocd&step=2' });
    for (const [id] of CONNECT) expect(SRC_DOC[id], id).toBeTruthy();
  });
  it('one team under any of its names is one result, the name you typed with its kind word first', () => {
    const its = [{ k: 'Team', t: 'payments-team', h: '#/teams/payments-team' }, { k: 'Team', t: 'payments', h: '#/teams/payments' }, { k: 'Service', t: 'payments', h: '#/services/payments' }];
    const g = paletteGroups('payments team', its, [], () => []);
    expect(g.groups[0].list[0].h).toBe('#/teams/payments');
    expect(g.groups[0].list.filter((r) => r.k === 'Team').length).toBe(1);
  });
  it('Settings Find matches as the palette does: break-glass finds Emergency access', () => {
    const hits = (q: string) => SETI.filter((it) => setMatch(it, q)).map((it) => it.label);
    const ea = SETI.find((it) => /emergency/i.test(it.label));
    expect(ea).toBeTruthy();
    for (const q of ['break-glass', 'break glass', 'breakglass', 'emergency access']) expect(hits(q), q).toContain(ea!.label);
    expect(paletteGroups('break-glass', PAL_SETTINGS, [], () => []).groups[0].list.map((r) => r.t)).toContain(ea!.label);
  });
});
import { addsOne } from './data/api/home.ts';
import { api } from '../lib/api.ts';
import { vi } from 'vitest';
describe('R4-21: an Add command opens the address its Request door opens', () => {
  it('adds the one offering of its kind, searches when there are several', async () => {
    const sp = vi.spyOn(api, 'fleetEntities').mockImplementation((async (q: { text?: string }) => ({ entities: q.text === 'cache' ? [{ label: 'valkey' }] : [{ label: 'postgresql' }, { label: 'mysql' }] })) as never);
    expect((await addsOne({ k: 'Action', t: 'Add a cache to w', h: '#/services/w?edit=1&find=cache' })).h).toBe('#/services/w?edit=1&add=valkey');
    expect((await addsOne({ k: 'Action', t: 'Add a database to w', h: '#/services/w?edit=1&find=database' })).h).toBe('#/services/w?edit=1&find=database');
    sp.mockRestore();
  });
});
describe('R4-32: each object routes to its own level', () => {
  it('an offering and the contract behind it are one result, the offering page', () => {
    const g = paletteGroups('cache', [{ k: 'Service', t: 'cache', h: '#/services/cache' }, { k: 'Offering', t: 'cache', h: '#/offerings/cache' }], [], () => []);
    expect(g.groups[0].list.map((r) => r.h)).toEqual(['#/offerings/cache']);
    expect(g.more).toEqual([]);
  });
});
import { versionHref } from './kit/entities.ts';
it('a version opens at its object\'s level (R4-32)', () => {
  expect(versionHref('offering', 'postgresql', '17.1.0')).toBe('#/offerings/postgresql?tab=history');
  expect(versionHref('service', 'orders', '1.2.0')).toBe('#/services/orders/v/1.2.0');
});

// R5-19 (RC15): the one index answers the words the testers typed: aliases, a verb before the object, a kind before the
// name, a hyphenated name as one phrase, and an action that asks for its object
import { paletteGroups as pgR5, PAL_ACTIONS as ACTS, searchWords as sw } from './palette.ts';
import { forms, matchesAll, queryWords } from './kit/match.ts';
import { paletteMatch } from './views/arrives/canvas.ts';
describe('R5-19 the one palette index', () => {
  const ent = (k: string, t: string, s = '') => ({ k, t, s, h: `#/${k}/${t}` });
  const items = [...ACTS, ent('External system', 'stripe', 'payments · outside system'), ent('Team', 'payments'), ent('Setting', 'Public badges', 'show team payments badges'), ent('Service', 'obs-platform'), ent('Setting', 'Pacto mode', 'platform or observe'), ent('Service', 'payments-service', 'payments')];
  const top = (q: string) => pgR5(q, items as never, [], () => []).groups[0]?.list.map((r) => r.t) ?? [];
  it('"to do", "attention" and "urgent" open the to-do, never only the glossary', () => {
    for (const q of ['to do', 'attention', 'urgent']) expect(top(q)[0], q).toBe('Open your to do on Home');
  });
  it('a kind before the name finds that object first', () => { expect(top('team payments')[0]).toBe('payments'); expect(sw('team payments')).toBe('payments'); });
  it('a verb before the object finds the object', () => { expect(top('claim stripe')).toContain('stripe'); expect(sw('claim stripe')).toBe('stripe'); });
  it('a hyphenated name is one phrase', () => { expect(top('obs-platform')).toEqual(['obs-platform']); expect(queryWords('obs-platform')).toEqual(['obs platform']); });
  it('an action asks for its object', () => { expect(top('freeze a stage')[0]).toBe('Freeze a Stage'); expect(ACTS.find((a) => a.t === 'Freeze a Stage')!.h).toBe('ask:freeze '); });
  it('aliases match in every search box that reads the rule (palette, settings, the builder Add list)', () => {
    expect(forms('pg')).toContain('postgresql');
    expect(matchesAll('PostgreSQL database', 'pg')).toBe(true);
    expect(paletteMatch({ label: 'postgresql', words: 'postgresql database' } as never, 'pg')).toBe(true);
    expect(matchesAll('break glass, emergency access', 'break-glass')).toBe(true);
  });
});

// R6-21 (RC15): the testers' searches each open the object's own action, with its filter
describe('R6-21: the palette opens the thing asked for', () => {
  const first = (q: string, items = PAL_ACTIONS) => paletteGroups(q, items, [], () => [])['groups'][0]?.list[0];
  it('an external system is never also a team', () => {
    const items = [...PAL_ACTIONS, { k: 'Team', t: 'external/stripe', h: '#/teams/external%2Fstripe' }, { k: 'External system', t: 'stripe', h: '#/externals/stripe' }] as never[];
    const all = paletteGroups('stripe', items, [], () => []).groups.flatMap((g) => g.list);
    expect(all.map((r) => r.k)).not.toContain('Team');
    expect(all[0].h).toBe('#/externals/stripe');
  });
  it('who approved opens the approvals, never the whole log', () => {
    expect(auditAnswer('who approved')?.h).toBe('#/audit?did=approved');
    expect(auditAnswer('who froze prod')?.h).toBe('#/audit?env=prod&did=froze');
    expect(auditAnswer('who changed prod')?.h).toBe('#/audit?env=prod');
  });
  it('freeze words open Freeze, never Go to Delivery first', () => {
    for (const q of ['freeze', 'freeze a stage', 'unfreeze', 'restart']) expect(first(q)?.t, q).not.toBe('Go to Delivery');
  });
  it('a metric opens its records', () => {
    expect(first('deploy frequency')?.h).toBe('#/metrics/runs?metric=promotions');
    expect(first('lead time')?.h).toBe('#/metrics/runs?metric=leadTime');
  });
});

// R6-21 (RC15) property: every palette action opens a registered page or asks for its object, never a dead address
import { route as routeP } from './router.ts';
it('every palette action opens a page the router serves, or asks which object (R6-21)', () => {
  for (const a of PAL_ACTIONS) {
    if (a.h.startsWith('ask:')) { expect(Object.keys(ASKS), a.t).toContain(a.h.slice(4).trim()); continue; }
    if (!a.h.startsWith('#')) continue;
    expect(routeP(a.h).kind, `${a.t} → ${a.h}`).not.toBe('notfound');
  }
});

// R8-10 (RC15) property: every Stage operation of the one registry (data/stageOps.ts DAY2) is findable by its UI verb: the
// verb alone asks which service, and a named service whose Stage it applies to offers it, opening that operation on the
// Stage page, only when the person may run it (canAct). A new operation in DAY2 is findable without touching the palette.
import { DAY2, ON_BOX, opHref } from './data/stageOps.ts';
describe('every registered operation is findable by its verb (R8-10)', () => {
  const all = { stage: true, frozen: false, undo: true, promote: true, env: 'prod' };
  it.each(DAY2.filter(([id]) => !ON_BOX.includes(id)).map(([id, label]) => [id, label] as const))('%s (%s)', (id, label) => {
    const verb = label.toLowerCase();
    expect(askOf(verb + ' '), `${verb} alone asks which service`).not.toBeNull();
    expect(paletteGroups(label, PAL_ACTIONS, [], () => []).groups[0]?.list.some((r) => r.h === `ask:${verb} `), `${label} finds its command`).toBe(true);
    const st = id === 'resume' ? { ...all, frozen: true } : all;
    expect(opCommands('orders', st).map((x) => x.h)).toContain(opHref('orders', st, id));
    expect(opCommands('orders', st, (op) => op !== id).map((x) => x.h), 'never when the person may not run it').not.toContain(opHref('orders', st, id));
    expect(Object.keys(ASKS)).toContain(verb);
    // R11-12 (RC15): a verb after the name is the same command as before it: the server reads the same name and the
    // palette leads with the same operation
    expect(sw(`orders ${verb}`), `orders ${verb}`).toBe(sw(`${verb} orders`));
    expect(sw(`orders ${verb} prod`), `orders ${verb} prod`).toBe('orders');
    const cmds = svcCommands('orders', true, st);
    expect(paletteGroups(`orders ${verb}`, cmds, [], () => []).groups[0]?.list[0]?.h, `orders ${verb}`).toBe(paletteGroups(`${verb} orders`, cmds, [], () => []).groups[0]?.list[0]?.h);
  });
  it('ranks a service before its Stages, unless the search names Stages', () => {
    const items = [{ k: 'Stage', t: 'Stage scale-svc-001 prod', h: '#/stages/scale-svc-001/prod' }, { k: 'Service', t: 'scale-svc-001', h: '#/services/scale-svc-001' }];
    expect(paletteGroups('svc', items, [], () => []).groups[0].list[0].k).toBe('Service');
    expect(paletteGroups('stage svc', items, [], () => []).groups[0].list[0].k).toBe('Stage');
  });
});

// R10-19 (RC15): a name one slip away is offered as Did you mean, never an empty answer; every operation of the registry
// that a person runs by name has its verb command in the palette, and a restore opens the data box's restore flow (its
// backups), never a free Stage select
import { nearName, editDistance } from './kit/match.ts';
import { OPS } from './data/flows/ops.ts';
describe('the palette finds a near name and every operation (R10-19)', () => {
  it('a typo finds the name as Did you mean', () => {
    const items = [{ k: 'Service', t: 'orders-service', h: '#/services/orders-service' }, { k: 'Service', t: 'payments', h: '#/services/payments' }] as never[];
    const r = paletteGroups('orders-servise', items, [], () => []);
    expect(r.groups[0]?.g).toBe('Did you mean');
    expect(r.groups[0]?.list.map((x) => x.t)).toEqual(['orders-service']);
    expect(nearName('paymnts', 'payments')).toBe(true);
    expect(nearName('orders', 'orders')).toBe(false);
    expect(editDistance('kitten', 'sitting')).toBe(3);
  });
  it.each(DAY2.filter(([id]) => id in OPS).map(([id, label]) => [id, label] as const))('%s has its verb command', (id, label) => {
    if (ON_BOX.includes(id)) {
      const cmds = boxCommands('orders', [{ name: 'db', backed: true } as never]);
      expect(cmds.some((c) => /^Restore|^Backups/.test(c.t)), id).toBe(true);
      expect(cmds.find((c) => c.t.startsWith('Restore'))?.h, 'restore opens the data box flow').toMatch(/data|restore/);
    } else expect(PAL_ACTIONS.some((a) => a.h === `ask:${label.toLowerCase()} `), `${id}: ${label}`).toBe(true);
  });
});

// R13-24 (RC15) property, superseded by R14-26: every Stage operation answers its verb plus a service's name when the one
// permission check lets the person run it, ranked first; refused, it is never offered (search.property.test.ts holds the
// refusal for every operation). 'claim' finds outside systems and 'view only' finds agent access.
describe('every operation answers its verb on any service (R13-24, R14-26)', () => {
  const st = { stage: true, frozen: false, undo: true, promote: true, env: 'prod' };
  it.each(DAY2.filter(([id]) => !ON_BOX.includes(id) && id !== 'resume').map(([id, label]) => [id, label] as const))('%s (%s)', (id, label) => {
    const verb = label.split(' ')[0].toLowerCase();
    for (const may of [true, false]) {
      const items = svcCommands('orders', may, st, () => may);
      const hit = paletteGroups(`${verb} orders`, items, [], () => []).groups.flatMap((g) => g.list).find((x) => x.h === opHref('orders', st, id));
      expect(!!hit, `${verb} orders (may ${may})`).toBe(may);
    }
  });
  it('claim finds outside systems and view only finds agent access', () => {
    const first = (q: string) => paletteGroups(q, PAL_ACTIONS, [], () => []).groups.flatMap((g) => g.list).map((x) => x.t);
    expect(first('claim')).toContain('Take ownership of an external system');
    expect(first('view only')).toContain('New agent access');
  });
});

// cold test W14: a newcomer with nothing searches for how to start; the small-team door (the free Oracle path) answers
// bootstrap, free and oracle, and each door opens its docs through door:<i>, the index doorLinks reads
describe('the ways in', () => {
  it.each(['bootstrap', 'free', 'oracle', 'install pacto', 'small team'])('%s finds the small-team door', (q) =>
    expect(paletteGroups(q, PAL_ACTIONS, [], () => []).groups[0].list.map((r) => r.h)).toContain('door:1'));
  it('quickstart finds the laptop door', () => expect(paletteGroups('quickstart', PAL_ACTIONS, [], () => []).groups[0].list.map((r) => r.h)).toContain('door:0'));
});
