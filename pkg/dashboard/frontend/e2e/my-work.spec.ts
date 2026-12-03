import { test, expect, type Page } from '@playwright/test';
import { pickOption } from './listbox';
import { appReady } from './ready';
import { installMyWorkFixture } from './myWorkFixture';

// Home showing a team (#600 P15, amendment 26g) against the built WASM demo: what needs
// the team first beside the map narrowed to it, the Showing filter changing the map, a
// decision approved through the confirm dialog and the all clear of a team that owns
// nothing broken. Nobody signs in to the demo, so the team comes from the URL filter.
const T = 30_000;
const TEAM = 'team:payments-team';

/** Opens Home showing one team, as a reader with no sign-in does. */
async function asTeam(page: Page, team: string, held = true, complete = false) {
  await page.addInitScript((t) => {
    (window as unknown as { __mwTeam?: string }).__mwTeam = t.replace(/^team:/, '');
    // Every map read, so a test can say which scope it asked for.
    const w = window as unknown as { __maps?: string[]; __pactoServe?: unknown };
    w.__maps = [];
    const prev = Object.getOwnPropertyDescriptor(window, '__pactoServe');
    let real: ((m: string, p: string, b: string | null, h?: unknown) => Promise<unknown>) | null = null;
    Object.defineProperty(window, '__pactoServe', {
      configurable: true,
      get() {
        const inner = (prev?.get ? prev.get.call(window) : real) as typeof real;
        return inner ? (m: string, p: string, b: string | null, h?: unknown) => { if (p.startsWith('/api/fleet/map?') || p === '/api/fleet/map') w.__maps!.push(p); return inner(m, p, b, h); } : undefined;
      },
      set(v) { if (prev?.set) prev.set.call(window, v); else real = v; },
    });
  }, team);
  await page.addInitScript(([h, c]) => { Object.assign(window, { __mwHeld: h, __mwComplete: c }); }, [held, complete]);
  if (held || complete) await page.addInitScript(installMyWorkFixture);
  await appReady(page, `/#/fleet?showing=${encodeURIComponent(team)}`);
}

test.describe('Home showing a team', () => {
  test.beforeEach(async ({ page }) => { await page.setViewportSize({ width: 1440, height: 900 }); });

  test('lands on what needs you, and its first item opens its page', async ({ page }) => {
    await asTeam(page, TEAM);
    await expect(page.getByTestId('mywork-answer')).toContainText('needs attention:', { timeout: T });
    await expect(page.getByTestId('waiting-for-you')).toBeVisible();
    await expect(page.getByTestId('scope-switch')).toHaveCount(0);
    const queue = page.getByTestId('mywork-queue');
    await expect(queue.getByText('Most important')).toBeVisible();
    const first = queue.getByTestId('mywork-item').first();
    const href = (await first.getAttribute('href'))!;
    await first.click();
    await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`));
  });

  test('the Showing filter changes the map and the page, and keeps it in the URL', async ({ page }) => {
    await asTeam(page, TEAM);
    await expect(page.getByTestId('mywork-map')).toBeVisible({ timeout: T });
    await expect.poll(() => page.evaluate(() => (window as unknown as { __maps: string[] }).__maps.some((p) => p.includes('scope=teams'))), { timeout: T }).toBe(true);
    // Emptying the filter goes back to the role default: everything for a reader with no team.
    await pickOption(page.getByTestId('showing-chip').getByRole('combobox', { name: 'Showing:', exact: true }), '');
    await expect(page).toHaveURL(/#\/fleet$/, { timeout: T });
    // The role default for a reader with no team is what needs attention across the
    // fleet under Waiting for you (#600 P37b); Showing: Everything leads with the platform.
    await expect(page.getByTestId('mywork-answer')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('waiting-for-you')).toBeVisible();
    await expect.poll(() => page.evaluate(() => (window as unknown as { __maps: string[] }).__maps.some((p) => !p.includes('scope='))), { timeout: T }).toBe(true);
  });

  test('a decision is approved through the confirm dialog, with ten seconds to undo', async ({ page }) => {
    await asTeam(page, TEAM);
    const decide = page.getByTestId('mywork-decide');
    await expect(decide).toContainText('payments-service', { timeout: T });
    await decide.getByTestId('mywork-approve').first().click();
    const dialog = page.getByTestId('confirm-action');
    await expect(dialog).toBeVisible();
    await expect(dialog).toContainText('It reaches 2 consumers: api-gateway, orders-service.');
    await dialog.getByTestId('confirm-go').click();
    await expect(dialog.getByTestId('confirm-hold')).toContainText('Sending in');
    await expect(dialog.getByTestId('confirm-receipt')).toContainText('cannot undo', { timeout: 20_000 });
    expect(await page.evaluate(() => (window as unknown as { __mwDecided?: string }).__mwDecided)).toContain('approve');
    await dialog.getByRole('button', { name: 'Close' }).click();
    await expect(decide).toHaveCount(0, { timeout: T });
  });

  test('with every source current, a team that owns nothing broken sees the dimmed map and All clear', async ({ page }) => {
    await asTeam(page, 'team:team/payments', false, true);
    await expect(page.getByTestId('mywork-all-clear')).toBeVisible({ timeout: T });
    await expect(page.getByTestId('mywork-all-clear')).toContainText(/All clear\s*· as of/);
    // Waiting for you stays on Home and says so (#600 P37b).
    await expect(page.getByTestId('mywork-queue-clear')).toContainText('All clear');
    await expect(page.locator('.mw.mw-calm')).toHaveCount(1);
  });
});
