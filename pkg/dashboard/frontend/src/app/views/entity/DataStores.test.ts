// minor 5 (cold test 11): a store named like its offering never shows two links with one name to two places
import { describe, it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

vi.mock('../../data/api/databox.ts', async (orig) => ({
  ...(await orig<typeof import('../../data/api/databox.ts')>()),
  boxHref: (s: string, n: string) => `#/services/${s}/data/${n}`,
  storesOf: async () => [{ name: 'postgresql', offering: 'postgresql', status: 'no backup', tone: 'wait', backed: false }],
}));
const { default: DataStores } = await import('./DataStores.svelte');
const { toneGlyph } = await import('../../kit/kit.ts');

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });

describe('DataStores', () => {
  it('names the box by its name and its offering as the offering', async () => {
    const t = document.createElement('div'); document.body.append(t);
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', add: true } }));
    for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r));
    flushSync();
    const links = [...t.querySelectorAll('[data-svc-box] a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toEqual([['postgresql', '#/services/pw/data/postgresql'], ['the postgresql offering', '#/offerings/postgresql'], ['its request', '#/offerings/requests/pw.postgresql']]); // V17: the request's one page
    expect(t.querySelector('[data-svc-data-add]')!.className).toBe('linkb'); // one style with Uses' Add resource, a link: actions live in the rail
  });
  it('cold test 13 C5: one line per store in ladder order, said as the header says it, with the version it arrives in and the restores asked for', async () => {
    const { dataSummary, statusLine } = await import('../../data/api/databox.ts');
    // the restores asked for and not done are served (pkg/facts databox.asked)
    const { serveFacts, settle } = await import('../../data/facts.testkit.ts');
    serveFacts({ 'databox.asked|||||pw/postgresql': { total: 1, known: true, rows: ['prod/r1'], unit: 'restore' } });
    const store = { name: 'postgresql', offering: 'postgresql', status: 'Ready', tone: 'ok' as const, backed: true,
      envs: [{ env: 'prod', status: '', tone: 'wait' as const, arrives: '1.9.0' }, { env: 'test', status: 'Ready, backed up 2026-12-14 13:02', tone: 'ok' as const }] };
    const t = document.createElement('div'); document.body.append(t);
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', given: [store], order: ['test', 'prod'] } }));
    flushSync();
    const line = 'Ready, backed up 2026-12-14 13:02 in test, not in prod yet (it comes with 1.9.0)';
    expect(statusLine(store, ['test', 'prod'])).toBe(line);
    expect(t.querySelector('[data-svc-box-status]')!.textContent!.trim()).toBe(`✓ ${line}`);
    // the header reads the same formatter: the two surfaces agree
    expect(dataSummary([store], ['test', 'prod'])!.text).toBe(`postgresql: ${line}`);
    await settle();
    expect(t.querySelector('[data-svc-box-asked]')!.textContent, 'cold test 13 M4: a restore asked for shows on the service too').toBe('1 restore asked for, not done yet');
  });
  it('cold test 14 C5: a store that keeps no backup draws the warning glyph and the finding with its fix, as the header does', async () => {
    const { dataSummary, backupFindings } = await import('../../data/api/databox.ts');
    const { toneGlyph } = await import('../../kit/kit.ts');
    const store = { name: 'pg', offering: 'postgresql', status: 'Ready', tone: 'warn' as const, backed: false, noBackupIn: ['prod'], envs: [{ env: 'prod', status: 'Ready, no backup', tone: 'warn' as const }] };
    const t = document.createElement('div'); document.body.append(t);
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', add: true, given: [store] } }));
    flushSync();
    expect(t.querySelector('[data-svc-box-status] .g')!.textContent).toBe('▲');
    expect(toneGlyph(dataSummary([store])!.tone), 'the header draws the same glyph').toBe('▲');
    const w = t.querySelector('[data-svc-box-nobackup]')!;
    expect(w.textContent).toContain(backupFindings('pw', [store])[0].text);
    expect(w.querySelector('a')!.getAttribute('href')).toBe('#/services/pw?edit=1&env=prod&focus=pg');
    expect([toneGlyph('ok'), toneGlyph('warn'), toneGlyph('err'), toneGlyph('wait'), toneGlyph('nope')]).toEqual(['✓', '▲', '✕', '○', '?']);
  });
  it('cold test 13 B6: reads the stores the page sorted, saying while it reads and when it could not', () => {
    const t = document.createElement('div'); document.body.append(t);
    const a = mount(DataStores, { target: t, props: { svc: 'pw', given: null } }); apps.push(a);
    flushSync();
    expect(t.querySelector('[role=status]')!.textContent).toContain('Reading what pw stores…');
    unmount(a); apps.pop();
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', given: 'unread' } }));
    flushSync();
    expect(t.querySelector('[data-svc-data-unread]')).not.toBeNull();
  });
});

describe('DataStores empty', () => {
  it('cold test 15 M8: the empty state promises the steps Add data takes, never a database and its backup at once', () => {
    const t = document.createElement('div'); document.body.append(t);
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', add: true, given: [] } }));
    flushSync();
    expect(t.querySelector('[data-svc-nodata]')!.textContent).toBe('This service has no database yet. Add one with Add a data store above, then attach a backup to it.');
    // audit r3 W39 detector: a sentence that points at a control ("with <label>") names one the page draws
    const named = t.querySelector('[data-svc-nodata]')!.textContent!.match(/ with (.+?) above/)![1];
    expect([...t.querySelectorAll('a, button')].map((x) => x.textContent?.trim())).toContain(named);
  });
});

describe('DataStores claimed (U08)', () => {
  it('a claimed database the current revision names no configuration of is listed under Data, never "no database"', () => {
    const t = document.createElement('div'); document.body.append(t);
    apps.push(mount(DataStores, { target: t, props: { svc: 'fee', add: true, given: [], claimed: [{ offering: 'postgresql', provider: 'postgresql', phase: 'requested', tone: 'warn', word: 'Claimed, not created', required: true, compatibility: '', version: '17.2.0', range: 'in-range' }] } }));
    flushSync();
    expect(t.querySelector('[data-svc-nodata]')).toBeNull();
    expect(t.querySelector('[data-svc-data]')!.getAttribute('data-svc-data')).toBe('1');
    const li = t.querySelector('[data-svc-claimed="postgresql"]')!;
    // the claim's state is the server's one word for it (pkg/fleet ClaimPhase, facts service.claims), never a second one here
    expect(li.querySelector('[data-state-word]')!.getAttribute('data-state-word')).toBe('Claimed, not created');
    expect(li.textContent).toBe(`postgresql${toneGlyph('warn')} Claimed, not createdno configuration yet`);
    expect(li.querySelector('.s')!.getAttribute('title')).toBe('It claims postgresql (postgresql 17.2.0), and its current revision names no configuration of it, so Pacto creates and backs up nothing for it. Add it with Add a data store above.');
  });
});

describe('DataStores claimed twice', () => {
  it('two claims of one offering both list, never a duplicate key that stops the page', () => {
    const t = document.createElement('div'); document.body.append(t);
    const c = { offering: 'postgresql', provider: 'postgresql', phase: 'unknown', tone: 'unknown', word: "Can't tell", required: true, compatibility: '' };
    apps.push(mount(DataStores, { target: t, props: { svc: 'tix', given: [], claimed: [{ ...c, version: '17.2.0' }, { ...c, version: '16.4.0' }] } }));
    flushSync();
    expect(t.querySelector('[data-svc-data]')!.getAttribute('data-svc-data')).toBe('2');
  });
});
