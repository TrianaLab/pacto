// Cold test round 5, lane D (review, readiness and next step): each journey reproduces a finding the round reported, so
// it fails on the build before the fix. One readiness verdict from the worst finding, required fields and versions as
// findings, next steps apart from problems, sentences from the diff, why a gateway's team does not sign, and the service
// page's Uses with the strip's severity.
import { type Page } from '@playwright/test';
import { test, expect, open, view, settled, publishes, LIVE } from './lib';

const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, prefix: string) => room(page).locator(`.iso-n:is([data-name="${prefix}"], [data-name="${prefix}-2"], [data-name="${prefix}-3"])`).last();
const pal = async (page: Page, offering: string) => { await view(page).locator('[data-cb-pq]').fill(offering); await view(page).locator(`[data-cb-pal="off:${offering}"]`).click(); await view(page).locator('[data-cb-pq]').fill(''); };
// payments-webhooks: team payments (Alice), runs in test and prod; fee-calculator: team payments, depends on postgresql ^16.0.0
const SVC = 'payments-webhooks', FEE = 'fee-calculator';
const build = (svc: string) => `#/build/service/${svc}?env=test`;
// in-page navigation: the demo's engine keeps what was published only while the tab lives
const go = async (page: Page, h: string) => { await page.evaluate((x) => { location.hash = x; }, h); await settled(page); };
const review = async (page: Page) => { await view(page).locator('[data-cf-review]').click(); const d = page.locator('[data-cf-drawer]'); await expect(d.locator('[data-cf-verdict]')).toBeVisible({ timeout: 20_000 }); return d; };
// fee-calculator's postgresql, with one setting changed
const editPg = async (page: Page) => {
  await open(page, build(FEE)); await expect(named(page, 'postgresql')).toBeVisible({ timeout: 30_000 });
  await named(page, 'postgresql').click();
  await view(page).locator('.cb-side select[name="p.class"]').selectOption('medium', { force: true });
};

