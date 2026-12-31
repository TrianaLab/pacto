// theme-repaint: a theme switch repaints every drawing without a reload (maintainer 2026-12-20; src/lib/theme.ts). On each
// drawing route of theme-paints.mjs the user menu's Switch theme turns the page dark and back, and every drawing must then
// paint with the new theme's --c-* tokens and none of the old one's: canvas pixels and the computed fill and stroke of SVG shapes.
// Usage: node theme-repaint.mjs
import { pageKit } from './kit.mjs';
import { ROUTES, paints } from './theme-paints.mjs';

const { open, ok, done } = await pageKit();
const p = await open(1440, 900, 'light');
for (const [hash, sel, what] of ROUTES) {
  await p.go(hash);
  const poll = async (was, want) => { let s; for (let i = 0; i < 20; i++) { s = await p.evaluate(paints, { sel, was }); if (want(s)) break; await p.waitForTimeout(500); } return s; };
  let s = await poll('dark', (x) => x.newHits > 0);
  ok(s.newHits > 0, `${hash}: ${what} draws in the light theme (${s.n} drawings)`);
  for (const [to, from] of [['dark', 'light'], ['light', 'dark']]) {
    await p.locator('#user-btn').click(); await p.locator('#theme').click(); await p.keyboard.press('Escape');
    s = await poll(from, (x) => x.n > 0 && !x.oldHits && x.newHits > 0);
    ok(s.n > 0 && !s.oldHits && s.newHits > 0, `${hash}: ${what} repaints in the ${to} theme without a reload (stale ${s.oldHits}, fresh ${s.newHits})`);
  }
}
await done('theme-repaint');
