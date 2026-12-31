// R6-09 (RC52): an address that names an object the fleet does not hold is the shared not-found, never a record drawn for
// it, and an old address lands on the page that answers its question.
import { test, expect, settled } from './lib';

test('[UC-SEARCH] edge: a request for a service that does not exist is the shared not-found', async ({ page }) => {
  await page.goto('?live=0#/offerings/requests/nope.postgresql');
  await settled(page);
  await expect(page.locator('main h1').first()).toHaveText('Request not found');
  await expect(page.locator('main')).not.toContainText('postgresql for nope');
  await expect(page.locator('main a', { hasText: 'Your requests' }).first()).toBeVisible();
});

// R8-09 (RC52): what each agent may do is changed in Settings > Agents, so the old autonomy tab's address lands there
test('[UC-SEARCH] happy: the old autonomy address lands on Settings > Agents, where what each agent may do is changed', async ({ page }) => {
  await page.goto('?live=0#/delivery/autonomy');
  await settled(page);
  await expect(page).toHaveURL(/#\/build\/path\/agents(\?|$)/);
  await expect(page.locator('[data-moved-from]')).toBeVisible();
});

// R10-13 (RC52): an unknown sub-route is its area's typed not-found, and a crumb never loops back to its own page
test('[UC-SEARCH] edge: R10-13 an unknown Build page is the typed not-found, never Build home drawn silently', async ({ page }) => {
  await page.goto('?live=0#/build/nonexistent');
  await settled(page);
  await expect(page.locator('main h1').first()).toHaveText('Build page not found');
  await expect(page.locator('main a', { hasText: 'Build' }).first()).toBeVisible();
});

test('[UC-SEARCH] edge: R10-13 the Build crumb of New service opens Build, never New service again', async ({ page }) => {
  await page.goto('?live=0#/build/service?from=build&back=%23%2Fbuild%3Fgoal%3Dservice');
  await settled(page);
  const crumb = page.locator('nav.crumb a', { hasText: /^Build$/ }).first();
  if (await crumb.count()) {
    expect(await crumb.getAttribute('href')).not.toMatch(/goal=service/);
    await crumb.click();
    await settled(page);
    await expect(page).not.toHaveURL(/#\/build\/service/);
  }
});