test.describe('UC-SERVICE-BUILD', () => {
  test.skip(LIVE, 'the builder journeys plan in the browser demo\'s tab');
  test.beforeEach(async ({ page }) => { await page.addInitScript(() => sessionStorage.removeItem('pacto-canvas-draft')); });

  test('[UC-SERVICE-BUILD] edge: r5 C19 r4 B2: a version the service does not accept is a warning in the review, never under a green tick', async ({ page }) => {
    await editPg(page);
    await view(page).locator('.cb-side select[name="p.version"]').selectOption('17', { force: true });
    let d = await review(page);
    await expect(d.locator('[data-cf-check="VersionOutOfRange"]')).toContainText(`which ${FEE} does not accept: it accepts postgresql ^16.0.0`);
    await expect(d.locator('[data-cf-check="VersionOutOfRange"]')).toContainText('pick 16');
    await expect(d.locator('[data-cf-verdict]'), 'the worst finding sets the verdict').toHaveAttribute('data-cf-verdict', 'warn');
    await expect(d.locator('[data-tri="OK"]'), 'no green tick beside a warning').toHaveCount(0);
    await d.locator('[data-cf-keep]').click();
    await view(page).locator('.cb-side select[name="p.version"]').selectOption('16', { force: true });
    d = await review(page);
    await expect(d.locator('[data-cf-check="VersionOutOfRange"]'), 'inside the range: no finding').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: r5 C9 r4 C19: an edit of a published block reads as the change of each field, from the published value to the new one', async ({ page }) => {
    await editPg(page);
    const d = await review(page);
    // fee-calculator only depends on postgresql: the published file sets none of its values, so each value the form
    // writes reads from not set, as the YAML diff shows it
    await expect(d.locator('.cf-sents')).toContainText(/Changes (class of postgresql|postgresql: .*class) from not set to medium/);
    await expect(d, 'never the old wording').not.toContainText('again with its new values');
  });

  test('[UC-SERVICE-BUILD] edge: r5 C2: what only happens after publishing is the next step, never a warning with a fix', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    const add = view(page).locator('[data-cb-addbackup]');
    if (await add.count()) await add.click();
    const d = await review(page);
    const next = d.locator('[data-cf-nextstep="after-publish"]');
    // R13-14 (RC64): delivery is said once, in What changes; the next step says what follows once the version runs
    await expect(next).toContainText(/Once \d+\.\d+\.\d+ runs, payments-webhooks uses postgresql/, { timeout: 20_000 });
    await expect(d.locator('[data-cf-version]'), 'one delivery sentence').toContainText('Publishing does not deliver it');
    if (await add.count()) await expect(next).toContainText('backups start, a restore can return to one of its backups');
    // R18-26a, R15-fields: the connection Secret the app must read is the plan's warning (ConnectionSecretUnread), never the
    // after-publish step again
    await expect(d.locator('[data-cf-check="ConnectionSecretUnread"]'), 'the step after publishing is no finding').not.toContainText('Once ');
    await expect(d.locator('[data-cf-check="ConnectionSecretUnread"]').first()).toContainText('connection Secret');
    await expect(d, 'no fix before anything is published').not.toContainText('Fix: Deliver');
  });

  test('[UC-SERVICE-BUILD] edge: r5 C4 r4 C11: a route through another team\'s gateway says why that team does not sign', async ({ page }) => {
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it;
    // the gateway page's Route a service through this gateway (?through=) still draws the route, and Review says the finding
    await open(page, `${build(SVC)}&through=edge-gateway`); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} is reached through edge-gateway`, { timeout: 15_000 });
    const d = await review(page);
    await expect(d.locator('[data-cf-who]')).toContainText(/edge-gateway belongs to team .+, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team .+ keeps the shared gateway running/);
  });

  test('[UC-SERVICE-BUILD] edge: r4 B3, R15-fields: a route with its required fields empty cannot be published and the plan says which', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'http-route');
    // the stop is the plan's own refusal at the field (ParameterRequired), never a finding the builder makes
    await view(page).locator('[data-cf-review]').click();
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-refusal][data-code="ParameterRequired"]').first(), 'the plan names the empty field').toContainText(/host/, { timeout: 20_000 });
    await expect(d.locator('[data-cf-publish]'), 'and Publish stays closed').toBeDisabled();
  });

  test('[UC-SERVICE-BUILD] edge: r5 C6: a dependency on Uses reads with the severity the Dependencies fit tile reads', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    const tile = view(page).locator('.strip4 .s4').nth(2);
    await expect(tile).toContainText('Dependencies fit', { timeout: 20_000 });
    const tone = /s4-(ok|warn|err|unknown)/.exec((await tile.getAttribute('class')) ?? '')?.[1];
    test.skip(tone !== 'warn' && tone !== 'err', 'no dependency finding in this demo build');
    const row = view(page).locator('#svc-infra li', { has: page.locator('a', { hasText: /^payments-worker$/ }) });
    await expect(row.locator('.stw')).toContainText(tone === 'warn' ? 'Warning' : 'Problem');
    await expect(row.locator('.stw')).not.toContainText(tone === 'warn' ? 'Problem' : 'Warning');
  });
  // ── phase 2: forms and panel wording ──
  test('[UC-SERVICE-BUILD] edge: r5 C16 r4 C17: a field naming another block picks from the blocks that exist, and no placeholder says "a value"', async ({ page }) => {
    await open(page, build(FEE)); await expect(named(page, 'postgresql')).toBeVisible({ timeout: 30_000 });
    await named(page, 'postgresql').click();
    const side = view(page).locator('.cb-side');
    // a database's backup has one form, the backup attachment's (356306de8a R11-06, 10063e5b34): its form drops the Backup
    // field, and Backup bucket, the field naming another block it keeps, picks from the buckets that exist
    await expect(side.locator('select[name="p.backupBucket"]'), 'Backup bucket is a choice of the buckets that exist').toHaveCount(1);
    await expect(side.locator('[name="p.backup"]'), 'the backup is set by its attachment, not here').toHaveCount(0);
    await expect(side.locator('input[name="p.backup"], input[name="p.backupBucket"]'), 'never free text that names nothing').toHaveCount(0);
    await expect(side.locator('input[placeholder="a value"]')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: r5 C17: an existing block shows its missing required value as it opens, first, and an edit reads changed', async ({ page }) => {
    await open(page, build(FEE)); await expect(named(page, 'postgresql')).toBeVisible({ timeout: 30_000 });
    await named(page, 'postgresql').click();
    await expect(view(page).locator('[data-cb-missing]'), 'said before any edit').toContainText('Fill in class');
    await expect(view(page).locator('[data-cb-missing]')).toBeInViewport();
    const first = view(page).locator('.cb-side fieldset[data-schemaform] > .sf-f').first();
    await expect(first.locator('[name]'), 'the required field comes first').toHaveAttribute('name', 'p.class');
    // the native select is drawn as the app's own combobox right after it
    await expect(first.locator('select[name="p.class"] + .dd [role="combobox"]')).toBeInViewport();
    await view(page).locator('.cb-side select[name="p.class"]').selectOption('medium', { force: true });
    // map labels show names only (29993e3e62): the block's state is in its accessible name and tooltip
    await expect(named(page, 'postgresql'), 'an edited existing block reads changed').toHaveAttribute('aria-label', /\bchanged\b/);
    await expect(named(page, 'postgresql')).not.toHaveAttribute('aria-label', /not published/);
  });

  test('[UC-SERVICE-BUILD] edge: r5 M15 r4 C17: choices follow the help text, the error clears as the field validates and optional settings fold', async ({ page }) => {
    await open(page, build(FEE)); await expect(named(page, 'postgresql')).toBeVisible({ timeout: 30_000 });
    await named(page, 'postgresql').click();
    const cls = view(page).locator('.cb-side select[name="p.class"]');
    await expect.poll(() => cls.evaluate((s: HTMLSelectElement) => [...s.options].map((o) => o.value).filter(Boolean))).toEqual(['small', 'medium', 'large']);
    await expect(cls, 'a required value it lacks is marked as it opens').toHaveAttribute('aria-invalid', 'true', { timeout: 10_000 });
    await cls.selectOption('small', { force: true });
    await expect(cls, 'the red border clears as soon as it holds a value').not.toHaveAttribute('aria-invalid', 'true');
    await expect(view(page).locator('.cb-side [data-sf-more] [name="p.storageGi"]'), 'optional settings fold away').toHaveCount(1);
    await expect(view(page).locator('.cb-side [data-sf-more]')).not.toHaveAttribute('open', '');
  });

  test('[UC-SERVICE-BUILD] edge: r5 C5 M1 r4 C17: a backup on a database takes the method the database recommends, and says what it goes on with or', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'backup');
    await expect(view(page).locator('[data-cb-attaches]')).toContainText(/(bucket or postgresql|postgresql or bucket)\./);
    // cold test 13 C1: nothing on the drawing takes it, so its one action finds what it goes on
    await expect(view(page).locator('[data-cb-attaches] [data-cb-findfor]')).toBeVisible();
    await expect(view(page).locator('[data-cb-attaches] [data-cb-attachpick]')).toHaveCount(0);
    await view(page).locator('[data-cb-remove]').click();
    await pal(page, 'postgresql');
    await named(page, 'postgresql').click();
    await view(page).locator('[data-cb-addbackup]').click();
    const m = view(page).locator('.cb-side select[name="p.method"]');
    await expect(m).toHaveValue('databaseNative');
    await expect(m.locator('option[value="databaseNative"]')).toHaveText(/recommended/);
  });

  test('[UC-SERVICE-BUILD] edge: r5 M7 r4 C4: the panel shows no raw keys, a plain heading and each variable the app gets with an example', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'cache');
    await named(page, 'cache').click();
    await expect(view(page).locator('.cb-side fieldset[data-schemaform]')).toBeVisible();
    await expect(view(page).locator('.cb-side'), 'no raw key beside a label').not.toContainText(/evictionPolicy|memoryMiB/);
    await view(page).locator('[data-cb-back]').click();
    await view(page).locator(`[data-cb-conn="${SVC} uses cache"]`).click();
    await expect(view(page).locator('.cb-side h2')).not.toContainText(/Connection (uses|calls)/);
    await expect(view(page).locator('[data-cb-conn-vars] li').first(), 'a variable in code with an example value').toContainText('=', { timeout: 15_000 });
  });
  // ── phase 3: public addresses, where a route serves and where the other end runs ──
  test('[UC-SERVICE-BUILD] edge: r5 B4: a route through a gateway shows its public address in each environment, under the gateway\'s base domain', async ({ page }) => {
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it;
    // the gateway page's Route a service through this gateway (?through=) still draws the route, and Review says the finding
    await open(page, `${build(SVC)}&through=edge-gateway`); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-pubaddr]')).toBeVisible({ timeout: 15_000 });
    // http-route's host is tunable, so environments that share a cluster each answer at their own address
    await expect(view(page).locator('[data-cb-addr="test"] input'), 'an editable address in test').toHaveValue(`${SVC}.test.apps.example.io`, { timeout: 15_000 });
    await expect(view(page).locator('[data-cb-addr="prod"] input'), 'and its own in prod').toHaveValue(`${SVC}.prod.apps.example.io`);
    const d = await review(page);
    await expect(d.locator('[data-cf-note]').filter({ hasText: 'answers at' }).first()).toContainText('.apps.example.io/');
    await d.locator('summary', { hasText: 'Show the change' }).click();
    await expect(d, 'never a host with no domain').not.toContainText(`${SVC}.edge-gateway`);
    // and the gateway's own page says its base domain
    await open(page, '#/services/edge-gateway');
    await expect(view(page).locator('[data-svc-basedomain]')).toHaveText('base domain apps.example.io', { timeout: 20_000 });
  });

  // cold test 11 B2: one validator for the review and the status: the route the review plans publishes a valid contract,
  // and its reload draws it as the one connection it was drawn as, never a raw http-route block beside it (C13)
  test('[UC-SERVICE-BUILD] edge: r11 B2 C13: a route through a shared gateway publishes a contract the status calls valid', async ({ page }) => {
    // R12-07 (RC86): edge-gateway's certificate covers none of the service's addresses, so the Add list does not offer it;
    // the gateway page's Route a service through this gateway (?through=) still draws the route, and Review says the finding
    await open(page, `${build(SVC)}&through=edge-gateway`); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await expect(view(page).locator('[data-cb-addr="test"] input')).toHaveValue(`${SVC}.test.apps.example.io`, { timeout: 15_000 });
    const d = await review(page);
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]'), 'the review plans it').toBeVisible({ timeout: 20_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await go(page, `#/services/${SVC}`);
    await expect(view(page).locator('.strip4')).toContainText('Contract valid', { timeout: 20_000 });
    await expect(view(page), 'what the review planned is valid after the publish').not.toContainText(/not valid at|structurally invalid|Contract valid\s*Problem/i);
    await go(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await expect(room(page).locator('.iso-n[data-name^="http-route-edge-gateway"]'), 'no raw route block').toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: r5 phase 1: a route says its gateway\'s sign-off once, under Who publishes', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'http-route');
    await named(page, 'http-route').click();
    await view(page).locator('.cb-side select[name="p.gateway"]').selectOption('edge-gateway', { force: true });
    await expect(view(page).locator('[data-cb-addr="test"] input')).toHaveValue(`${SVC}.test.apps.example.io`, { timeout: 15_000 });
    await view(page).locator('.cb-side select[name="p.visibility"]').selectOption('public', { force: true });
    const d = await review(page);
    await expect(d.locator('[data-cf-who]')).toContainText('who do not need to sign');
    await expect(d.locator('[data-cf-note]'), 'the notes leave the sign-off to Who publishes').not.toContainText('who do not need to sign');
  });

  test('[UC-SERVICE-BUILD] edge: r4 C11: the service page says which environments a route serves and where people open it', async ({ page }) => {
    await open(page, '#/services/bookings-api');
    const row = view(page).locator('#svc-infra li', { has: page.locator('a', { hasText: /^edge-gateway$/ }) });
    await expect(row.locator('.s')).toContainText('serves dev and staging', { timeout: 20_000 });
    await expect(row.locator('.s')).toContainText('https://bookings-api.apps.example.io/');
  });

  test('[UC-SERVICE-BUILD] edge: r5 rule c: connecting to a service that runs in none of the service\'s environments warns at once with the fix', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cb-pq]').fill('bookings-search');
    // R6-36 (RC70): a click on a service to call connects it, so the warning comes with the click
    await view(page).locator('[data-cb-palsvc="bookings-search"]').click();
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`bookings-search runs only in dev and staging and ${SVC} in test and prod: this connection reaches nothing until they share an environment. Ask team bookings to run bookings-search in test and prod.`, { timeout: 15_000 });
  });

  test('[UC-SERVICE-BUILD] edge: r5 rule b: after a publish the builder, the service page and Delivery name the same next step with the same link', async ({ page }) => {
    await open(page, build(SVC)); await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 });
    await pal(page, 'cache');
    const d = await review(page);
    await publishes(page, d.locator('[data-cf-publish]'));
    const res = view(page).locator('[data-cf-next]');
    await expect(res).toBeVisible({ timeout: 30_000 });
    // a person approves every change of payments-webhooks: once the promoter asks, the result names that decision
    await expect(res, 'the builder names the decision that delivers it').toHaveAttribute('title', /^Next: approve \d+\.\d+\.\d+ into test\.$/, { timeout: 60_000 });
    const href = (await res.getAttribute('href'))!, text = (await res.getAttribute('title'))!, act = (await res.innerText()).replace(/^Next: /, '');
    expect(text, 'the builder names the next step').toMatch(/^Next: /);
    // #706 4.1: the service page says it once, as its header's one primary (no Next line beside it)
    await go(page, `#/services/${SVC}`);
    await expect(view(page).locator('.ph-actions .btn.primary'), 'the service page has one primary').toHaveCount(1, { timeout: 20_000 });
    await expect(view(page).locator('.ph-actions [data-svc-decide]'), 'its primary takes the same step').toHaveAttribute('data-href', href);
    await expect(view(page).locator('[data-next-step]'), 'and no Next line repeats it').toHaveCount(0);
    for (const [where, h] of [['Delivery', '#/delivery/published']] as const) {
      await go(page, h);
      const n = view(page).locator('[data-next-step]').filter({ hasText: text });
      await expect(n, `${where} says the same next step`).toHaveCount(1, { timeout: 20_000 });
      await expect(n.locator('[data-next-act]'), `${where} links to the same place with the same words`).toHaveAttribute('href', href);
      await expect(n.locator('[data-next-act]')).toHaveText(act);
    }
  });

  test('[UC-SERVICE-BUILD] edge: r4 C3 r5 C6: the decision page, the service page and the Stage list the same gates for one change', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    // the service page's ladder strip: the gates on the step into prod, where a change of payments-webhooks waits
    const chip = view(page).locator('.svc-lad .lad-gate').last();
    await expect(chip).toBeVisible({ timeout: 20_000 });
    const gates = (await chip.getAttribute('data-gates'))!.split(' '), count = (await chip.getAttribute('data-checks'))!;
    expect(gates.length, 'more than one gate applies').toBeGreaterThan(1);
    // one figure, one place (0f2dfdef82): the chip says "gates", its tooltip counts the same gates
    await expect(chip, 'its words name the gates, uncounted').toContainText('gates');
    await expect(chip, 'its tooltip counts the same gates').toHaveAttribute('title', new RegExp(`\\b${gates.length} gates\\b`));
    // cold test 15 (r14 M14): the header's Approve approves; the decision page opens from its address
    await go(page, (await view(page).locator('.ph [data-svc-decide]').getAttribute('data-href'))!);
    await expect(view(page).locator('h1')).toHaveText(/ to prod$/, { timeout: 20_000 });
    const list = (p: Page) => view(p).locator('.checklist');
    await expect(list(page).locator('[data-check]').first()).toBeVisible({ timeout: 20_000 });
    expect(await list(page).locator('[data-check]').evaluateAll((L) => L.map((x) => x.getAttribute('data-check'))), 'the decision lists the gates the strip counts').toEqual(gates);
    await expect(list(page).locator('[data-checks]'), 'under the same count').toHaveAttribute('data-checks', count);
    await go(page, `#/stages/${SVC}/prod`);
    await expect(list(page).locator('[data-check]').first()).toBeVisible({ timeout: 20_000 });
    expect(await list(page).locator('[data-check]').evaluateAll((L) => L.map((x) => x.getAttribute('data-check'))), 'the Stage lists the same gates').toEqual(gates);
    await expect(list(page).locator('[data-checks]')).toHaveAttribute('data-checks', count);
    await expect(list(page).locator('[data-tri]').first(), 'each with its result').toHaveAttribute('data-tri', /OK|Problem|Can't tell/);
  });
});
