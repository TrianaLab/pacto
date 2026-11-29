import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// One Pacto mark everywhere: the two chevrons around a dot, <.>. The dashboard's top bar,
// its sign-in screen, its favicon and the docs logos draw the same three shapes, so a
// redesign that changes the mark changes it in all of them or in none.
const root = join(process.cwd(), '..', '..', '..');
const FILES = [
  'pkg/dashboard/frontend/src/components/Topbar.svelte',
  'pkg/dashboard/frontend/src/components/SignInScreen.svelte',
  'pkg/dashboard/frontend/index.html',
  'docs/assets/images/logo.svg',
  'docs/assets/images/logo-dark.svg',
  'docs/favicon.svg',
];

// The mark's shapes with any `L` and spacing normalized away.
const shapes = (src: string) => [...src.matchAll(/d=['"]([^'"]+)['"]|r=['"]([\d.]+)['"]/g)]
  .map((m) => (m[1] ?? `r${m[2]}`).replace(/L/g, '').replace(/\s+/g, ' ').trim());

describe('the Pacto brand mark', () => {
  it.each(FILES)('%s draws <.>', (f) => {
    const got = shapes(readFileSync(join(root, f), 'utf8'));
    expect(got).toEqual(expect.arrayContaining(['M10 6 5 12 10 18', 'M14 6 19 12 14 18', 'r1.9']));
  });
});
