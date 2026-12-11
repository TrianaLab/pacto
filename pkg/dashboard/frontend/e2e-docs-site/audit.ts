import { expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

// Material renders its instant-navigation progress bar as a bare div at the top
// of <body>, outside every landmark, and a progressbar cannot itself be one.
// It is theme-owned markup we do not author; overriding base.html to move one
// empty div is a worse trade than naming the exception here. Everything else on
// the page — including our own hero, which had to be given a name to become a
// landmark (overrides/home.html) — is still held to the rule.
const THEME_EXCEPTIONS = [{ rule: 'region', target: '.md-progress' }];

export async function audit(page: Page, label: string) {
  // Audit the RESTING page. `.md-content__inner` runs the `pacto-page-in` fade
  // (extra.css), and axe blends a foreground against its background using the
  // opacity in effect when it samples: caught at opacity 0.705 this page
  // reported 40 contrast failures that all cleared AA once the fade finished.
  // Racing a timeout so a never-ending animation cannot hang the audit.
  await Promise.race([
    page.evaluate(() =>
      Promise.all((document.getAnimations?.() ?? []).map((a) => a.finished.catch(() => {}))),
    ),
    page.waitForTimeout(1_000),
  ]);
  const results = await new AxeBuilder({ page }).analyze();
  const violations = results.violations
    .map((v) => ({
      ...v,
      nodes: v.nodes.filter(
        (n) =>
          !THEME_EXCEPTIONS.some(
            (e) => e.rule === v.id && n.target.join(' ') === e.target,
          ),
      ),
    }))
    // A rule whose every node was a named exception is not a finding; one with
    // any node left is, and it reports only the nodes that are genuinely ours.
    .filter((v) => v.nodes.length > 0);

  expect(
    violations.map((v) => ({
      id: v.id,
      impact: v.impact,
      nodes: v.nodes.map((n) => ({
        target: n.target,
        why: (n.any[0]?.message ?? n.all[0]?.message ?? '').slice(0, 160),
      })),
    })),
    label,
  ).toEqual([]);
}
