/**
 * Entry-point guard: the public "Live Demo" CTAs launch the WASM demo at Home (/demo/#/), the dashboard's canonical
 * entry. Paths resolve from this file's location, so the check is cwd-independent.
 */
import { describe, it, expect, vi, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, resolve } from 'node:path';

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../../../../..');

describe('public Live Demo links open Home', () => {
  for (const rel of ['README.md', 'docs/examples/dashboard-demo.md']) {
    it(`${rel} links the demo to /demo/#/ (Home)`, () => {
      const txt = readFileSync(resolve(repoRoot, rel), 'utf8');
      expect(txt).toMatch(/demo\/#\/[)"]/);
      // the superseded #/fleet entry is gone from the CTAs
      expect(txt).not.toMatch(/demo\/#\/fleet/);
    });
  }
});

// The dashboard opens Home on the reader's team, as the approved mockup does: boot.js leaves every address as it is (the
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
