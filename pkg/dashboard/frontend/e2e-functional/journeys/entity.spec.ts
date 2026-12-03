// Entity pages: declare an inferred service, lifecycle actions, reading services, contracts, externals, owners,
// targets, repositories and advisories (#600 M12b; use-cases.yaml UC-DECLARE, UC-SERVICE-LIFECYCLE, UC-ASK-OWNER,
// UC-SERVICE, UC-CONTRACT, UC-EXTERNAL, UC-OWNERS, UC-RUNTIME, UC-EVIDENCE, UC-REPO-BADGE, UC-SECURITY-LENS, UC-AUTHOR).
import { test, expect, type Page } from '@playwright/test';
import { open, view, title, api, known, draws, pagesIfLong, unknownEntity, ctl, act } from './lib';

const SVC = 'payments-service';
const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const btn = (page: Page, name: string | RegExp) => view(page).getByRole('button', { name }).or(view(page).getByRole('link', { name })).first();

test.describe('UC-DECLARE', () => {
  test('[UC-DECLARE] happy: an inferred service shows what Pacto saw and what a contract would say, with its drafts', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    await expect(view(page)).toContainText('What did Pacto see, and what would a contract say?');
    await expect(ctl(page, 'Declare it'), 'the inferred service offers Declare it').toBeVisible();
    await open(page, '#/services/legacy-billing?declare=1&drafts=1');
    await expect(ctl(page, /^Declare legacy-billing/)).toBeVisible();
    await expect(ctl(page, 'Save draft')).toBeVisible();
    await expect(ctl(page, 'Withdraw draft'), 'saved drafts can be withdrawn').toBeVisible();
    await expect(ctl(page, /^Accept$/), 'a draft can be accepted').toBeVisible();
    await expect(view(page).locator('input[type=checkbox][aria-label^="Accept "]').first(), 'each proposed field has its own Accept toggle').toBeVisible();
    // the catalog's owner and domain are proposed beside the ranges, each with its own Accept
    for (const f of ['owner.team', 'service.domain']) await expect(view(page).getByRole('checkbox', { name: `Accept ${f}`, exact: true }), `Accept ${f}`).toBeVisible();
  });
  test('[UC-DECLARE] edge: declaring an unknown workload or accepting without the planned intent is refused', async ({ page }) => {
    await open(page, '#/services/legacy-billing');
    const a = await api(page, 'POST', '/api/fleet/declare', { serviceKey: 'k8s:no-such-e2e' });
    expect(a.status >= 400 || /refus|not found|unknown/i.test(JSON.stringify(a.body)), JSON.stringify(a.body).slice(0, 200)).toBe(true);
    const b = await api(page, 'POST', '/api/fleet/declare/accept', { serviceKey: 'k8s:no-such-e2e', intentDigest: 'sha256:00', mode: 'sign' });
    expect(b.status).toBeGreaterThanOrEqual(400);
  });
  test('[UC-DECLARE] edge: an accepted catalog domain is declared, a field nobody proposes is refused', async ({ page }) => {
    await open(page, '#/services/legacy-billing?declare=1');
    const found = await api(page, 'GET', '/api/fleet/entities?text=legacy-billing&kinds=service');
    const serviceKey = (found.body?.entities ?? []).find((e: { label?: string; key: string }) => e.label?.endsWith('/legacy-billing'))?.key;
    expect(serviceKey, JSON.stringify(found.body).slice(0, 300)).toBeTruthy();
    const none = await api(page, 'POST', '/api/fleet/declare', { serviceKey, accept: ['service.summary'] });
    expect(JSON.stringify(none.body), 'a field nobody proposes is refused').toMatch(/RangeNotProposed/);
    const plan = await api(page, 'POST', '/api/fleet/declare', { serviceKey, accept: ['service.domain'] });
    const body = plan.body as { plan?: { contract?: { text?: string }; fields?: { field: string; accepted?: boolean }[] }; refusal?: unknown };
    expect(body.refusal, JSON.stringify(body.refusal)).toBeUndefined();
    expect(body.plan?.contract?.text).toContain('domain: billing');
    expect(body.plan?.fields?.find((f) => f.field === 'service.domain')?.accepted).toBe(true);
  });
});

