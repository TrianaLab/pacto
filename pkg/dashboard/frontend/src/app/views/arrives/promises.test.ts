// R8-36: a Build link that promises code ("Advanced: all blocks, code") lands on a page whose header has the Code button.
// The class: every link on a Build page whose words name code opens a Build page that passes code= to its PageHeader.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const PAGE: Record<string, string> = { '#/build/advanced': 'BuildAdvanced', '#/build/path': 'BuildPath', '#/build/catalog': 'BuildCatalog', '#/build/registry': 'ViewRegistry' };
describe('a link that promises code opens a page with Code (R8-36)', () => {
  it('every Build link whose words name code', () => {
    const links = readdirSync(__dirname).filter((f) => f.endsWith('.svelte')).flatMap((f) => [...readFileSync(join(__dirname, f), 'utf8').matchAll(/<a [^>]*href="(#\/build\/[a-z]+)[^"]*"[^>]*>([^<]*)<\/a>/g)].filter((m) => /\bcode\b/i.test(m[2])).map((m) => m[1]));
    expect(links.length, 'the scan finds the promise').toBeGreaterThan(0);
    for (const h of links) expect(readFileSync(join(__dirname, `${PAGE[h]}.svelte`), 'utf8'), h).toMatch(/<PageHeader [^>]*\bcode=\{/);
  });
});
