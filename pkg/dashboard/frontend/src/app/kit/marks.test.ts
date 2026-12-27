// RC40 (audit r3 W32, B6): marks and legend entries come from one list that explains each where it sits, and one Why?
// per subject per page. The class detectors: a legend key written as a bare word, a mark said in under three words, or two
// Why? controls for one subject fail here.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { MARKS } from './marks.ts';
import { BANNED } from './vocab.ts';
import WhyLink from './WhyLink.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });

it('says every mark in words that explain it', () => {
  for (const [k, m] of Object.entries(MARKS)) expect(m.says.split(/\s+/).length, k).toBeGreaterThanOrEqual(3);
  // a mark's words are the lexicon's (e2e/lexicon.spec.ts reads them only on the routes that draw the mark)
  for (const [k, m] of Object.entries(MARKS)) expect(BANNED.filter(([, re]) => re.test(m.says)).map(([r]) => r), k).toEqual([]);
  const dlv = readFileSync(join(__dirname, '../views/delivery/DlvNow.svelte'), 'utf8');
  const key = dlv.match(/const LM_KEY = \[(.*)\] as const;/)![1];
  expect(key).not.toMatch(/'(on its own|has it|unknown|moving|stopped)'\]/);
});

it('draws one Why? per subject on a page', async () => {
  const at = (props: Record<string, unknown>) => { const t = document.createElement('div'); document.body.append(t); apps.push(mount(WhyLink, { target: t, props })); };
  at({ pk: 'ent:stripe' }); at({ pk: 'ent:stripe' }); at({ pk: 'svc:orders' });
  flushSync(); await tick(); flushSync();
  expect([...document.querySelectorAll('[data-why]')].length).toBe(2);
  // the one shown leaves: the other takes its place
  unmount(apps.shift()!); flushSync(); await tick(); flushSync();
  expect([...document.querySelectorAll('[data-why]')].length).toBe(2);
});

// R7-31 (RC40): a drawing's caption is read from the list it draws. For every shape of a focused entity's scene (both
// sides, one side, none) and every state its models carry, the caption names where the entity stands by the plates drawn
// around it (never a position word: the isometric drawing runs diagonally) and explains every mark a model carries.
import { focusScene } from '../iso/scenes.ts';
import { stateGlyph } from '../iso/geo.ts';
it('every focused scene says where its entity stands and what each drawn mark means, from the drawn list', () => {
  const n = (label: string, tone: string) => ({ label, tone, ent: `svc:${label}` });
  const tones = ['ok', 'warn', 'err', 'none'];
  for (const [left, right] of [[1, 1], [1, 0], [0, 1], [0, 0]]) for (const tone of tones) {
    const sc = focusScene({ center: { label: 'james.wilson', ent: 'person:james.wilson' }, lt: 'Teams', rt: 'Owns', left: left ? [n('payments', tone)] : [], right: right ? [n('orders', tone)] : [] } as never);
    const note = sc.note ?? '';
    expect(note, `${left}${right}${tone}`).not.toMatch(/\b(in the middle|on the left|on the right|bottom|top)\b/i);
    if (left && right) expect(note).toContain('between “Teams” and “Owns”');
    else if (left || right) expect(note).toContain(`beside “${left ? 'Teams' : 'Owns'}”`);
    for (const g of new Set(sc.nodes.map((x) => x.glyph ?? stateGlyph(x.state)).filter(Boolean))) expect(note, `${g} explained`).toContain(`${g} `);
  }
});