test.describe('UC-SERVICE-LIFECYCLE', () => {
  test('[UC-SERVICE-LIFECYCLE] happy: deprecating a service asks first, with its impact', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await act(page, 'Deprecate service');
    await expect(dialog(page)).toBeVisible();
    await expect(dialog(page)).toContainText(/consumer|depend|impact|affect|plan/i);
  });
  test('[UC-SERVICE-LIFECYCLE] edge: deleting a claim shows what it removes and can be cancelled', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await act(page, /^Delete claim/);
    await expect(dialog(page), 'Delete claim opens its plan with the impact').toContainText(/Impact|deletionPolicy/);
    await dialog(page).getByRole('button', { name: 'Close' }).click(); await expect(dialog(page)).toHaveCount(0);
  });
});

test.describe('UC-ASK-OWNER', () => {
  test('[UC-ASK-OWNER] happy: a problem offers explain cause and a prompt to fix everything', async ({ page }) => {
    await open(page, `#/owners/payments-team`);
    await expect(view(page)).toContainText('Needs attention');
    await btn(page, 'Explain cause').click();
    await expect(dialog(page).or(view(page).locator('.drill, [data-drill]')).first()).toBeVisible();
  });
  test('[UC-ASK-OWNER] edge: message owner gives a real contact route, never a dead button', async ({ page }) => {
    await open(page, `#/owners/payments-team`);
    const m = btn(page, 'Message owner');
    await expect(m).toBeVisible();
    await m.click(); await expect(dialog(page).or(page.locator('#toast')).first()).toBeVisible();
    await expect(dialog(page)).toContainText(/Contact points|Members|declares no contact point/);
  });
});

test.describe('UC-SERVICE', () => {
  test('[UC-SERVICE] happy: a service shows its claims, what is around it, its audit log and cost', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    await expect(title(page)).toContainText(SVC);
    await expect(view(page)).toContainText(/Infrastructure\s*\d*\s*claims?/);
    await expect(view(page)).toContainText(/Audit log .*about/);
    await expect(view(page)).toContainText(/Cost last \d+ days/);
  });
  test('[UC-SERVICE] edge: an unknown service is said so; the target page shows conformance', async ({ page }) => {
    await unknownEntity(page, '#/services/no-such-service-e2e');
    await draws(page, '#/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11/prod/Deployment/payments-service');
  });
});

test.describe('UC-CONTRACT', () => {
  test('[UC-CONTRACT] happy: a contract, its history and a compare of two versions', async ({ page }) => {
    await open(page, `#/services/${SVC}/contract`);
    await expect(view(page)).toContainText('How has this contract changed over time?');
    await open(page, '#/services/shipping-rates/contract?compare=1.1.0..2.0.0');
    await expect(view(page), 'compare=a..b draws what changed').toContainText(/What changed from/, { timeout: 3000 });
  });
  test('[UC-CONTRACT] edge: an unknown version gives an honest answer; sections page', async ({ page }) => {
    await unknownEntity(page, '#/services/shipping-rates/v/99.0.0');
    await open(page, `#/services/${SVC}/contract`);
    const next = btn(page, 'keys ›');
    await known('D-13.1', async () => { await expect(next).toBeVisible({ timeout: 3000 }); const b = await view(page).innerText(); await next.click(); await expect.poll(() => view(page).innerText()).not.toBe(b); });
  });
});

test.describe('UC-EXTERNAL', () => {
  test('[UC-EXTERNAL] happy: an external shows who depends on it and who a change reaches', async ({ page }) => {
    await open(page, '#/externals/stripe');
    await expect(view(page)).toContainText('Who depends on stripe');
    await open(page, '#/externals/stripe/changes');
    await expect(view(page)).toContainText('Who does a change to stripe reach?');
  });
  test('[UC-EXTERNAL] edge: an unknown external is said so', async ({ page }) => {
    await unknownEntity(page, '#/externals/no-such-external-e2e');
  });
});

