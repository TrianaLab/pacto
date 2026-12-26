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
    // R12-31 (RC69): both doors draw the one rule and, with Temporary picked, say why the path field is gone
    expect($('[data-envc-rule]')?.textContent).toContain('no step on the path');
    $<HTMLInputElement>('[data-envc-life="temporary"]')!.click(); flushSync();
    expect($('[data-envc-where]')).toBeNull();
    expect($('[data-envc-nowhere]')?.textContent).toMatch(/^Where on the path: nowhere\. A temporary environment is no step on a ladder/);
  });
  it('R12-31: the header door and the ladder + offer the same option set', () => {
    expect(envModeOptions('insert')).toEqual(envModeOptions('create'));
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
});
