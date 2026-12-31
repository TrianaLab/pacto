// The story chrome is demo-only (plan #640, Decision 1): the committed dashboard
// bundle must never carry it, so a real deployment cannot show it even by mistake.
import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const SENTINEL = 'pacto-story-root';
const SRC = join(process.cwd(), 'src');
const ASSETS = join(process.cwd(), '..', 'ui', 'assets');

function walk(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? (e.name === 'generated' ? [] : walk(join(dir, e.name))) : /\.(ts|js|svelte)$/.test(e.name) ? [join(dir, e.name)] : []);
}

describe('story guard', () => {
  it('the story entry carries the sentinel, so the check below is not vacuous', () => {
    expect(readFileSync(join(SRC, 'story', 'main.ts'), 'utf8')).toContain(SENTINEL);
  });

  it('no committed dashboard asset contains the story', () => {
    const js = readdirSync(ASSETS).filter((f) => f.endsWith('.js'));
    expect(js.length).toBeGreaterThan(0);
    expect(js.filter((f) => readFileSync(join(ASSETS, f), 'utf8').includes(SENTINEL))).toEqual([]);
  }, 60_000);

  // the dashboard's own source never names the story's root either (kit/modal.ts once spared it by its id, and the
  // committed bundle carried the sentinel): what the story needs from the dashboard it asks by a generic mark
  it('nothing outside src/story names its root', () => {
    const offenders = walk(SRC)
      .filter((f) => !relative(SRC, f).startsWith('story/') && !/\.test\.ts$/.test(f))
      .filter((f) => readFileSync(f, 'utf8').includes(SENTINEL));
    expect(offenders.map((f) => relative(SRC, f))).toEqual([]);
  }, 60_000);

  it('nothing outside src/story imports it', () => {
    const offenders = walk(SRC)
      .filter((f) => !relative(SRC, f).startsWith('story/'))
      .filter((f) => /from\s+['"][^'"]*\/story\/|import\(['"][^'"]*\/story\//.test(readFileSync(f, 'utf8')));
    expect(offenders.map((f) => relative(SRC, f))).toEqual([]);
  }, 60_000);
});
