import { test, open, view } from './lib';
test('[DEBUG] happy: x', async ({ page }) => {
  await open(page, '#/sources');
  await page.waitForTimeout(3000);
  console.log('SRC', (await view(page).innerText()).split('\n').filter((l) => /answer|miss|unknown|leave/i.test(l)).join(' | ').slice(0, 2000));
  await open(page, '#/delivery');
  await page.waitForTimeout(3000);
  console.log('RAIL', JSON.stringify(await view(page).locator('#todo-rail button').allInnerTexts()));
  await open(page, '#/?show=all');
  await view(page).locator('[data-createm]').click();
  await page.getByRole('menuitem', { name: /^A service/ }).click();
  await page.waitForTimeout(3000);
  console.log('URL', page.url(), 'H', JSON.stringify(await view(page).locator('h1, h2').allInnerTexts()));
});
