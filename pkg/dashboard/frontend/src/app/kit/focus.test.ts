// The focus diagram draws what drawFocus draws for the same spec and width (focus.fixtures.json). Both sides measure text with the same stand-in, a width
// proportional to the font size, so the label fitting and wrapping compare exactly; ids are numbered per page and
// compared as one placeholder.
import { describe, it, expect, afterEach, beforeAll } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import fixtures from './focus.fixtures.json' with { type: 'json' };
import Focus, { type FocusSpec } from './Focus.svelte';
import { measure } from './focus.ts';
import { canonAll } from './canon.ts';

const fx = fixtures as Record<string, { hash: string; width: number; spec: FocusSpec; html: string }>;
const ids = (s: string) => s.replace(/\bf\d+\b/g, 'fX');
const parse = (html: string) => { const t = document.createElement('template'); t.innerHTML = html; return t.content; };

// RECORD=1 writes what this build draws back into focus.fixtures.json (a deliberate change of the drawing), then fails
if (typeof process !== 'undefined' && process.env.RECORD === '1') describe('record', () => it('writes the fixtures', async () => {
  const { writeFileSync } = await import('node:fs');
  measure.width = (t: string, font: string) => t.length * parseFloat(/(\d+(?:\.\d+)?)px/.exec(font)![1]) * 0.6;
  const out: typeof fx = {};
  for (const [id, c] of Object.entries(fx)) { history.replaceState(null, '', c.hash); const host = document.createElement('div'); document.body.append(host);
    const a = mount(Focus, { target: host, props: { spec: c.spec, width: c.width } }); flushSync(); out[id] = { ...c, html: host.innerHTML.replace(/<!---->/g, '') }; unmount(a); document.body.innerHTML = ''; }
  writeFileSync(process.cwd() + '/src/app/kit/focus.fixtures.json', JSON.stringify(out, null, 1) + '\n');
  throw new Error('recorded: run again without RECORD');
}));

describe('Focus renders the recorded focus diagram', () => {
  beforeAll(() => { measure.width = (t: string, font: string) => t.length * parseFloat(/(\d+(?:\.\d+)?)px/.exec(font)![1]) * 0.6; });
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  for (const [id, c] of Object.entries(fx)) {
    it(id, () => {
      history.replaceState(null, '', c.hash);
      const host = document.createElement('div');
      document.body.append(host);
      app = mount(Focus, { target: host, props: { spec: c.spec, width: c.width } });
      flushSync();
      const got = ids(canonAll(host)), want = ids(canonAll(parse(c.html)));
      let i = 0; while (i < want.length && got[i] === want[i]) i++;
      expect(got.slice(Math.max(0, i - 80), i + 160)).toBe(want.slice(Math.max(0, i - 80), i + 160));
    });
  }

  // a side longer than seven never caps silently and never sends the reader to a table: "+N more" opens the rest in the
  // drawing's own panel (#600 M15r)
  it('opens the nodes past the sixth in the drawing\'s panel from its +N more node', () => {
    history.replaceState(null, '', '#/offerings/postgresql');
    const host = document.createElement('div');
    document.body.append(host);
    const left = Array.from({ length: 9 }, (_, i) => ({ label: `svc-${i}`, href: `#/services/svc-${i}`, edge: { label: 'requests' } }));
    app = mount(Focus, { target: host, props: { spec: { center: { label: 'postgresql' }, left, lt: 'Requested by' }, width: 1200 } });
    flushSync();
    const more = host.querySelector<SVGGElement>('[data-more="l"]')!;
    expect(more.textContent).toContain('More items');
    expect(more.textContent, 'the drawing counts nothing').not.toMatch(/\d/);
    expect(host.textContent).not.toMatch(/table view/);
    expect(host.querySelector('.fpanel')).toBeNull();
    more.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    flushSync();
    expect([...host.querySelectorAll('.fpanel li a')].map((a) => a.getAttribute('href'))).toEqual(['#/services/svc-6', '#/services/svc-7', '#/services/svc-8']);
    expect(more.getAttribute('aria-expanded')).toBe('true');
  });

  // a browser draws only SVG-namespaced shapes: an <a> node or a <rect> created as HTML is invisible
  it('creates every node, link and shape in the SVG namespace', () => {
    const c = Object.values(fx)[0];
    history.replaceState(null, '', c.hash);
    const host = document.createElement('div');
    document.body.append(host);
    app = mount(Focus, { target: host, props: { spec: { center: { label: 'a' }, left: [{ label: 'b', href: '#/x', edge: { label: 'calls', href: '#/y' } }], right: [{ label: 'c' }] }, width: 900 } });
    flushSync();
    const html = [...host.querySelectorAll('svg *')].filter((e) => e.namespaceURI !== 'http://www.w3.org/2000/svg').map((e) => e.tagName);
    expect(host.querySelectorAll('svg a').length).toBeGreaterThan(0);
    expect(html).toEqual([]);
  });
});

