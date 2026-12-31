// Maintainer finding of 2026-12-21 on #/stages/payouts-service/test (since W5 P1 the Stage page draws the 2D path-to-production
// scene filtered to the service; the isometric delivery stack stands on the service page, where this rule now holds it) ("some labels cover what is behind them, it is not
// clear what is happening, it looks like many services when it is a cluster in a stage"), over the one rule every drawing
// of environments, clusters and services follows (geo.ts ladderStack, scenes.ts deliveryRungs): one drawn object per model
// entity, labels off the geometry, a caption from the model and a Legend for every glyph drawn.
import { test, expect, open, view, LIVE } from './lib';

// a plate (a model's name plate, a signpost, a pill) that covers a model, a step's side face or the track under it
const covered = () => {
  const GEO = '.iso-n use, .iso-p:not(.district) polygon.ql, .iso-p:not(.district) polygon.qr, .iso-e.track path';
  const out: string[] = [];
  for (const t of document.querySelectorAll('.iso-stage svg.iso-svg text')) {
    const grp = t.closest('.iso-sign, .pl, .lb, .iso-flag'); const plate = grp?.querySelector(':scope > rect, :scope > g > rect');
    if (!grp || !plate || !(plate as Element).checkVisibility({ checkVisibilityCSS: true })) continue;
    const r = plate.getBoundingClientRect(), owner = grp.closest('.iso-n');
    for (let i = 1; i < 5; i++) for (let j = 1; j < 4; j++) { const x = r.left + (r.width * i) / 5, y = r.top + (r.height * j) / 4;
      const st = document.elementsFromPoint(x, y); const k = st.findIndex((e) => grp.contains(e)); if (k < 0) continue;
      const e = st.slice(k + 1).find((e) => !grp.contains(e) && !(owner && owner.contains(e)) && e.matches(GEO));
      if (e) out.push(`${(grp.textContent || '').trim()} covers ${e.closest('[data-entity]')?.getAttribute('data-entity') ?? e.localName}`); }
  }
  return [...new Set(out)];
};

test.describe('UC-PROMOTE', () => {
  test.skip(LIVE, 'payouts-service and cluster hub-eu-west are the browser demo’s');
  for (const [w, h] of [[1440, 900], [1280, 800]]) {
    test(`[UC-PROMOTE] edge: the Stage scene draws one cluster in each environment with the service on it, says what happens and keeps labels off the geometry (${w})`, async ({ page }) => {
      await page.setViewportSize({ width: w, height: h });
      await open(page, '#/services/payouts-service');
      const st = view(page).locator('.iso-stage');
      const svg = st.locator('svg.iso-svg');
      await expect(svg.locator('g.iso-n').first()).toBeVisible();
      // one cluster, named on each of its areas: no "this cluster" beside hub-eu-west, no clump of boxes standing for the
      // cluster, and each (cluster, environment) area carries its own signpost
      await expect(svg.locator('text', { hasText: 'this cluster' })).toHaveCount(0);
      await expect(svg.locator('use[href="#iso-m-cluster-member"]')).toHaveCount(0);
      await expect(svg.locator('g.iso-p.cluster[data-entity="cluster:hub-eu-west"]')).toHaveCount(2);
      const signs = svg.locator('g.iso-sign[data-entity="cluster:hub-eu-west"]');
      await expect(signs).toHaveCount(2);
      expect(new Set(await signs.evaluateAll((gs) => gs.map((g) => g.getAttribute('data-area')))).size).toBe(2);
      // the service is one object on the cluster in each environment, named by what runs there
      const on = svg.locator('g.iso-n[data-entity^="stand:payouts-service/"]');
      await expect(on).toHaveCount(2);
      await expect(on.locator('.pl text').first()).toHaveText('v1.3.0');
      // the caption says what is happening
      await expect(st.locator('.iso-note')).toContainText('payouts-service runs on cluster hub-eu-west: v1.3.0 in test and v1.2.0 in prod, and the Contract check gate and 5 more stand between test and prod.');
      // labels never cover a model, a step's side or the track
      expect(await page.evaluate(covered)).toEqual([]);
      // the Legend explains the areas and the track
      await st.locator('[data-iso-leg]').click();
      const leg = st.locator('.iso-leg');
      await expect(leg.locator('h3', { hasText: 'Areas' })).toBeVisible();
      await expect(leg).toContainText('Cluster in an environment');
      await expect(leg).toContainText('Environment: a step');
      await expect(leg).toContainText('track: the way a change goes from one environment to the next');
    });
  }
});
