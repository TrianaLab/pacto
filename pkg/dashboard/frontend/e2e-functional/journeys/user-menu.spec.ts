// The User menu reads at a glance (maintainer finding 2026-12-24): each person's role line ran into the next person's name
// once the menu was capped to a laptop's window height. On a laptop and a phone the person opens the menu, finds one
// labelled section per job, no row whose text leaves its box or runs into another row, switches person and the theme.
// popover-layout.mjs holds the same geometry for every menu, dropdown and popover on every route.
import type { Page } from '@playwright/test';
import { test, expect, open } from './lib';

// rows(page): each menu row's box and the box of its text, in viewport pixels
const rows = (page: Page) => page.locator('#user-menu [role=menuitem]').evaluateAll((L) => L.map((x) => {
  const r = x.getBoundingClientRect(); const rg = document.createRange(); rg.selectNodeContents(x);
  // a line cut by an ellipsis reaches only as far as the box that cuts it
  const cut = [...x.querySelectorAll('.m-sub')].map((s) => s.getBoundingClientRect());
  const rs = [...rg.getClientRects()].filter((q) => q.width > 1).map((q) => { const c = cut.find((s) => q.top >= s.top - 1 && q.bottom <= s.bottom + 1); return { t: q.top, b: q.bottom, r: c ? Math.min(q.right, c.right) : q.right }; });
  return { name: (x.textContent ?? '').trim().slice(0, 20), t: r.top, b: r.bottom, r: r.right, tt: Math.min(...rs.map((q) => q.t)), tb: Math.max(...rs.map((q) => q.b)), tr: Math.max(...rs.map((q) => q.r)) };
}));

for (const [w, h] of [[1440, 720], [390, 844]] as const) {
  test(`[UC-AGENT] edge: the User menu at ${w} wide keeps every row's text in its row, one labelled section per job, and switches person and theme`, async ({ page }) => {
    test.skip(!!process.env.BASE_URL, 'a live install signs people in through its identity provider, not a person list');
    await page.setViewportSize({ width: w, height: h });
    await page.addInitScript(() => { if (!sessionStorage.getItem('theme-set')) { localStorage.setItem('pacto-theme', 'light'); sessionStorage.setItem('theme-set', '1'); } });
    await open(page, '#/');
    await page.locator('#user-btn').click();
    const menu = page.locator('#user-menu');
    await expect(menu.locator('[data-person]').first()).toBeVisible();
    await expect(menu.locator('.m-sec > .m-h')).toHaveText(['Your profile', 'Switch person', 'Theme', 'Pacto mode']);
    const box = (await menu.boundingBox())!;
    expect(box.x, 'the menu stays inside the window').toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(w);
    const R = await rows(page);
    for (const r of R) expect([r.name, r.tt >= r.t - 1, r.tb <= r.b + 1, r.tr <= r.r + 1], `${r.name}: its text stays inside its row`).toEqual([r.name, true, true, true]);
    for (let i = 1; i < R.length; i++) expect(R[i].tt, `${R[i].name} starts below ${R[i - 1].name}'s text`).toBeGreaterThanOrEqual(R[i - 1].tb - 1);
    // each person's role is one line, whole in the row's title
    const sam = menu.locator('[data-person="sam"]');
    const role = (await sam.getAttribute('title')) ?? '';
    expect(role.length).toBeGreaterThan(0);
    await expect(sam.locator('.um-role')).toHaveText(role);
    // switch person: the menu closes, the tab acts as Sam and the menu marks him
    await sam.click();
    await expect.poll(() => page.evaluate(() => (window as unknown as { __pactoAs?: string }).__pactoAs)).toBe('sam');
    await expect(menu).toHaveCount(0);
    await page.locator('#user-btn').click();
    await expect(menu.locator('[data-person][aria-current="true"]')).toHaveAttribute('data-person', 'sam');
    // the theme: one click, and the next open offers the way back
    await menu.locator('#theme').click();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await page.keyboard.press('Escape');
    await page.locator('#user-btn').click();
    await expect(page.locator('#theme')).toHaveText('Switch to light theme');
    for (const r of await rows(page)) expect([r.name, r.tb <= r.b + 1], `${r.name}: its text stays inside its row in the dark theme`).toEqual([r.name, true]);
  });
}
