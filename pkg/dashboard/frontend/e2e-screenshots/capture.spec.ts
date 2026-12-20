import { test, type Page } from '@playwright/test';
import { appReady, settle, loaded } from '../e2e/page';

// One screenshot per documented view and theme, at 1600x1000 in the bundled fonts (IBM Plex
// Mono and IBM Plex Sans) with the sidebar in its wide-screen default (expanded,
// nothing stored). The demo's notice strip is dismissed, and every figure is shown at its
// final frame, so two runs over the same build match pixel for pixel. `clip` crops a shot
// to one region.
const OUT = '../../../docs/assets/screenshots';

// The fixed instant every shot is taken at. page.clock fixes the page's clock only; the
// engine runs in a Web Worker (examples/demo/engine.js), which the clock does not reach,
// so its "evaluated at" times would read the real clock. The route below runs the same
// fixed Date in the worker before the Go runtime reads it.
const NOW = '2026-11-09T12:00:00Z';
const WORKER_CLOCK = `{const T=Date.parse('${NOW}'),D=Date;self.Date=class extends D{constructor(...a){super(...(a.length?a:[T]))}static now(){return T}}}\n`;

// One shot per screenshot the docs show, on the redesigned dashboard's addresses (src/app/router.ts) with demo names.
const SHOTS: { name: string; open: (page: Page) => Promise<void>; clipTo?: string }[] = [
  { name: 'overview', open: (p) => go(p, '#/') },
  { name: 'overview-health', open: (p) => go(p, '#/?show=all') },
  { name: 'overview-knowledge', open: (p) => go(p, '#/sources') },
  { name: 'sidebar', open: (p) => go(p, '#/'), clipTo: '#side' },
  { name: 'service', open: (p) => go(p, '#/services/payments-service') },
  { name: 'service-environments', open: (p) => go(p, '#/services/storefront-web') },
  { name: 'service-resources', open: (p) => go(p, '#/services/catalog-service') },
  { name: 'service-changes', open: (p) => go(p, '#/services/payments-service/contract') },
  // The dependency map full screen, grouped by domain and by team, and one service's callers and callees.
  { name: 'graph', open: (p) => go(p, '#/?full=1') },
  { name: 'fleet-map', open: (p) => go(p, '#/?full=1&group=team') },
  { name: 'fleet-map-focus', open: (p) => go(p, '#/services/orders-service') },
  { name: 'change-analysis', open: (p) => go(p, '#/services/payments-service/changes') },
  { name: 'change-analysis-event', open: (p) => go(p, '#/services/redis/changes?event=unavailable') },
  { name: 'act-from-investigation', open: (p) => go(p, '#/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11/prod/Deployment/payments-service') },
  // Declare this service opens from a draft's Edit (D3: the declaration's entry is Build a service)
  { name: 'declare-panel', open: async (p) => { await go(p, '#/services/legacy-billing?drafts=1'); await p.locator('[data-draftedit]').first().click(); } },
  { name: 'delivery-stages', open: (p) => go(p, '#/delivery/stages') },
  { name: 'autonomy', open: (p) => go(p, '#/delivery/autonomy') },
  { name: 'delivery-history-as-of', open: (p) => go(p, '#/delivery/history') },
  { name: 'metrics', open: (p) => go(p, '#/metrics') },
  { name: 'golden-paths', open: (p) => go(p, '#/offerings?tab=golden-paths') },
  { name: 'offerings-list', open: (p) => go(p, '#/offerings') },
  { name: 'offering-postgresql', open: (p) => go(p, '#/offerings/postgresql') },
  { name: 'fleet-externals', open: (p) => go(p, '#/?fold=externals') },
  { name: 'external-entity', open: (p) => go(p, '#/externals/llm-provider') },
];

async function finish(page: Page) {
  // A spinner loops forever and has no final frame to finish at.
  await page.evaluate(() => document.getAnimations().forEach((a) => { if (a.effect?.getComputedTiming().endTime !== Infinity) a.finish(); }));
  await settle(page);
}

// go opens a hash on the loaded app (live polling off) and waits until the page has drawn its answer.
async function go(page: Page, hash: string) {
  await page.goto(`./index.html?live=0${hash}`);
  await loaded(page);
}

for (const theme of ['light', 'dark'] as const) {
  test.describe(theme, () => {
    // Reduced motion: the map jumps to its final view, so a shot never catches it moving.
    test.use({ colorScheme: theme, reducedMotion: 'reduce' });
    for (const s of SHOTS) {
      test(s.name, async ({ page }) => {
        // A fixed clock, so "as of" times and relative ages read the same on every run.
        await page.clock.setFixedTime(new Date(NOW));
        await page.context().route(/\/engine\.js(\?|$)/, async (route) => {
          const res = await route.fetch();
          await route.fulfill({ response: res, body: WORKER_CLOCK + (await res.text()) });
        });
        // the dashboard's own theme choice (it opens dark unless the reader chose light), stored as the toggle stores it
        await page.addInitScript((t) => { localStorage.setItem('pacto-theme', t); localStorage.setItem('pacto-hint-scope', '1'); }, theme);
        await appReady(page);
        const dismiss = page.getByRole('button', { name: 'Dismiss this notice' });
        if (await dismiss.isVisible()) await dismiss.click();
        await s.open(page);
        // Chromium on macOS draws the page scrollbar, and so its stable gutter, only while the
        // system shows scrollbars (a mouse attached, or the setting), so the page width would
        // follow the machine. With no scrollbar the shot uses the full 1600px everywhere.
        await page.addStyleTag({ content: 'html { scrollbar-gutter: auto; scrollbar-width: none; } ::-webkit-scrollbar { display: none; }' });
        await page.evaluate(() => { document.documentElement.dataset.narrate = 'final'; });
        await loaded(page);
        await finish(page);
        // Lay the settled page out again from nothing. The compositor keeps what it drew
        // while the page loaded and moved, and a sticky bar or table header at a fractional
        // offset then snaps a pixel up or down depending on that history. Hiding the body
        // for a frame drops those layers, so the shot depends only on the final page.
        // Showing it again restarts its CSS animations, hence the second finish.
        await page.evaluate(async () => {
          const frame = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
          document.body.style.display = 'none';
          await frame();
          document.body.style.display = '';
          await frame();
        });
        await finish(page);
        await page.evaluate(() => window.scrollTo(0, 0));
        const path = `${OUT}/dashboard-${s.name}-${theme}.png`;
        // clipTo: the sidebar column below the top bar, down to its foot
        const box = s.clipTo ? await page.locator(s.clipTo).boundingBox() : null;
        const clip = box ? { x: 0, y: Math.round(box.y), width: Math.ceil(box.width), height: Math.ceil(box.height) } : undefined;
        await page.screenshot({ path, animations: 'disabled', caret: 'hide', clip });
      });
    }
  });
}