test.describe('UC-OWNERS', () => {
  test('[UC-OWNERS] happy: a team, a person and a domain each show what they own', async ({ page }) => {
    await open(page, '#/owners/payments-team'); await expect(view(page)).toContainText('Every service it owns');
    await open(page, '#/people/james.wilson'); await expect(view(page)).toContainText('Which teams does');
    await open(page, '#/domains/payments'); await expect(view(page)).toContainText('Which domains does payments serve');
  });
  test('[UC-OWNERS] edge: unknown team, person and domain are said so; the owned services page', async ({ page }) => {
    await unknownEntity(page, '#/owners/no-such-team-e2e');
    await unknownEntity(page, '#/people/no-such-person-e2e');
    await unknownEntity(page, '#/domains/no-such-domain-e2e');
  });
});

test.describe('UC-RUNTIME', () => {
  test('[UC-RUNTIME] happy: a target says whether what runs matches the contract', async ({ page }) => {
    await open(page, '#/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11/prod/Deployment/payments-service');
    await expect(view(page)).toContainText('Does what runs match what the contract declares?');
  });
  test('[UC-RUNTIME] edge: an unknown target is said so', async ({ page }) => {
    await unknownEntity(page, '#/targets/no-such-cluster/prod/Deployment/no-such-e2e');
  });
});

test.describe('UC-EVIDENCE', () => {
  test('[UC-EVIDENCE] happy: run records back a metric', async ({ page }) => {
    await open(page, '#/metrics/runs?metric=leadTime');
    await expect(view(page)).toContainText('Which runs make up this figure?');
  });
  test('[UC-EVIDENCE] edge: an unknown metric gives an honest answer and the runs page', async ({ page }) => {
    await draws(page, '#/metrics/runs?metric=no-such-metric-e2e');
    expect(await view(page).innerText()).not.toMatch(/NaN|undefined/);
  });
});

test.describe('UC-REPO-BADGE', () => {
  test('[UC-REPO-BADGE] happy: a repository shows what it publishes and its badges', async ({ page }) => {
    await open(page, '#/repositories/github.com/trianalab/payments-service');
    await known('D-14.1', async () => expect(view(page)).toContainText('What does', { timeout: 3000 }));
    await known('D-14.4', async () => expect(btn(page, /Turn badges (off|on)/)).toBeVisible({ timeout: 3000 }));
  });
  test('[UC-REPO-BADGE] edge: an unknown repository is said so', async ({ page }) => {
    await known('D-14.6', async () => unknownEntity(page, '#/repositories/github.com/nobody/no-such-repo-e2e'));
  });
});

test.describe('UC-SECURITY-LENS', () => {
  test('[UC-SECURITY-LENS] happy: the security lens drills to an advisory and who it affects', async ({ page }) => {
    await open(page, '#/?show=all&lens=security');
    await expect(view(page)).toContainText('Now live');
    await open(page, '#/vulnerabilities/CVE-2026-48213');
    await known('D-15.4', async () => expect(view(page)).toContainText(/VulnerabilityBlocksPromotion|SbomMissing/, { timeout: 3000 }));
    await known('D-15.5', async () => expect(btn(page, 'Plan the upgrade')).toBeVisible({ timeout: 3000 }));
  });
  test('[UC-SECURITY-LENS] edge: an unknown advisory is said so', async ({ page }) => {
    await known('D-15.9', async () => unknownEntity(page, '#/vulnerabilities/CVE-0000-00000'));
  });
});

test.describe('UC-AUTHOR', () => {
  test('[UC-AUTHOR] happy: the contract page offers its Code view and the CLI/MCP equivalents', async ({ page }) => {
    await open(page, `#/services/${SVC}/contract`);
    await btn(page, /Code/).click();
    await expect(dialog(page)).toContainText(/pacto/);
  });
  test('[UC-AUTHOR] edge: the contract of an inferred service says it has none yet', async ({ page }) => {
    await draws(page, '#/services/legacy-billing/contract');
    await expect(view(page)).toContainText(/has no contract yet/);
    await expect(ctl(page, 'Declare it')).toHaveAttribute('href', /legacy-billing\?declare=1/);
  });
});

test('[UC-SERVICE] edge: the service changes page pages', async ({ page }) => {
  await open(page, `#/services/${SVC}/changes`);
  await expect(view(page)).toContainText(/Who does .* break/);
  await pagesIfLong(page);
});
