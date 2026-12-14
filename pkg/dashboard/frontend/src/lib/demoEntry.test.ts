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
