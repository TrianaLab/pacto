// W3 P3 (#706 4.2): Build › The catalog opens at the offering's level as boxes in the same isometric scene, and How is
// this made? drills in place to the interface, then the adapter, then the producer and scope: each its own screen and its
// own address, one level root, with the trail back at each level. The demo's postgresql implements the postgresql
// interface and binds cloudnativepg by default.
import { test, expect, open, view, settled, LIVE } from './lib';

test.describe('UC-INTERFACES', () => {
  test.skip(LIVE, "the demo fleet's postgresql implements the catalog's postgresql interface");

  test('[UC-INTERFACES] happy: W3 the catalog opens as boxes and How is this made? drills to the interface, the adapter and the producer and scope, each its own screen with the trail back', async ({ page }) => {
    // a catalog with more interface families than the scene draws folds them: postgresql's family opens from its row's chip
    await open(page, '#/build/catalog?table=1', { as: 'pat' });
    const fam = (await view(page).locator('[data-bk-off="postgresql"] .chip').first().textContent({ timeout: 30_000 }))!.trim();
    await open(page, '#/build/catalog', { as: 'pat' });
    const top = view(page).locator('.iso-fig .iso-n[data-entity="off:postgresql"]');
    await expect(view(page).locator('.iso-fig')).toBeVisible({ timeout: 30_000 });
    if (!(await top.count())) await open(page, `#/build/catalog?fold=${encodeURIComponent(fam)}`, { as: 'pat' });
    const box = view(page).locator('.iso-fig .iso-n[data-entity="off:postgresql"]').first();
    await expect(box, 'the catalog draws each offering as a box in the scene').toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-bk-off]').filter({ visible: true }), 'the list sits behind Search / table, never a second grid').toHaveCount(0);
    await box.click(); await settled(page);
    await expect(page).toHaveURL(/#\/build\/offer\/postgresql(\?|$)/);
    await expect(view(page).locator('.crumb [data-bk-level="2"]')).toHaveText('Here: the offering');
    const levels: [string, RegExp, string][] = [['interface', /\/build\/offer\/postgresql\/interface/, 'Here: the interface'], ['adapter', /\/build\/offer\/postgresql\/adapter/, 'Here: the adapter'], ['producer', /\/build\/offer\/postgresql\/producer/, 'Here: the producer and scope']];
    for (const [i, [kind, url, badge]] of levels.entries()) {
      await view(page).locator('[data-cb-stepdown-go]').first().click(); await settled(page);
      await expect(page, `${kind}: its own address`).toHaveURL(url);
      await expect(view(page).locator('.crumb [data-bk-level]')).toHaveText(badge);
      await expect(view(page).locator('[data-level]'), `${kind}: one level root`).toHaveAttribute('data-level', String(i + 3));
      await expect(view(page).locator('.iso-fig'), `${kind}: its object drawn in the scene`).toBeVisible();
      await expect(view(page).locator('.crumb a', { hasText: 'postgresql' }), `${kind}: the trail leads back to the offering`).toBeVisible();
      if (kind === 'interface') await expect(view(page).locator('[data-lvi-field="storageGi"]'), 'each field with its default').toContainText('default 10');
      if (kind === 'adapter') await expect(view(page).locator('[data-impl-adapters] [data-bind-edit]').first(), 'the adapter per environment, with its Change').toBeVisible();
      if (kind === 'producer') { await expect(view(page).locator('[data-accounts]'), 'the accounts it may reach').toBeVisible(); await expect(view(page).locator('[data-cb-stepdown-go]'), 'the deepest level').toHaveCount(0); }
    }
    // the trail back, one level at a time
    await view(page).locator('.crumb a', { hasText: 'Interface' }).click(); await settled(page);
    await expect(page).toHaveURL(/\/build\/offer\/postgresql\/interface/);
    await view(page).locator('.crumb a', { hasText: 'postgresql' }).click(); await settled(page);
    await expect(page).toHaveURL(/#\/build\/offer\/postgresql(\?|$)/);
    // an old one-page address lands on the level's own screen
    await open(page, '#/build/offer/postgresql?tab=built&lv=4', { as: 'pat' });
    await expect(page).toHaveURL(/\/build\/offer\/postgresql\/adapter/);
  });
});