describe('Focus problem marks', () => {
  // a node that zooms (drill) with no drill key of its own: its mark is not a second, dead way in
  it('marks a drill node clickable only when it carries a drill key', () => {
    const host = document.createElement('div'); document.body.append(host);
    const right = [{ label: 'a', tone: 'err', drill: 'finding' }, { label: 'b', tone: 'err', drill: 'finding', pk: 'checks:b:runtime' }];
    const app = mount(Focus, { target: host, props: { spec: { center: { label: 'c', tone: 'err' }, right }, width: 900 } });
    flushSync();
    const gp = [...host.querySelectorAll('.fn-g')].map((g) => g.classList.contains('fn-gp'));
    expect(gp).toEqual([false, true]);
    unmount(app); host.remove();
  });

  // the drill's failing findings: their mark is a way in to Why?, the drill step the node itself opens
  it('a marked drill node draws a problem mark that zooms to its step', () => {
    history.replaceState(null, '', '#/?drill=checks:b:runtime&dp=fleet,svc');
    const host = document.createElement('div'); document.body.append(host);
    const app = mount(Focus, { target: host, props: { spec: { center: { label: 'c', tone: 'err' }, right: [{ label: 'a', tone: 'err', drill: 'finding', mark: true }] }, dp: ['fleet', 'svc'], width: 900 } });
    flushSync();
    const g = host.querySelector<SVGGElement>('.fn-g')!;
    expect(g.classList.contains('fn-gp') && g.getAttribute('role')).toBe('button');
    g.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    expect(location.hash).toContain('dp=fleet%2Csvc%2Cfinding');
    unmount(app); host.remove();
  });
});

// A long code or name wraps only where a word ends (a space, or a dash, underscore, slash, dot or colon inside a name);
// one with no such place stays on one line with an ellipsis, its whole text in the node's title (cold test minor 2).
describe('wrapping a label', () => {
  beforeAll(() => { measure.width = (t: string) => t.length * 7; });
  it('never breaks a word in the middle', async () => {
    const { wrapAll, wrapAt } = await import('./focus.ts');
    expect(wrapAll('DEPENDENCY_RANGE_UNSATISFIED', 140, 6.2)).toEqual(['DEPENDENCY_RANGE_', 'UNSATISFIED']);
    expect(wrapAt('payments-webhooks', 112, 7.4)).toEqual(['payments-', 'webhooks']);
    expect(wrapAll('ABCDEFGHIJKLMNOPQRSTUVWXYZ', 70, 6.2)).toEqual(['ABCDEFGHI…']);
    expect(wrapAt('ABCDEFGHIJKLMNOPQRSTUVWXYZ', 70, 7.4)).toEqual(['ABCDEFGHI…']);
    expect(wrapAll('a declared dependency is unresolved', 140, 6.2)).toEqual(['a declared', 'dependency is', 'unresolved']);
  });
  // audit r3 W31 (RC39): a version is one token: "fraud-service: ^1.0.0" never reads "^1.0." over "0"
  it('never breaks a version', async () => {
    const { wrapAt, wrapAll } = await import('./focus.ts');
    for (const [t, px] of [['fraud-service: ^1.0.0', 140], ['orders-service: ^1.2.0', 120], ['▲ sms-gateway 2.0.0', 120], ['jsonkit 1.9.0-preview.ab12', 130]] as const) {
      for (const ls of [wrapAt(t, px, 7.4), wrapAll(t, px, 7.4)]) for (let i = 1; i < ls.length; i++) expect(`${ls[i - 1]}|${ls[i]}`, t).not.toMatch(/\d[.-]?\s?\|\s?[.\d]/);
    }
  });
  // a word with no place to break wraps to one line, which two-line wrapping keeps (a live target's long name crashed it)
  it('keeps a one-line wrap of a word with no break in two-line wrapping', async () => {
    const { wrap2 } = await import('./focus.ts');
    expect(wrap2('ABCDEFGHIJKLMNOPQRSTUVWXYZ', 70, 7.4)).toEqual(['ABCDEFGHI…']);
  });
});

// R13-21 (RC40): the number a side's heading counts equals the nodes drawn plus the '+N more' (a CVE plate said
// "3 consumers" over two names)
const drawn = (spec: FocusSpec) => { const t = document.createElement('div'); document.body.append(t); const a = mount(Focus, { target: t, props: { spec, width: 900 } }); flushSync(); const h = t.innerHTML; unmount(a); t.remove(); return h; };
it('ends a side on +N more when its heading counts more than it draws', () => {
  expect(drawn({ center: { label: 'jsonkit' }, rt: 'Who depends on them (3 consumers)', rtFig: { total: 3 }, right: [{ label: 'payments-router' }, { label: 'payouts-service' }] })).toContain('More items');
  expect(drawn({ center: { label: 'x' }, rtFig: { total: 2 }, right: [{ label: 'a' }, { label: 'b' }] })).not.toContain('more');
});
