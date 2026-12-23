// One count rule for a step's release checks (#600 M16 phase 5): the platform's checks, then '+N added by services'. The
// ladder strip, its popover, Build's diamond, the Stage and the service all say it through checkCount, so every surface
// shows the same count for every step.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { checkCount, splitChecks, diamonds } from '../data/verdict.ts';
import { ladderRows } from '../iso/scenes.ts';
import SvcLadder from '../views/entity/SvcLadder.svelte';
import Checklist from './Checklist.svelte';

const g = (type: string, stages: number, block?: string) => ({ type, label: type, state: 'clear', rule: type, stages, ...(block ? { block } : {}) });
// six checks every Stage on the step runs (two named by the platform map), one only one of the step's three Stages adds,
// and the soak window every Stage runs, which judges a release after it lands and is no release check. A check the read
// leaves unmarked is the platform's only when it names a block (U11: the platform map's YAML declares it)
const STEP = [g('check', 3), g('impact', 3), g('readiness', 3, 'readiness-prod'), g('vuln', 3), g('person', 3, 'approval-prod'), g('waves', 3), g('budget', 1), g('soak', 3)];
const svc = { name: 'payments-service', version: '2.2.0', targets: [], dlv: { ladder: { id: 'main', name: 'main', path: ['test', 'prod'], gates: { 'test>prod': STEP } }, rows: [{ env: 'test', cluster: 'c1', held: false, unknown: false, ver: '2.2.0' }, { env: 'prod', cluster: 'c2', held: true, unknown: false, ver: '2.1.3' }], from: 'stages' as const, why: '' } };

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });
const put = (C: unknown, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C as never, { target: d, props })); flushSync(); return d; };

describe('the check count rule', () => {
  it('counts the platform checks, then those a service added', () => {
    // waves and the error budget one Stage adds are one gate, Progressive rollout, as the rows draw it (cold test 7 C1)
    expect(checkCount(STEP)).toMatchObject({ platform: 2, services: 4, text: '6', said: '2 platform gates + 4 added by services' });
    expect(checkCount(STEP.filter((x) => x.type !== 'waves'))).toMatchObject({ platform: 2, services: 4, text: '6' });
    expect(checkCount([g('check', 2)])).toMatchObject({ text: '1', said: '1 gate added by services' });
    expect(checkCount([g('check', 2, 'check')])).toMatchObject({ text: '1', said: '1 platform gate' });
    expect(checkCount([])).toMatchObject({ text: '0', services: 0 });
    // a check the platform map names is the platform's even where only some Stages run it, and one every Stage runs that
    // the map does not name is still the services' (U11)
    expect(checkCount([g('check', 3), g('window', 0, 'freeze-window')])).toMatchObject({ platform: 1, services: 1 });
    // the map's mark draws each kind with its own glyph, only when there is one
    expect(diamonds(checkCount(STEP))).toBe('◆ 2 ◇ 4');
    expect(diamonds(checkCount([g('check', 1)]))).toBe('◇ 1');
    expect(diamonds(checkCount([]))).toBe('◆ 0');
    // soak and verify judge a release after it lands: listed apart, never counted
    expect(splitChecks(STEP).after.map((x) => x.type)).toEqual(['soak']);
    expect(checkCount([g('check', 1), g('soak', 1), g('verify', 1)]).text).toBe('1');
    // the read's mark counts over the whole step: a page narrowed to one service (every gate on its one Stage) says the
    // step's count, never its own
    const one = [g('check', 1), g('impact', 1), g('budget', 1)].map((x) => ({ ...x, platform: x.type !== 'budget' }));
    expect(checkCount(one).text).toBe('3');
  });

  it('the service, the Stage and the checklist say the same count for the step', () => {
    expect(ladderRows(svc)!.rows[1].gate!.count.text).toBe('6');
    const page = put(SvcLadder as unknown, { m: svc });
    const stage = put(SvcLadder as unknown, { m: svc, here: 'prod' });
    const list = put(Checklist as unknown, { checks: [], count: checkCount(STEP) });
    for (const d of [page, stage]) expect(d.querySelector('[data-checks]')!.getAttribute('data-checks')).toBe('6');
    expect(list.querySelector('[data-checks]')!.textContent).toBe('2 platform gates + 4 added by services');
    expect(stage.querySelector('[aria-current=location]')!.getAttribute('data-rung')).toBe('prod');
  });

  // cold test 14 C9: a waiting line and the gate chip before it name the version that waits, from the Stage's record
  it('names the version that waits on the waiting line and the gate chip', () => {
    const waiting = { ...svc, dlv: { ...svc.dlv, rows: [svc.dlv.rows[0], { ...svc.dlv.rows[1], wait: '2.2.0' }] } };
    const d = put(SvcLadder as unknown, { m: waiting });
    expect(d.querySelector('[data-rung="prod"]')!.textContent).toContain('2.2.0 waits for a person to decide');
    expect(d.querySelector('[data-gate-for]')!.textContent!.trim()).toBe('for 2.2.0');
    expect(put(SvcLadder as unknown, { m: svc }).querySelector('[data-rung="prod"]')!.textContent).toContain('a change waits for a person to decide');
  });

  it('the strip, its popover and Build\'s diamond count through the same rule', () => {
    // the Delivery strip's step chip and its fold (the popover) and Build's diamond draw checkCount's text, never a length
    const lm = readFileSync(join(__dirname, '../views/delivery/LmMap.svelte'), 'utf8');
    const build = readFileSync(join(__dirname, '../views/arrives/BuildPath.svelte'), 'utf8');
    expect(lm).toMatch(/fold\(checkCount\(gs\)/);
    expect(lm).toMatch(/@const cc = checkCount\(own\.flatMap/);
    expect(build).toMatch(/\{diamonds\(cc\)\}/);
    expect(lm + build).not.toMatch(/\$\{n\} gates|◆\{gs\.length|◆\{tg\}/);
  });
});
