// R9-08 (RC69): every mode of the new environment entry x every option: a mode offers only what it can do, and the form
// it draws offers exactly those lifetimes, enables reuse with a taken name, and never draws Temporary on a ladder's +
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import EnvCreate from './EnvCreate.svelte';
import { ENV_MODES, envModeOptions } from './envModes.ts';
import { edFrom, mapOf, type EdDraft } from '../../data/api/arrives.ts';

const meta = { asOf: '2026-12-24T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['test', 'staging', 'prod'], environmentTiers: {}, environments: [], ladders: [{ id: 'main', name: 'main', colour: 0, stations: ['test', 'prod'], services: 1, provenance: 'declared', source: 'stages', segments: [{ from: 'test', to: 'prod', gates: [] }] }, { id: 'edge', name: 'edge', colour: 1, stations: ['staging'], services: 1, provenance: 'declared', source: 'stages', segments: [] }] };
const map = () => mapOf({ ...ENV, ...meta } as never, '', { environments: [{ name: 'test' }, { name: 'staging' }, { name: 'prod' }], ladders: [{ name: 'main', path: ['test', 'prod'] }, { name: 'edge', path: ['staging'] }] });
let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const $ = <T extends Element = HTMLElement>(s: string) => document.body.querySelector<T>(s);
const type = (v: string) => { const n = $<HTMLInputElement>('[data-envc-name]')!; n.value = v; n.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };

describe('one option set per mode (R9-08)', () => {
  it('every mode offers at least one lifetime, and only edit and reuse skip the unique name', () => {
    for (const m of ENV_MODES) { const o = envModeOptions(m); expect(o.lifetimes.length, m).toBeGreaterThan(0); expect(o.uniqueName, m).toBe(m === 'create' || m === 'insert'); }
  });
  it.each([['create', ''], ['insert', 'main']] as const)('%s draws exactly the lifetimes it offers', (m, lid) => {
    const m0 = map();
    app = mount(EnvCreate, { target: document.body, props: { map: m0, draft: edFrom(m0), lid, at: lid ? 1 : -1 } });
    flushSync();
    const drawn = [...document.body.querySelectorAll<HTMLInputElement>('[data-envc-life]')].map((x) => x.value);
    const want = envModeOptions(m).lifetimes;
    expect(drawn.length ? drawn : ['persistent']).toEqual(want);
    // R11-28 (RC69): a ladder's + and + New environment draw the same option set: both lifetimes, and Where on the path
    // for each of them (Temporary never hides it)
    expect(drawn, `${m}: both lifetimes`).toEqual(['persistent', 'temporary']);
    expect($('[data-envc-where]'), `${m}: Where on the path (persistent)`).not.toBeNull();
    $<HTMLInputElement>('[data-envc-life="temporary"]')!.click(); flushSync();
    expect($('[data-envc-where]'), `${m}: Where on the path (temporary)`).not.toBeNull();
  });
  it('reuse adds the environment that exists: Put it here is enabled with its taken name, and renaming away leaves reuse', () => {
    const m0 = map(); let saved: EdDraft | null = null;
    app = mount(EnvCreate, { target: document.body, props: { map: m0, draft: edFrom(m0), onedit: (x: EdDraft) => (saved = x), lid: 'main', at: 1 } });
    flushSync();
    type('staging');
    $<HTMLButtonElement>('[data-envc-use="staging"]')!.click(); flushSync();
    const put = $<HTMLButtonElement>('[data-envc-useadd="staging"]')!;
    expect(put.disabled).toBe(false);
    expect(document.body.textContent).not.toMatch(/Name: staging/);
    type('staging-2');
    expect($('[data-envc-using]'), 'no stale joins-here line').toBeNull();
    type('staging');
    $<HTMLButtonElement>('[data-envc-use="staging"]')!.click(); flushSync();
    $<HTMLButtonElement>('[data-envc-useadd="staging"]')!.click(); flushSync();
    expect((saved as EdDraft | null)?.ladders.find((x) => x.id === 'main')?.path.map(String)).toContain('staging');
  });
  it('an empty name is said once, beside Add to draft', () => {
    const m0 = map();
    app = mount(EnvCreate, { target: document.body, props: { map: m0, draft: edFrom(m0) } });
    flushSync();
    expect(document.body.textContent!.split('Give the environment a name.').length - 1).toBe(1);
  });
  // R11-28 (RC69): a place that makes a loop with another ladder is refused before the draft: the refusal names that
  // ladder beside Add to draft, which stays disabled, nothing is saved, and the refusal clears once the place holds
  it('a loop is refused before the draft, naming the ladder, and clears with the input', () => {
    const ENV2 = { ...ENV, ladders: [ENV.ladders[0], { ...ENV.ladders[1], stations: ['prod', 'staging'], segments: [{ from: 'prod', to: 'staging', gates: [] }] }] };
    const m0 = mapOf({ ...ENV2, ...meta } as never, '', { environments: [{ name: 'test' }, { name: 'staging' }, { name: 'prod' }], ladders: [{ name: 'main', path: ['test', 'prod'] }, { name: 'edge', path: ['prod', 'staging'] }] });
    let saved: EdDraft | null = null;
    app = mount(EnvCreate, { target: document.body, props: { map: m0, draft: edFrom(m0), onedit: (x: EdDraft) => (saved = x), lid: 'main', at: 1 } });
    flushSync();
    type('staging');
    $<HTMLButtonElement>('[data-envc-use="staging"]')!.click(); flushSync();
    const put = $<HTMLButtonElement>('[data-envc-add]')!;
    expect(document.body.querySelector('.ed-bad')?.textContent, 'the refusal names the ladder').toMatch(/loop with ladder edge/);
    expect(put.disabled, 'Add to draft waits').toBe(true);
    put.click(); flushSync();
    expect(saved, 'nothing entered the draft').toBeNull();
    $<HTMLButtonElement>('.envcr .actions .btn:not([data-envc-add])')!.click(); flushSync();
    type('staging-2');
    expect(document.body.querySelector('.ed-bad'), 'no refusal outlives its input').toBeNull();
  });
});
