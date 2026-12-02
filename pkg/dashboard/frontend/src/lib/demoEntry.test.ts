/**
 * Public "Live demo" entry points. The docs landing button and the demo page open the
 * demo story at a bare /demo/ (its opening screen, plan #640); the demo page also offers
 * the dashboard without the story at /demo/#/fleet. The README's links name fleet facts,
 * so they keep the Fleet entry. Paths resolve from this file, so the check is
 * cwd-independent.
 */
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, resolve } from 'node:path';

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../../../../..');
const read = (rel: string) => readFileSync(resolve(repoRoot, rel), 'utf8');

describe('public Live demo links', () => {
  it('the docs landing button opens the story', () => {
    const txt = read('overrides/home.html');
    expect(txt).toMatch(/href="\{\{ 'demo\/' \| url \}\}" class="md-button md-button--primary">Try the live demo</);
  });

  it('the demo page starts the story first and offers the dashboard without it', () => {
    const links = [...read('docs/examples/dashboard-demo.md').matchAll(/href="([^"]*demo\/[^"]*)"/g)].map((m) => m[1]);
    expect(links).toEqual(['../../demo/', '../../demo/#/fleet']);
  });

  it('README.md links the demo to its Fleet entry', () => {
    const txt = read('README.md');
    expect(txt).toMatch(/demo\/#\/fleet/);
    expect(txt).not.toMatch(/latest\/demo\/\)/);
  });
});
