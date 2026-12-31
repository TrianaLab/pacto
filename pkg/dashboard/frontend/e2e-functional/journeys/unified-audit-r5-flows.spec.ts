// Unified audit round 5, lane flows: one regression journey per finding, each walking the next step a person takes after
// the fix (docs/superpowers/plans/2026-12-23-unified-audit-round-5.md). The class rules behind them are unit-tested:
// kit/changeflow.arch.test.ts (RC50), views/arrives/collected.svelte.test.ts (RC64), kit/validation.detector.test.ts (RC05).
import { test, expect, open, view, LIVE } from './lib';

test.describe('UC-OFFER-AUTHOR', () => {
  test.skip(LIVE, 'the demo’s imported queue interface and its adapter');
  test('[UC-OFFER-AUTHOR] edge: R5-03 R5-37 an offering from an interface lists what teams fill, and its review says the adapter and the environments with where each is kept', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1', { as: 'pat' });
    await view(page).locator('[data-cftab="iface"]').click();
    await view(page).locator('[data-cfpick="iface|queue"]').click();
    await view(page).locator('[data-cff="name"]').fill('jobs-queue-r5');
    await view(page).locator('[data-cfnext="1"]').click();
    // R5-37: the choices step reads the interface's schema, never "Nothing to choose" while it holds fields
    await expect(view(page).locator('#cf-h')).toHaveText('What can teams choose?');
    await expect(view(page).locator('[data-cf-choices], [data-cf-choices-unknown], .cf-skip')).toBeVisible();
    await expect(view(page)).not.toContainText('Nothing to choose');
    await view(page).locator('[data-cfnext="2"]').click();
    const sel = view(page).locator('select[data-cfadapter="default"]');
    await sel.evaluate((s: HTMLSelectElement) => { s.value = s.options[1]?.value ?? ''; s.dispatchEvent(new Event('change', { bubbles: true })); });
    const chip = view(page).locator('[data-avail-on]:not([disabled])').first();
    if (await chip.count()) await chip.click();
    // the side card shows what step 3 collected (R5-03)
    await expect(view(page).locator('[data-cf-adapters]')).toContainText('built by');
    await view(page).locator('[data-cfnext="3"]').click();
    // step 4 is the one Review and publish: every collected value, each with where it is kept
    const sents = view(page).locator('.cf-sents');
    await expect(sents).toContainText('Adapter in every environment', { timeout: 20_000 });
    await expect(sents).toContainText('Available in:');
    await expect(sents).toContainText('Kept in your platform map draft');
    await expect(view(page).locator('[data-cf-publish]')).toHaveText(/^(Publish|Send to team platform for review)/);
  });
});

test.describe('UC-GP-CREATE', () => {
  test.skip(LIVE, 'the demo’s portal templates');
  test('[UC-GP-CREATE] edge: R5-03 R5-04 a golden path from a portal template says the portal keeps it, and a found template is picked into the same four steps', async ({ page }) => {
    await open(page, '#/build/new?goal=golden-path&step=1', { as: 'pat' });
    // R5-04: a template Pacto found is a pick like any other, never a Declare modal of its own
    const found = view(page).locator('[data-cfpick^="found|"]').first();
    if (await found.count()) { await found.click(); await expect(page.locator('#dlg-root [role=dialog]')).toHaveCount(0); await expect(view(page).locator('[data-cff="name"]')).toBeVisible(); }
    await view(page).locator('[data-cftab="own"]').click();
    await view(page).locator('[data-cff="gpRef"]').fill('default/springboot-service');
    await view(page).locator('[data-cfuseown]').click();
    await view(page).locator('[data-cff="name"]').fill('gp-r5-journey');
    await view(page).locator('[data-cfnext="1"]').click();
    await view(page).locator('[data-cfnext="2"]').click();
    const owner = view(page).locator('[data-cff="owner"]');
    if (!(await owner.inputValue())) { await owner.fill('platform'); await owner.press('Enter'); }
    await view(page).locator('[data-cfnext="3"]').click();
    await expect(view(page).locator('.cf-sents')).toContainText('Template: default/springboot-service. Kept in your portal', { timeout: 20_000 });
  });
});

test.describe('UC-CONNECT-SOURCE', () => {
  test('[UC-CONNECT-SOURCE] edge: R5-12 Continue carries the endpoint as typed, and the review opens with it', async ({ page }) => {
    await open(page, '#/sources/connect?kind=argocd&step=2', { as: 'pat' });
    await view(page).locator('input[data-f="ep"]').fill('https://argocd.acme.example');
    const next = view(page).locator('.flow-nav [data-next]');
    await expect(next).toHaveAttribute('href', /ep=https%3A%2F%2Fargocd\.acme\.example/);
    await next.click();
    await expect(view(page).locator('.cf-sents')).toContainText('https://argocd.acme.example');
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test('[UC-ADD-CLUSTER] edge: R5-12 a name the cluster cannot carry draws no command; a valid one draws it', async ({ page }) => {
    await open(page, '#/sources/add-cluster', { as: 'pat' });
    const nm = view(page).locator('input[data-f="nm"]');
    await nm.fill('Bad Name!');
    await expect(view(page).locator('[data-install-cmd]')).toHaveCount(0);
    await expect(view(page).locator('[data-install-wait]')).toBeVisible();
    await expect(view(page)).not.toContainText('Once Bad Name! calls home');
    await nm.fill('eu-staging-r5');
    await expect(view(page).locator('[data-install-cmd]')).toContainText('--kube-context eu-staging-r5');
  });
});

test.describe('UC-AGENT', () => {
  test('[UC-AGENT] edge: R5-30 R5-12 agent access suggests its name by level, explains who may connect and links to how agents get access', async ({ page }) => {
    await open(page, '#/build/new?goal=agent&step=1', { as: 'pat' });
    const name = view(page).locator('[data-cff="name"]');
    await expect(name).toHaveAttribute('placeholder', 'agents-read-only');
    await expect(view(page).locator('[data-cfnext="1"]')).toBeEnabled();
    await view(page).locator('[data-cfnext="1"]').click();
    await view(page).locator('[data-cfnext="2"]').click();
    await expect(view(page).locator('[data-cf-agent-docs]')).toHaveAttribute('href', /mcp-integration\/#agents-propose-people-decide/); // docs links point at the merged pages (a6666c264b)
    await expect(view(page)).toContainText('the token\'s subject');
  });
});
