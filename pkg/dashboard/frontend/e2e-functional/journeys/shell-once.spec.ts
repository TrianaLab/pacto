// R6-32 (RC63): each action, instruction and question renders once per page, beside the control that raised it. This
// walks every route of the crawl (route-map.yaml, extra-routes.yaml) and fails a page whose main view shows the same
// action twice (two "Back up now", three "New service") or an answer with no question ("Yes." on its own).
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import * as yaml from 'js-yaml';
import { test, expect, settled } from './lib';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROUTES = ['route-map.yaml', 'extra-routes.yaml'].flatMap((f) => (yaml.load(fs.readFileSync(path.join(HERE, '..', f), 'utf8')) as { routes: { id: string; dashboard: string }[] }).routes);
// a control a list repeats per row (each row's own Open, Why?) names its row, so only the page's own actions count:
// buttons and links outside lists, tables, rows and the sidebar
const ACTIONS = `main .view.on :is(button, a.btn):not(li *, tr *, [role=row] *, [role=listbox] *, nav *, .crumb *, .pager *, .seg *, [role=tablist] *)`;

test.describe('one action per page (R6-32)', () => {
  for (const part of [0, 1, 2, 3]) test(`[UC-HOME] edge: no route repeats an action or answers with no question (part ${part + 1} of 4)`, async ({ page }) => {
    test.setTimeout(600_000);
    const bad: string[] = [];
    for (const r of ROUTES.filter((_, i) => i % 4 === part)) {
      await page.goto(`?live=0&n=${r.id}${r.dashboard}`);
      await settled(page);
      const names = await page.locator(ACTIONS).evaluateAll((els) => els.filter((e) => (e as HTMLElement).checkVisibility()).map((e) => (e.getAttribute('aria-label') || e.textContent || '').replace(/\s+/g, ' ').trim()).filter((n) => n.length > 2));
      const seen = new Map<string, number>();
      for (const n of names) seen.set(n, (seen.get(n) ?? 0) + 1);
      for (const [n, k] of seen) if (k > 1 && !/^(Close|Cancel|Back|Show more|Show all.*|More|×|Copy)$/i.test(n)) bad.push(`${r.id}: "${n}" ×${k}`);
      const orphan = await page.locator('main .view.on p').evaluateAll((ps) => ps.filter((p) => (p as HTMLElement).checkVisibility() && /^(Yes|No)\.$/.test((p.textContent || '').trim())).length);
      if (orphan) bad.push(`${r.id}: an answer with no question`);
    }
    expect(bad).toEqual([]);
  });
});
