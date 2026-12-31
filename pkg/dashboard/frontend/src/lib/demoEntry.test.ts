/**
 * Public "Live demo" entry points. The docs landing button, the README and the demo page open the
 * demo story at /demo/?story (its opening screen); a bare /demo/ opens the dashboard itself, signed in
 * (cold test C9), and the demo page also offers it at /demo/#/ (Home). Paths resolve from this file's
 * location, so the check is cwd-independent.
 */
import { describe, it, expect, vi, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, resolve } from 'node:path';

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../../../../..');
const read = (rel: string) => readFileSync(resolve(repoRoot, rel), 'utf8');

describe('public Live demo links open the story', () => {
  it('the docs landing button opens the story', () => {
    expect(read('overrides/home.html')).toMatch(/href="\{\{ 'demo\/' \| url \}\}\?story" class="md-button md-button--primary">Try the live demo</);
  });

  it('the README links the demo to its opening screen', () => {
    expect(read('README.md')).toMatch(/\[Live demo\]\(https:\/\/pacto\.run\/latest\/demo\/\?story\)/);
  });

  it('the demo page starts the story first and offers the dashboard without it', () => {
    const links = [...read('docs/examples/dashboard-demo.md').matchAll(/href="([^"]*demo\/[^"]*)"/g)].map((m) => m[1]);
    expect(links).toEqual(['../../demo/?story', '../../demo/#/']);
    // the superseded #/fleet entry is gone
    expect(read('docs/examples/dashboard-demo.md')).not.toMatch(/demo\/#\/fleet/);
  });
});

// The dashboard opens Home on the reader's team: boot.js leaves every address as it is (the
// app lands a bare one on #/), so Showing starts on alice's team and moves to everything from the picker.
describe('demo boot.js keeps the address', () => {
  const boot = readFileSync(resolve(repoRoot, 'examples/demo/boot.js'), 'utf8');
  const realFetch = window.fetch;

  afterEach(() => {
    vi.unstubAllGlobals();
    window.fetch = realFetch;
  });

  function run(address: string): string {
    window.history.replaceState(null, '', address);
    vi.stubGlobal('Worker', class { postMessage() {} });
    (0, eval)(boot);
    return window.location.search + window.location.hash;
  }

  // a signed-in visitor at a bare address lands on the dashboard; ?story, ?frame or a story this tab runs opens the story
  it('opens the story only when the address or this tab asks for it (cold test C9)', () => {
    const mode = (address: string) => { run(address); return (window as unknown as { __pactoStoryMode?: boolean }).__pactoStoryMode; };
    sessionStorage.removeItem('pacto-demo-story');
    expect([mode('/demo/index.html'), mode('/demo/index.html?story'), mode('/demo/index.html?story=preview'), mode('/demo/index.html?frame=fix'), mode('/demo/index.html#/')]).toEqual([false, true, true, true, false]);
    sessionStorage.setItem('pacto-demo-story', '{"frame":"fix"}');
    expect(mode('/demo/index.html')).toBe(true);
    sessionStorage.removeItem('pacto-demo-story');
  });

  for (const [address, want] of [
    ['/demo/index.html#/', '#/'],
    ['/demo/index.html', ''],
    ['/demo/index.html#/?show=team', '#/?show=team'],
    ['/demo/index.html#/services/x', '#/services/x'],
    ['/demo/index.html?live=0#/', '?live=0#/'],
  ]) {
    it(`${address} -> ${want}`, () => {
      expect(run(address)).toBe(want);
    });
  }
});

// cold test 12 M4: the demo's clock starts at the seed's instant the first time this browser opens it and only moves
// forward after that, across reloads, so a time once shown never reads earlier after a reload. The story starts over.
describe('demo boot.js runs one clock that moves forward across reloads', () => {
  const boot = readFileSync(resolve(repoRoot, 'examples/demo/boot.js'), 'utf8');
  const EPOCH = Date.parse(/var EPOCH = Date\.parse\("([^"]+)"\)/.exec(boot)![1]);
  const D0 = window.Date;
  afterEach(() => { window.Date = D0; vi.unstubAllGlobals(); localStorage.removeItem('pacto.demo.writes'); sessionStorage.clear(); });
  const load = (address = '/demo/index.html#/') => { window.Date = D0; window.history.replaceState(null, '', address); vi.stubGlobal('Worker', class { postMessage() {} }); (0, eval)(boot); return Date.now(); };

  it('starts at the instant on a first visit and runs on from the first visit after a reload', () => {
    localStorage.removeItem('pacto.demo.writes');
    expect(Math.abs(load() - EPOCH)).toBeLessThan(1000);
    // an hour later, in real time, the same browser reloads: its clock reads an hour past the instant, never the instant again
    localStorage.setItem('pacto.demo.writes', JSON.stringify({ build: '', start: EPOCH, real: D0.now() - 36e5, writes: [] }));
    expect(Math.abs(load() - (EPOCH + 36e5))).toBeLessThan(1000);
    expect(Math.abs(load() - (EPOCH + 36e5))).toBeLessThan(1000);
  });

  it('starts the story at the instant, whatever this browser saw before', () => {
    localStorage.setItem('pacto.demo.writes', JSON.stringify({ build: '', start: EPOCH, real: D0.now() - 36e5, writes: [] }));
    expect(Math.abs(load('/demo/index.html?story') - EPOCH)).toBeLessThan(1000);
  });
});

// A reload of the browser demo, or a new tab of the same browser, keeps the work published there (cold test 1 C8, cold
// test 3 B1): boot.js keeps each write the engine took and replays it into the new engine before the page reads.
describe('demo boot.js keeps the tab\'s published work across a reload', () => {
  const boot = readFileSync(resolve(repoRoot, 'examples/demo/boot.js'), 'utf8');
  const realFetch = window.fetch;
  type Msg = { id: number; op: string; args: unknown[] };
  let seen: Msg[] = [];
  let worker: { onmessage?: (e: { data: unknown }) => void; postMessage: (m: Msg) => void } | undefined;
  class FakeWorker {
    onmessage?: (e: { data: unknown }) => void;
    constructor() { worker = this; }
    postMessage(m: Msg) {
      seen.push(m);
      const result = m.op === 'serve' ? { status: (m.args[1] as string).includes('refused') ? 409 : 200, body: '{}', contentType: 'application/json' } : '';
      queueMicrotask(() => this.onmessage?.({ data: { id: m.id, result } }));
    }
  }
  const start = async () => {
    window.history.replaceState(null, '', '/demo/index.html#/');
    vi.stubGlobal('Worker', FakeWorker);
    (0, eval)(boot);
    worker!.onmessage!({ data: { type: 'ready', persona: true } });
    await (window as unknown as { __pactoReady: Promise<unknown> }).__pactoReady;
  };
  afterEach(() => { vi.unstubAllGlobals(); window.fetch = realFetch; });

  it('keeps each write the engine took, never a read, in this browser, and replays them in order, each as its person, before the page reads', async () => {
    localStorage.removeItem('pacto.demo.writes'); sessionStorage.clear(); seen = [];
    await start();
    expect((window as unknown as { __pactoKeepsWrites?: string }).__pactoKeepsWrites, 'the dashboard says where it keeps them').toBe('This demo keeps your changes in this browser.');
    await fetch('/api/block/publish', { method: 'POST', body: '{"n":1}' });
    await fetch('/api/block/plan', { method: 'POST', body: '{"n":2}' });
    await fetch('/api/block/refused', { method: 'POST', body: '{"n":3}' });
    await fetch('/api/fleet/entities?kinds=service');
    (window as unknown as { __pactoAs: string }).__pactoAs = 'pat';
    await fetch('/api/block/publish/set', { method: 'POST', body: '{"n":4}' });
    const kept = JSON.parse(localStorage.getItem('pacto.demo.writes')!) as { build: string; writes: { path: string; as: string }[] };
    expect(kept.writes.map((w) => `${w.as} ${w.path}`)).toEqual(['alice /api/block/publish', 'pat /api/block/publish/set']);
    // a reload, or a new tab of the same browser (cold test 3 B1): a new engine, a new session, the same browser
    sessionStorage.clear(); seen = [];
    await start();
    expect(seen.map((m) => (m.op === 'serve' ? `serve ${m.args[0]} ${m.args[1]} ${m.args[2]}` : `${m.op} ${m.args[0]}`))).toEqual([
      // the promoter steps at once while the writes replay, so an approval finds the promote a publish held
      'persona alice', 'replaying true', 'serve POST /api/block/publish {"n":1}', 'persona pat', 'serve POST /api/block/publish/set {"n":4}', 'persona alice', 'replaying false',
    ]);
    // cold test 12 C14: a write whose body the dashboard's Request carries (sentBody) is kept the moment it is sent, before
    // any answer, so a tab closed right after an Undo window ends still replays it
    const r = Object.assign(new Request('http://x.local/api/block/preview/discard', { method: 'POST', body: '{"n":5}' }), { sentBody: '{"n":5}' });
    const sent = fetch(r);
    const now = JSON.parse(localStorage.getItem('pacto.demo.writes')!) as { writes: { path: string; body: string }[] };
    expect(now.writes.at(-1), 'kept as it is sent').toMatchObject({ path: '/api/block/preview/discard', body: '{"n":5}' });
    await sent;
    expect((JSON.parse(localStorage.getItem('pacto.demo.writes')!) as { writes: unknown[] }).writes.length, 'settled once, never kept twice').toBe(now.writes.length);
    // a rebuilt demo (another build) replays none of what an earlier one kept
    localStorage.setItem('pacto.demo.writes', JSON.stringify({ ...kept, build: '?v=an-earlier-build' }));
    seen = [];
    await start();
    expect(seen.map((m) => `${m.op} ${m.args[0]}`)).toEqual(['persona alice']);
    localStorage.removeItem('pacto.demo.writes');
  });

  // the path-graph walker resets a page softly only while it made no write (e2e-functional/paths-lib.mjs): it asks boot.js
  // __pactoIsWrite, so a read sent as a POST (POST /api/field-check, which every form runs) never counts as a write.
  // Every POST the typed client sends is a write to that rule exactly when boot.js keeps it for the replay
  it('says a route is a write exactly when it keeps it, for every POST the typed client sends', async () => {
    localStorage.removeItem('pacto.demo.writes'); sessionStorage.clear(); seen = [];
    await start();
    const isWrite = (window as unknown as { __pactoIsWrite: (m: string, p: string) => boolean }).__pactoIsWrite;
    const routes = [...new Set([...readFileSync(resolve(repoRoot, 'pkg/dashboard/frontend/src/lib/api.ts'), 'utf8').matchAll(/client\.POST\('([^']+)'/g)].map((m) => m[1].replace(/\{[^}]+\}/g, 'x')))];
    expect(routes.length, 'the typed client sends POSTs').toBeGreaterThan(20);
    for (const r of routes) {
      const before = (JSON.parse(localStorage.getItem('pacto.demo.writes') || '{"writes":[]}') as { writes: unknown[] }).writes.length;
      await fetch(r, { method: 'POST', body: '{}' });
      const kept = (JSON.parse(localStorage.getItem('pacto.demo.writes') || '{"writes":[]}') as { writes: unknown[] }).writes.length > before;
      expect(isWrite('POST', r + '?a=1'), r).toBe(kept);
      expect(isWrite('GET', r), `${r} read`).toBe(false);
    }
    expect(isWrite('POST', '/api/field-check')).toBe(false);
    localStorage.removeItem('pacto.demo.writes');
  });

  // cold test 12 M4 (round 11 C9): the clock starts at the epoch when this browser first opens the build and keeps running
  // across reloads, so a reload never reads earlier than a write it replays
  it('resumes the demo clock across a reload, from the real time this browser first opened the build', async () => {
    const RealDate = window.Date, EPOCH = RealDate.parse('2026-11-09T12:00:00Z');
    try {
      localStorage.removeItem('pacto.demo.writes'); sessionStorage.clear();
      await start();
      expect(Math.abs(Date.now() - EPOCH), 'a first open starts at the epoch').toBeLessThan(5000);
      await fetch('/api/block/publish', { method: 'POST', body: '{"n":1}' });
      const kept = JSON.parse(localStorage.getItem('pacto.demo.writes')!) as { real: number };
      expect(Math.abs(kept.real - RealDate.now()), 'the real time of the first open is kept').toBeLessThan(5000);
      // an hour later, a reload: the clock reads an hour past the epoch
      localStorage.setItem('pacto.demo.writes', JSON.stringify({ ...kept, real: RealDate.now() - 3_600_000 }));
      window.Date = RealDate; sessionStorage.clear();
      await start();
      expect(Math.abs(Date.now() - (EPOCH + 3_600_000))).toBeLessThan(5000);
      // a kept time from the future (a clock moved back) is never trusted
      localStorage.setItem('pacto.demo.writes', JSON.stringify({ ...kept, real: RealDate.now() + 3_600_000 }));
      window.Date = RealDate;
      await start();
      expect(Math.abs(Date.now() - EPOCH)).toBeLessThan(5000);
    } finally { window.Date = RealDate; localStorage.removeItem('pacto.demo.writes'); }
  });
});
