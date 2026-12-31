// The CRUD journeys (#600 M13c3): one functional journey per create, read, update and delete cell of the crud section of
// internal/cli/testdata/model_parity.yaml that a dashboard control serves. Each opens the control, changes something,
// plans it through the kernel, reads the plan (the diff) and publishes or cancels. TestCRUDMatrix holds each cell's
// journey literal, so a renamed test here fails the matrix.
import { type Page, type Locator } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { test, expect, open, view, api, settled, fx, inMore, publishes, acceptGates, signInAgain, offerFromInterface, LIVE } from './lib';

const dlg = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const closes = async (page: Page) => { await dlg(page).locator('[data-dclose]').last().click(); await expect(page.locator('[role=dialog]:visible, dialog[open]')).toHaveCount(0); };
// a plan the dialog shows: the declarations it publishes, never a refusal
const planShows = async (scope: Locator, text: string | RegExp) => {
  await expect(scope.locator('[data-cf-impact]').or(scope.locator('[role=alert]')).first(), 'the kernel answers the plan').toBeVisible({ timeout: 15_000 });
  // the change as YAML is folded under Review and publish: open it
  const fold = scope.locator('summary', { hasText: 'Show the change (YAML)' });
  if (await fold.count()) await fold.first().click();
  await expect(scope.locator('[role=alert]'), 'the kernel planned it with no refusal').toHaveCount(0);
  await expect(scope.locator('pre.code').first(), 'the plan shows the declarations it publishes').toContainText(text);
};
// pick(scope, label, option): choose an option of a select, drawn as the kit's combobox (the native select under it is hidden)
const pick = async (page: Page, scope: Locator, label: string | RegExp, option: RegExp) => {
  const c = scope.getByLabel(label).filter({ visible: true }).first();
  const lb = await c.getAttribute('aria-controls');
  await c.click();
  await page.locator(lb ? `[id="${lb}"] [role=option]` : '[role=option]:visible').filter({ hasText: option }).first().click();
};
// a delete-lifecycle dialog planned: its steps, its impact and the publish button the plan enables
const delPlanned = async (page: Page, button: RegExp) => {
  const d = dlg(page);
  await expect(d.locator('.del-steps'), 'the dialog walks Plan, Impact, Confirm and Publish').toContainText('Plan');
  await expect(d.getByRole('button', { name: button }).or(d.locator('[role=alert]')).first(), 'the kernel answers the plan').toBeVisible({ timeout: 15_000 });
  await expect(d.locator('[role=alert]'), 'the kernel planned it with no refusal').toHaveCount(0);
  await expect(d.getByRole('button', { name: button }), 'the reviewed plan can be published').toBeEnabled({ timeout: 15_000 });
};
const SVC = fx('payments-service');
const OFFER = 'postgresql';
const GP = 'http-service';

// otherTeam: a team Pacto reads that is not the field's value now, picked from the owner field's list (one picker, fed
// from the fleet: a team that does not exist is refused)
// the team field lists the owners once the fleet's read lands (EntityPick reads it when the dialog opens)
const otherTeam = async (d: Locator) => { const f = d.locator('[data-owf="team"]'); const cur = await f.inputValue(); await expect.poll(() => d.locator('[data-entity-fld="team"] + datalist option').count()).toBeGreaterThan(1); const vs = await d.locator('[data-entity-fld="team"] + datalist option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value)); const t = vs.find((v) => v !== cur)!; await f.fill(t); return t; };

test.describe('CRUD: offerings and golden paths', () => {
  test('[UC-OFFER-AUTHOR] happy: Edit on an offering plans its next version with the new summary', async ({ page }) => {
    // one ownership rule (builder round 10 C23, cold test 11 B5): alice, outside team platform, proposes the change to it
    await open(page, `#/build/offer/${OFFER}`);
    await expect(page.locator(`[data-owedit="offering:${OFFER}"]`), 'Change owner proposes for a person outside the owning team').toHaveAttribute('data-propose', '1');
    await open(page, `#/build/offer/${OFFER}`, { as: 'pat' }); // team platform owns it (builder round 10 C23: one ownership rule)
    await inMore(page, `[data-owedit="offering:${OFFER}"]`);
    const d = dlg(page);
    await expect(d).toContainText(`Change owner ${OFFER}`);
    await expect(d.locator('[data-cf-review]'), 'nothing changed yet').toBeDisabled();
    await d.locator('[data-owf="summary"]').fill('Managed PostgreSQL, edited by e2e');
    await d.locator('[data-cf-review]').click();
    await planShows(d, 'Managed PostgreSQL, edited by e2e');
    await expect(d, 'the CLI path is the same plan').toContainText(`pacto block plan offering/${OFFER} --set 'service.summary=`);
    // the edit ends in the dashboard, as Deprecate and the adapter binding do: published as you, or a draft a person accepts
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(d.locator('[role=status]').last()).toContainText(/is published|Saved .* as a draft/, { timeout: 15_000 });
    await closes(page);
  });
  // cold test 2, M10 (maintainer decision): a block publish asks for a fresh sign-in the way declare and golden-path
  // create do; Cancel brings the review back and sends nothing, Sign in again publishes
  test('[UC-OFFER-AUTHOR] edge: Publish asks you to sign in again first, and cancelling it publishes nothing (M10)', async ({ page }) => {
    await open(page, `#/build/offer/${OFFER}`, { as: 'pat' }); // team platform owns it (builder round 10 C23: one ownership rule)
    await page.evaluate(() => { const w = window as unknown as { __pubs: number; fetch: typeof fetch }; const f = w.fetch; w.__pubs = 0; w.fetch = (i, o) => { if (/\/api\/block\/publish/.test(typeof i === 'string' ? i : (i as Request).url)) w.__pubs++; return f(i, o); }; });
    const pubs = () => page.evaluate(() => (window as unknown as { __pubs: number }).__pubs);
    await inMore(page, `[data-owedit="offering:${OFFER}"]`);
    const d = dlg(page);
    await d.locator('[data-owf="summary"]').fill('Managed PostgreSQL, signed again by e2e');
    await d.locator('[data-cf-review]').click();
    await planShows(d, 'Managed PostgreSQL, signed again by e2e');
    await d.locator('[data-cf-publish]').click();
    const s = page.locator('#pacto-signin');
    await expect(s, 'the publish asks for a fresh sign-in first').toBeVisible({ timeout: 10_000 });
    await expect(s.locator('h2'), 'it says what it signs (cold test 5 C10)').toHaveText('Sign in again to sign this revision');
    await expect(d.locator('#pacto-signin'), 'inside the dialog that asked, never on top of it').toBeVisible();
    await s.getByRole('button', { name: 'Cancel' }).click();
    await expect(dlg(page).locator('[data-cf-publish]'), 'the review comes back, ready to publish').toBeEnabled();
    await expect(dlg(page).locator('[data-cf-result]'), 'nothing was published').toHaveCount(0);
    expect(await pubs(), 'no publish call was sent').toBe(0);
    await publishes(page, dlg(page).locator('[data-cf-publish]'));
    await expect(dlg(page).locator('[role=status]').last()).toContainText(/is published|Saved .* as a draft/, { timeout: 15_000 });
    expect(await pubs(), 'one publish, after the sign-in').toBe(1);
  });
  test('[UC-GP-ACCEPT] happy: Edit on a golden path plans its next version with a new owner team', async ({ page }) => {
    await open(page, `#/build/golden-paths/${GP}`, { as: 'pat' });
    await inMore(page, `[data-owedit="golden-path:${GP}"]`);
    const d = dlg(page);
    await expect(d).toContainText(`Change owner ${GP}`);
    const t = await otherTeam(d);
    await d.locator('[data-cf-review]').click();
    await planShows(d, t);
    await closes(page);
  });
  test('[UC-GP-ACCEPT] edge: Delete golden path plans the delete and names who it affects before anything publishes', async ({ page }) => {
    await open(page, `#/build/golden-paths/${GP}`, { as: 'pat' });
    await inMore(page, `[data-del="mgp:${GP}"]`);
    const d = dlg(page);
    await expect(d).toContainText(`Delete golden path ${GP}`);
    await expect(d, 'the impact names the services created from it').toContainText('Services created from it');
    // the kernel deletes it only when it reads everything that uses it: the demo's fleet is read in part (a pending
    // cluster), so it refuses with its code and publishes nothing; with every use read, the delete publishes
    // the plan's answer: Publish enabled once planned, or the refusal with its code (a disabled Publish while it plans is neither)
    const pub = d.locator('[data-cf-publish]:enabled'), refused = d.locator('[data-tri="Problem"][data-code]');
    await expect(pub.or(refused).first(), 'the plan, or the refusal with its code').toBeVisible({ timeout: 15_000 });
    if (!(await refused.count())) { await publishes(page, pub); await expect(d.locator('[role=status]').last()).toContainText(/is published|Saved .* as a draft/, { timeout: 15_000 }); }
    else { await expect(refused.first(), 'the refusal keeps its code for tools, never as text').toHaveAttribute('data-code', /GoldenPathInUse|BlockInUse/); await closes(page); }
  });
});

// An interface and an adapter (#600 M15b): Import is the create, the page the read, Edit the next version's summary or
// owner, and Retire and Delete the lifecycle ends, each a kernel plan. The demo tab copies nothing into a registry, so an
// import answers its refusal with the code; the live dashboard imports what a trusted publisher signed.
test.describe('CRUD: interfaces and adapters', () => {
  const imports = async (page: Page, hash: string, kind: 'interface' | 'adapter') => {
    // Build's Create holds the one Import of each kind (#600 M15l D3); the catalog tab and the interface page link to it
    await open(page, hash, { as: 'pat' }); // team platform imports (flow audit C1)
    // W3 P3: the catalog's one Add from a reference opens each import, the address naming its kind
    if (await view(page).locator(`[data-cat-import="${kind}"]`).count()) await view(page).locator(`[data-cat-import="${kind}"]`).first().click();
    // the link lands on Build > Offer something with ?import=<kind>, which opens the Import dialog itself (#600 M16 phase 9)
    const d = dlg(page);
    await expect(d).toContainText(`Import an ${kind}`);
    await expect(d).toContainText(`Import an ${kind}`);
    // R5-04 (RC50): the import plans and publishes through the one Review and publish (ChangeFlow)
    await expect(d.locator('[data-cf-review]'), 'nothing to plan before a reference').toBeDisabled();
    await d.locator('[data-icref]').fill(`ghcr.io/acme/e2e/${kind}s/postgresql@sha256:${'a'.repeat(64)}`);
    await d.locator('[data-cf-review]').click();
    await expect(d.locator('[data-cf-verdict]').or(d.locator('[data-tri="Problem"][data-code]')).first(), 'the plan, or the refusal with its code').toBeVisible({ timeout: 15_000 });
    await expect(d, 'the CLI path is the same plan').toContainText(`pacto block plan ${kind}/<name> --start import:ghcr.io/acme/e2e/`);
    await closes(page);
  };
  test('[UC-INTERFACES] happy: Import an interface plans the copy by digest from the catalog', async ({ page }) => {
    await imports(page, '#/build/catalog?import=interface', 'interface');
  });
  test('[UC-INTERFACES] edge: Import an adapter where an offering implements the interface plans the copy and names who signs it', async ({ page }) => {
    await imports(page, '#/build/offer/postgresql/interface', 'adapter');
  });
  // an interface and its adapters are edited where an offering implements them, in How it is built on Build's page of it
  // (#600 M16 phases 9 and 13b-2)
  for (const [kind, hash] of [['interface', '#/build/offer/postgresql/interface'], ['adapter', '#/build/offer/postgresql/adapter']] as const) {
    test(`[UC-INTERFACES] happy: Edit on an ${kind} plans its next version with the new summary`, async ({ page }) => {
      await open(page, hash, { as: 'pat' });
      // R18-17: an adapter's owner and lifecycle sit in its row's detail
      if (kind === 'adapter') await view(page).locator('[data-impl-adapters] details > summary').first().click();
      await view(page).locator(`[data-owedit^="${kind}:"]`).first().click();
      const d = dlg(page);
      await expect(d).toContainText('Change owner');
      await d.locator('[data-owf="summary"]').fill(`An ${kind} edited by e2e`);
      await d.locator('[data-cf-review]').click();
      await planShows(d, `An ${kind} edited by e2e`);
      await expect(d, 'the CLI path is the same plan').toContainText(`pacto block plan ${kind}/`);
      await closes(page);
    });
    test(`[UC-INTERFACES] edge: Delete on an ${kind} names what uses it before anything publishes`, async ({ page }) => {
      await open(page, hash, { as: 'pat' });
      if (kind === 'adapter') await view(page).locator('[data-impl-adapters] details > summary').first().click();
      await view(page).locator(`[data-canon="${kind}"] button[aria-label^="More actions"]`).first().click();
      // the menu holds the lifecycle ends and the way to the audit trail
      await expect(page.locator(`[data-del^="retire-${kind}:"]:visible`), `Retire ${kind} is in the menu`).toHaveCount(1);
      await expect(page.getByRole('menuitem', { name: 'Show in Audit log' }).filter({ visible: true })).toHaveCount(1);
      await page.locator(`[data-del^="${kind}:"]:visible`).first().click(); // the menu opens over the page
      const d = dlg(page);
      await expect(d).toContainText(`Delete ${kind}`);
      await expect(d, 'the impact names what uses it').toContainText(kind === 'interface' ? 'Offerings and adapters that use it' : 'Offerings that bind it');
      const pub = d.locator('[data-cf-publish]:enabled'), refused = d.locator('[data-tri="Problem"][data-code]');
      await expect(pub.or(refused).first(), 'the reviewed plan, or the refusal with its code').toBeVisible({ timeout: 15_000 });
      if (!(await pub.count())) await expect(refused.first()).toHaveAttribute('data-code', /BlockInUse|ArgumentInvalid|RegistryUnreadable/);
      await closes(page);
    });
  }
});

// An agent's draft (#600 M15b): an agent connected to the shared /mcp with the authoring scope plans drafts (create); they
// wait in Needs you (read), Review and publish plans each again for the person (update) and Withdraw closes it (delete).
test.describe('CRUD: agent drafts', () => {
  test('[UC-AGENT-DRAFTS] edge: Connect an agent with the authoring scope says its plans wait as drafts for a person', async ({ page }) => {
    await open(page, '#/delivery');
    await page.locator('#user-btn').click();
    await page.locator('#user-menu').getByRole('menuitem', { name: 'Connect an agent' }).click();
    const d = dlg(page);
    await d.locator('[data-cnscope="authoring"]').click();
    await expect(d, 'an authoring agent drafts; a person signs').toContainText('Narrows to drafts and contract edits; signing and approvals stay with a person.');
    await closes(page);
  });
  test('[UC-AGENT-DRAFTS] happy: a draft row opens its object, which lists it under Pending drafts (M15l)', async ({ page }) => {
    // an agent's draft is a Review item on Home (#600 M16 phase 8: Delivery's To decide holds promotions only) of a person
    // who may publish it: the seeded draft is an offering, which team platform publishes (cold test 12 B8)
    await open(page, '#/?show=all', { as: 'pat' });
    await expect(view(page).locator('#me-queue [data-att]').first()).toBeVisible({ timeout: 20_000 });
    const more = view(page).locator('#me-queue').getByRole('button', { name: /^Show (\d+ more|all \d+)\b/ }).first();
    for (let i = 0; i < 4 && (await more.isVisible()); i++) await more.click();
    const row = view(page).locator('#me-queue [data-act^="draft-publish:"]').first();
    const id = (await row.getAttribute('data-act'))!.slice('draft-publish:'.length);
    const drafts = (await api(page, 'GET', '/api/block/drafts')).body?.drafts ?? [];
    const d = drafts.find((x: { id: string }) => x.id === id) as { kind: string; name?: string };
    const PAGE: Record<string, string> = { service: 'services', offering: 'build/offer', 'golden-path': 'build/golden-paths', interface: 'interfaces', adapter: 'adapters' };
    await open(page, d.name && PAGE[d.kind] ? `#/${PAGE[d.kind]}/${encodeURIComponent(d.name)}` : '#/build', { as: 'pat' });
    // every open() boots a new engine, whose seeded drafts take new ids: the strip names the same object's draft
    const strip = view(page).locator('.pend-drafts');
    await expect(strip).toContainText('Pending drafts');
    await expect(strip).toContainText(`${d.kind}${d.name ? ' ' + d.name : ''}`);
    await expect(strip).toContainText("An agent's draft, planned by");
    await expect(strip.locator('[data-act^="draft-publish:"]').first()).toBeVisible();
    await expect(strip.locator('[data-act^="draft-withdraw:"]').first()).toBeVisible();
  });
  test('[UC-AGENT-DRAFTS] happy: Withdraw closes an agent draft so nobody publishes it', async ({ page }) => {
    // the object's Pending drafts strip withdraws it (the s3-bucket offering an agent drafted in the demo)
    await open(page, '#/build/offer/s3-bucket');
    const w = view(page).locator('.pend-drafts [data-act^="draft-withdraw:"]').first();
    const id = (await w.getAttribute('data-act'))!.slice('draft-withdraw:'.length);
    await w.click();
    const d = dlg(page);
    await expect(d, 'withdrawing shows what will happen first').toContainText('The draft closes; nobody publishes it');
    await acceptGates(d);
    await d.locator('[data-confirm]').click();
    await expect.poll(async () => ((await api(page, 'GET', '/api/block/drafts')).body?.drafts ?? []).some((x: { id: string }) => x.id === id), { message: 'the draft left the pending list', timeout: 15_000 }).toBe(false);
  });
});

test.describe('CRUD: a service owner and its contact routes', () => {
  const openOwner = async (page: Page) => {
    await open(page, `#/services/${SVC}`);
    await inMore(page, `[data-owedit="service:${SVC}"]`);
    await expect(dlg(page)).toContainText(`Change owner ${SVC}`);
    return dlg(page);
  };
  test('[UC-OWNERS] happy: Edit owner reassigns the team and plans the service\'s next version', async ({ page }) => {
    const d = await openOwner(page);
    await expect(d, 'the one owner dialog').toContainText('Change owner');
    const t = await otherTeam(d);
    await d.locator('[data-cf-review]').click();
    await planShows(d, t);
    await closes(page);
  });
  test('[UC-OWNERS] happy: + Add a contact route plans the service\'s next version with the new route', async ({ page }) => {
    const d = await openOwner(page);
    const n = await d.locator('[data-owrm]').count();
    await d.locator('[data-owadd]').click();
    await d.locator(`[data-owc="value:${n}"]`).fill('https://chat.example.com/e2e-route');
    await d.locator('[data-cf-review]').click();
    await planShows(d, 'https://chat.example.com/e2e-route');
    await closes(page);
  });
  test('[UC-OWNERS] edge: changing a contact route plans the service\'s next version with the changed value', async ({ page }) => {
    const d = await openOwner(page);
    await d.locator('[data-owc="value:0"]').fill('changed-e2e@example.com');
    await d.locator('[data-cf-review]').click();
    await planShows(d, 'changed-e2e@example.com');
    await closes(page);
  });
  test('[UC-OWNERS] edge: removing a contact route plans the service\'s next version without it', async ({ page }) => {
    const d = await openOwner(page);
    const gone = await d.locator('[data-owc="value:0"]').inputValue();
    await d.locator('[data-owrm="0"]').click();
    await d.locator('[data-cf-review]').click();
    await d.locator('summary', { hasText: 'Show the change (YAML)' }).click({ timeout: 15_000 });
    await expect(d.locator('pre.code').first()).toBeVisible({ timeout: 15_000 });
    await expect(d.locator('[role=alert]')).toHaveCount(0);
    await expect(d.locator('pre.code').first(), 'the next version drops the route').not.toContainText(gone);
    await closes(page);
  });
});

// The gate on a step, edited on Path to production (#600 M16 phase 9: Delivery opens the same panel read-only): the
// step's diamond opens its checks, a check opens with its rule and Edit gate edits it in place, into the shared draft
const buildGate = async (page: Page, type: string, as = 'pat') => { // the platform team plans the map; alice only asks (MapReview)
  await open(page, '#/build/path', { as });
  await view(page).locator('[data-mgate$=">prod"]').first().click();
  await view(page).locator(`.mt-card [data-gopen$="|${type}"]`).first().click();
  const card = view(page).locator('.mt-card');
  await expect(card, 'the gate opens its panel').toContainText('Set in');
  return card;
};
const openGate = async (page: Page) => buildGate(page, 'readiness');
// each Continue of a create flow waits for the next step to draw
const cont = async (page: Page, n: number) => {
  for (let i = 0; i < n; i++) {
    const at = Number(new URL(page.url()).hash.match(/step=(\d)/)?.[1] ?? 1);
    await view(page).locator(`[data-cfnext="${at}"]`).click();
    await expect(page).toHaveURL(new RegExp(`step=${at + 1}`));
  }
};
// the sticky unsaved changes bar every Build page draws opens the Review and publish drawer; Discard ends the draft
const review = async (page: Page) => { await page.locator('[data-bk-bar] [data-cf-review]').click(); const d = page.locator('[data-cf-drawer]'); await expect(d).toBeVisible(); return d; };
const discard = async (page: Page) => { const keep = page.locator('[data-cf-drawer] [data-cf-keep]'); if (await keep.count()) await keep.click(); await page.locator('[data-bk-discard]').click(); await expect(page.locator('[data-bk-bar]')).toHaveCount(0); };
const noProblem = (d: Locator) => expect(d.locator('[data-tri="Problem"]'), 'the draft plans with no refusal').toHaveCount(0, { timeout: 15_000 });

test.describe('CRUD: gates', () => {
  test('[UC-PROMOTE] happy: Edit gate opens the rule prefilled and a new threshold goes into the draft the unsaved changes bar plans', async ({ page }) => {
    const d = await openGate(page);
    await d.locator('[data-gedit]').click();
    const min = d.locator('[data-grmin="g"]');
    await expect(min, 'the rule the step states is prefilled').not.toHaveValue('');
    await min.fill('95');
    await d.locator('[data-gr-save="g"]').click();
    await expect(d.locator('[role=status]').filter({ hasText: 'in this draft' })).toBeVisible();
    const r = await review(page);
    await expect(r, 'the drawer names the check it changes').toContainText(/(Change|Set) the readiness minimum check /);
    await noProblem(r);
    await expect(r.locator('[data-cf-publish]'), 'the reviewed plan can be sent').toBeEnabled({ timeout: 15_000 });
    await discard(page);
  });
  test('[UC-PROMOTE] edge: Remove from this step takes the gate off in the draft and Review and publish plans the map without it', async ({ page }) => {
    // the gate block itself, opened on Path to production: each step it is on has its Remove, into the shared draft
    await open(page, '#/build/path?focus=gb:waves', { as: 'pat' });
    const rm = view(page).locator('.mt-card [data-grm]').first();
    await rm.click();
    await expect(view(page).locator('.mt-card [role=status]'), 'the removal stays a draft').toContainText('in this draft');
    const r = await review(page);
    await expect(r, 'What changes names the gate leaving its step').toContainText(/Remove gate waves from /);
    await noProblem(r);
    await discard(page);
  });
});

test.describe('CRUD: settings rows', () => {
  test('[UC-AGENT] happy: Edit on an agent access opens its form prefilled and plans its next version', async ({ page }) => {
    await open(page, '#/settings/agents', { as: 'pat' }); // team platform changes agent access (flow audit C1)
    await view(page).locator('[data-agedit="read-only"]').click();
    await expect(page).toHaveURL(/goal=agent/);
    await expect(view(page), 'the form edits the published agent access').toContainText('Editing');
    await cont(page, 1);
    const env = view(page).locator('[data-cfagenv]').first();
    await env.click();
    await cont(page, 2);
    await expect(view(page).locator('[data-cfchanged]'), 'the plan names the keys it changes').toContainText(/Changes \S/, { timeout: 15_000 });
    await view(page).locator('[data-cfstopedit]').click();
  });
  test('[UC-AGENT] edge: Revoke on an agent access plans it and asks a person to confirm (D-202)', async ({ page }) => {
    await open(page, '#/settings/agents', { as: 'pat' });
    await view(page).locator('[data-del="agent-scope:authoring"]').click();
    const dlg = page.getByRole('dialog');
    await expect(dlg.locator('.callout.err'), 'the kernel plans a revocation: nothing uses a grant').toHaveCount(0);
    await expect(dlg.getByRole('button', { name: 'Confirm: revoke agent access', exact: true }), 'a person requests it once planned (Check, Confirm, Sign and Done)').toBeEnabled({ timeout: 15_000 });
    await dlg.getByRole('button', { name: 'Close' }).click();
  });
  test('[UC-AGENT] edge: Revoke one identity plans the agent access without it and leaves the others', async ({ page }) => {
    await open(page, '#/settings/agents', { as: 'pat' });
    const row = view(page).locator('li.src-i').filter({ has: page.locator('b', { hasText: /^read-only$/ }) });
    await row.locator('button[aria-label="More actions"]').click();
    await page.locator('[data-del="agent-id:read-only|agent:copilot@example.com"]:visible').click();
    const dlg = page.getByRole('dialog');
    await expect(dlg, 'the impact says the other identities keep the scope').toContainText('the other identities keep them');
    await expect(dlg.locator('.callout.err'), 'the kernel plans the narrowed grant').toHaveCount(0);
    await expect(dlg.getByRole('button', { name: 'Confirm: revoke copilot@example.com', exact: true }), 'a person requests it once planned (Check, Confirm, Sign and Done)').toBeEnabled({ timeout: 15_000 });
    await dlg.getByRole('button', { name: 'Close' }).click();
  });
  const badges = async (page: Page, v: string) => {
    await open(page, '#/settings?open=owners', { as: 'pat' });
    const f = view(page).locator('#set-dashboard-badges');
    await f.fill(v); await f.blur();
    await expect(view(page).locator('#set-pend'), 'the change waits in the pending card').toContainText('dashboard.badges');
  };
  const previews = async (page: Page, has: string, hasNot?: string) => {
    // R5-04 (RC50): the settings change opens the one Review and publish (ChangeFlow)
    await view(page).locator('#set-pend [data-cf-review]').click();
    const p = view(page).locator('#set-pend');
    await expect(p.locator('[data-cf-verdict]'), 'the kernel planned it').toBeVisible({ timeout: 15_000 });
    await expect(p.locator('[data-tri="Problem"]'), 'the kernel planned it with no refusal').toHaveCount(0);
    await expect(p.locator('.cf-sents'), 'the review names the key it changes').toContainText('dashboard.badges');
    await p.locator('summary').filter({ hasText: 'Show the change' }).click();
    await expect(p.locator('pre.code')).toContainText(has);
    if (hasNot) await expect(p.locator('pre.code')).not.toContainText(hasNot);
    return p;
  };
  test('[UC-REPO-BADGE] happy: adding a service to Public badges plans the settings version and confirms before it publishes', async ({ page }) => {
    await badges(page, `service:${SVC}`);
    const p = await previews(page, `service:${SVC}`);
    await expect(p.locator('[data-cf-signs]'), 'publishing asks for a fresh sign-in').toBeVisible();
    await expect(p.locator('[data-cf-publish]'), 'the reviewed plan can be published').toBeEnabled();
    await p.locator('[data-cf-keep]').click();
  });
  test('[UC-REPO-BADGE] edge: changing Public badges plans the new list', async ({ page }) => {
    await badges(page, `service:${SVC}`);
    await badges(page, `service:${SVC}, team:payments`);
    await previews(page, 'team:payments');
  });
  test('[UC-REPO-BADGE] edge: removing a service from Public badges plans the list without it', async ({ page }) => {
    await badges(page, `service:${SVC}, team:payments`);
    const f = view(page).locator('#set-dashboard-badges');
    await f.fill('team:payments'); await f.blur();
    await previews(page, 'team:payments', `service:${SVC}`);
    await view(page).locator('#set-pend [data-cf-keep]').click();
    await view(page).locator('[data-setdiscard]').click();
    await expect(view(page).locator('#set-pend'), 'Discard leaves the settings as published').toHaveCount(0);
  });
});

test.describe('CRUD: data sources and producers', () => {
  const SRC = 'k8s-production-mesh';
  test('[UC-CONNECT-SOURCE] happy: Edit on a source opens its connect form prefilled and plans its next version', async ({ page }) => {
    await open(page, `#/sources/${SRC}`);
    await view(page).locator('[data-srcedit]').click();
    await expect(view(page).locator('h1')).toHaveText(`Edit ${SRC}`);
    await view(page).locator('[data-next]').click();
    await expect(view(page).locator('[role=alert]'), 'the kernel planned it with no refusal').toHaveCount(0, { timeout: 15_000 });
    await expect(view(page).locator('[data-cf-publish]'), 'the reviewed plan can be published').toBeVisible({ timeout: 15_000 });
    // R6-12: the one review's way back is Keep editing
    await view(page).locator('[data-cf-keep]').click();
    await expect(view(page).locator('[data-next]')).toBeVisible();
  });
  test('[UC-CONNECT-SOURCE] edge: Disconnect plans the delete and shows what only the source showed becomes unknown', async ({ page }) => {
    await open(page, `#/sources/${SRC}`, { as: 'pat' });
    await inMore(page, `[data-del="source:${SRC}"]`);
    const d = dlg(page);
    await expect(d).toContainText(`Disconnect ${SRC}`);
    await expect(d, 'the impact says what becomes unknown').toContainText('becomes unknown');
    // the kernel deletes a source only when it reads everything that uses it: a partial fleet refuses with the code
    await expect(d.locator('[data-refusal]').or(d.getByRole('button', { name: /^Request: disconnect$/ })).first()).toBeVisible({ timeout: 15_000 });
    await closes(page);
  });
  const producers = async (page: Page) => { await open(page, '#/build/catalog?open=producers', { as: 'pat' }); /* round 7: the producers live in Build > The catalog */ await expect(view(page).locator('[data-predit]').first()).toBeVisible({ timeout: 15_000 }); };
  test('[UC-CONNECT-SOURCE] happy: the producers Pacto installs list with their reference', async ({ page }) => {
    await producers(page);
    // the digest is a machine string: it stays out of the copy, in the version's title (#600 M16 phase 4)
    await expect(view(page).locator('.prod-l2 .t1 .mono').first(), 'each producer names its pinned reference').toHaveAttribute('title', /sha256:/);
    // each producer per cluster, as the install detail reads it
    await expect(view(page).locator('.prod-cl').first(), 'each producer per cluster').toContainText(/: (healthy|missing, needed|not read)/, { timeout: 15_000 });
    // the Crossplane inspector in Data sources connects another Crossplane, as every source inspector does
    await open(page, '#/sources?focus=src:crossplane', { as: 'pat' });
    await expect(view(page).getByRole('link', { name: 'Connect another' })).toHaveAttribute('href', /kind=crossplane/);
  });
  test('[UC-CONNECT-SOURCE] happy: Install a producer plans its declaration before it publishes', async ({ page }) => {
    await producers(page);
    await view(page).locator('[data-prinstall]').click();
    const f = view(page).locator('.prod-inst');
    await expect(f.locator('[data-pic]').first(), 'the hub is checked first').toBeChecked();
    await f.locator('[data-pi="ref"]').fill('xpkg.upbound.io/upbound/provider-gcp:v1.0.0@sha256:' + 'a'.repeat(64));
    await f.locator('[data-cf-review]').click();
    await expect(f.locator('[data-cf-publish]').or(f.locator('[role=alert]')).first(), 'the plan, or the refusal with its code').toBeVisible({ timeout: 15_000 });
  });
  test('[UC-CONNECT-SOURCE] edge: the cloud identity shows the generated policy and its ProviderConfig per cluster', async ({ page }) => {
    await producers(page);
    await expect(view(page).locator('.ci-pol'), 'the policy generated from the offerings').toBeVisible({ timeout: 15_000 });
    await view(page).locator('summary').filter({ hasText: /^ProviderConfig on / }).click();
    await expect(view(page).locator('.ci-box')).toContainText('ProviderConfig');
    await view(page).locator('[data-cicheck]').click();
    await expect(view(page).locator('.ci-res'), 'Check the identity names the command that compares it').toContainText('pacto block test producer/');
  });
  test('[UC-CONNECT-SOURCE] edge: Edit on a producer shows it as published and plans only the fields you set', async ({ page }) => {
    await producers(page);
    await view(page).locator('[data-predit="cloudnative-pg"]').click();
    const d = dlg(page);
    await d.locator('summary').filter({ hasText: 'As published' }).click();
    await expect(d.locator('pre.code').first(), 'the producer declaration as published').toContainText('kind: Producer', { timeout: 15_000 });
    // the native select stays the value holder behind the themed dropdown (kit/post.ts enhanceSelects)
    const type = d.locator('[data-prf="type"]');
    await type.selectOption((await type.inputValue()) === 'chart' ? 'provider' : 'chart', { force: true });
    await d.locator('[data-cf-review]').click();
    await expect(d.locator('[data-cf-publish]').or(d.locator('[role=alert]')).first(), 'the plan, or the refusal with its code').toBeVisible({ timeout: 15_000 });
    await closes(page);
  });
  test('[UC-CONNECT-SOURCE] edge: a cluster of a producer opens what installing it there takes, and a missing one installs', async ({ page }) => {
    await producers(page);
    const chip = view(page).locator('[data-prcl]').filter({ hasText: 'eu-prod' }).first();
    await chip.click();
    const d = dlg(page);
    await expect(d.locator('h2'), 'the producer on that cluster').toContainText(' on eu-prod');
    await expect(d, 'the command that reads it').toContainText('--detail install --cluster eu-prod');
    await expect(d.getByRole('button', { name: 'Install it' }), 'a producer missing there installs from here').toBeVisible();
    await closes(page);
  });
  test('[UC-CONNECT-SOURCE] edge: Upgrade plans the new package as it opens and publishes only the plan reviewed', async ({ page }) => {
    await producers(page);
    await view(page).locator('[data-prup="provider-aws"]').click();
    const d = dlg(page);
    await expect(d.locator('h2')).toContainText('Upgrade provider-aws from v');
    await expect(d.getByLabel('New package, by reference'), 'the package as published, by digest').toHaveValue(/@sha256:/);
    // a form never opens on a refusal before the person types: the published package plans clean
    await expect(d.locator('[data-cf-publish]'), 'the plan of the package as published').toBeEnabled({ timeout: 15_000 });
    await expect(d.locator('[data-tri="Problem"]'), 'no refusal before any input').toHaveCount(0);
    await closes(page);
  });
  test('[UC-CONNECT-SOURCE] edge: Delete producer plans the delete and names the offerings that render through it', async ({ page }) => {
    await producers(page);
    await view(page).locator('[data-del="producer:cloudnative-pg"]').click();
    const d = dlg(page);
    await expect(d).toContainText('Delete producer cloudnative-pg');
    await expect(d, 'the impact names what uses it').toContainText('What uses it');
    await expect(d.locator('[data-cf-publish]').or(d.locator('[data-tri="Problem"][data-code]')).first(), 'the plan, or the refusal with its code').toBeVisible({ timeout: 15_000 });
    await closes(page);
  });
});

test.describe('CRUD: adoption (Data sources, Touched by Pacto)', () => {
  const touched = async (page: Page) => { await open(page, '#/sources?lens=touched'); await expect(view(page).locator('#tb-res')).toBeVisible({ timeout: 15_000 }); return view(page).locator('#tb-res'); };
  test('[UC-GITOPS-GATE] happy: Touched by Pacto reads how Pacto relates to each object, by relation', async ({ page }) => {
    const res = await touched(page);
    for (const rel of ['Managed', 'Adopted', 'Observed']) await expect(res.locator('h3').filter({ hasText: rel }), `${rel} objects are listed`).toBeVisible();
    await view(page).locator('[data-tbrel="adopted"]').click();
    await expect(view(page).locator('#tb-n'), 'the relation filter narrows the list').toContainText('adopted only');
  });
  test('[UC-GITOPS-GATE] happy: Adopt on an observed object plans the annotations to commit in Git', async ({ page }) => {
    const res = await touched(page);
    await res.locator('[data-adopt]').first().click();
    const d = dlg(page);
    await expect(d).toContainText('Adopt');
    await d.locator('[data-cf-review]').click();
    await planShows(d, 'pacto.trianalab.io/gate: impact');
    await expect(d, 'Pacto publishes no adoption').toContainText('Pacto publishes no adoption');
    await closes(page);
  });
  test('[UC-GITOPS-GATE] edge: Change step on an adopted object plans the step asked', async ({ page }) => {
    const res = await touched(page);
    await res.locator('[data-adedit]').first().click();
    const d = dlg(page);
    await expect(d).toContainText('Change the adoption step');
    await pick(page, d, 'Step', /^revert/);
    await d.locator('[data-cf-review]').click();
    await expect(d.locator('[role=alert]')).toHaveCount(0, { timeout: 15_000 });
    await expect(d.locator('pre.code').first(), 'the step back removes the annotations').toBeVisible({ timeout: 15_000 });
    await closes(page);
  });
  test('[UC-GITOPS-GATE] edge: Release on an adopted object hands off removing the annotations and follows it in Delivery', async ({ page }) => {
    const res = await touched(page);
    await res.locator('[data-adrelease]').first().click();
    const d = dlg(page);
    await expect(d, 'you release it in Git').toContainText('remove the annotations');
    await d.locator('[data-adfollow]').click();
    await expect(page).toHaveURL(/#\/delivery$/);
    await settled(page);
  });
});

test.describe('CRUD: clusters and members', () => {
  // one member lifecycle, on the cluster page, its one home (R4-33, RC37): the Data sources zoom links there
  test('[UC-ADD-CLUSTER] edge: the Data sources zoom of a member links to its page, the one home of its lifecycle', async ({ page }) => {
    await open(page, '#/sources?focus=src:cl:eu-prod', { as: 'pat' });
    await expect(view(page).locator('[data-clact]'), 'no second set of member actions').toHaveCount(0);
    await view(page).locator('[data-cluster-home="eu-prod"]').click();
    await expect(page).toHaveURL(/#\/clusters\/eu-prod/);
    await expect(view(page).locator('[data-clnoapprove]')).toContainText('When its key rotates');
  });
  for (const at of ['#/clusters/eu-prod']) {
    // the hub approves pending members only: a joined member waits for Approve again once its key rotates (#600 M15s);
    // R11-16 (RC02): an approval that does not apply to the member's state is not drawn, never a disabled Re-approve
    test(`[UC-ADD-CLUSTER] edge: a joined member offers no Re-approve and says when it asks again (${at})`, async ({ page }) => {
      await open(page, at, { as: 'pat' }); // team platform approves members (flow audit C1)
      await expect(view(page).locator('[data-clact="approve"]'), 'nothing to sign while its key is the approved one').toHaveCount(0);
      await expect(view(page).locator('[data-clnoapprove]')).toContainText('When its key rotates');
    });
    test(`[UC-ADD-CLUSTER] edge: Remove from the fleet on a member plans the cluster-member delete (${at})`, async ({ page }) => {
      await open(page, at, { as: 'pat' });
      // R13-22 (RC63): the removal sits under the header's More, never in its lead
      await expect(view(page).locator('[data-clact="remove"]')).toHaveCount(0);
      await inMore(page, '[data-del="cluster:eu-prod"]');
      await expect(dlg(page)).toContainText('Remove eu-prod from the fleet');
      await closes(page);
    });
  }
});

test.describe('CRUD: environments, placements and environment offerings (Path to production)', () => {
  // an environment is edited in its one panel (#600 M15i): Path to production's station opens it, its definition first
  const env = async (page: Page, name: string, as = 'pat') => { await open(page, `#/build/path?focus=${encodeURIComponent('env:' + name)}`, { as }); const d = view(page).locator('.mt-card'); await expect(d.locator('.envp-def')).toHaveAttribute('open', ''); return d; };
  const STAGING = 'edge-cluster/staging';
  test('[UC-ENVIRONMENTS] happy: an environment on an environment offering names it, pinned by digest', async ({ page }) => {
    await expect((await env(page, STAGING)).locator('[data-led-off]'), 'the offering its placement pins').toHaveValue(/offerings\/vcluster@sha256:[a-f0-9]{64}$/);
  });
  test('[UC-ENVIRONMENTS] edge: changing an environment\'s offering plans its placement with the new target', async ({ page }) => {
    const f = (await env(page, STAGING)).locator('[data-led-off]');
    await f.fill(`demo.pacto.local/offerings/vcluster@sha256:${'b'.repeat(64)}`); await f.blur();
    const r = await review(page);
    await expect(r, 'the change names the new offering').toContainText(`runs on the environment offering demo.pacto.local/offerings/vcluster@sha256:${'b'.repeat(12)}`); // a digest reads by its first 12 characters in a sentence
    await noProblem(r);
    await discard(page);
  });
  test('[UC-ENVIRONMENTS] edge: changing where an environment runs plans its placement on each cluster it matches', async ({ page }) => {
    const f = (await env(page, 'test')).locator('[data-led-sel]');
    await f.fill('env=prod'); await f.blur();
    const r = await review(page);
    await expect(r, 'the change names where it runs').toContainText('test runs on env=prod');
    await noProblem(r);
    await discard(page);
  });
  // deleting staging on the edge cluster: '+' puts a new environment on its ladder first (a ladder keeps two), staging
  // leaves the ladder, then it is deleted; the drawer says what goes with it
  const deleteStaging = async (page: Page) => {
    await open(page, `#/build/path?focus=${encodeURIComponent(`ins:${STAGING}>prod:0`)}`, { as: 'pat' });
    await view(page).locator('[data-envc-name]').fill('env-e2e');
    await view(page).locator('[data-envc-add]').click();
    await open(page, `#/build/path?focus=${encodeURIComponent(`ladder:${STAGING}>prod`)}`, { as: 'pat' });
    const lad = view(page).locator('.ladp');
    await expect(lad.locator('.ed-path'), 'the ladder takes the new environment').toContainText('env-e2e');
    await lad.getByRole('button', { name: new RegExp(`^Remove ${STAGING.replace('/', '\\/')}`) }).click();
    const d = await env(page, STAGING, 'pat');
    await d.getByRole('button', { name: 'Delete', exact: true }).click();
    await expect(d, 'the draft no longer holds it').toContainText(`No environment or ladder called ${STAGING}`);
    return review(page);
  };
  test('[UC-ENVIRONMENTS] edge: deleting an environment names the Stages it retires', async ({ page }) => {
    const r = await deleteStaging(page);
    await expect(r, 'the Stages into it retire with it').toContainText(/Retires (\d+ Stages?|the Stages) into edge-cluster\/staging/);
    await discard(page);
  });
  test('[UC-ENVIRONMENTS] edge: deleting an environment removes where it ran once the ladders publish', async ({ page }) => {
    const r = await deleteStaging(page);
    await expect(r, 'its placements go once the platform map publishes').toContainText('Remove placement edge-cluster-staging once the map publishes');
    await discard(page);
  });
  test('[UC-ENVIRONMENTS] edge: deleting an environment on an environment offering releases the offering', async ({ page }) => {
    const r = await deleteStaging(page);
    await expect(r, 'it releases the environment offering').toContainText(/releasing the environment offering demo\.pacto\.local\/offerings\/vcluster@sha256:/);
    await discard(page);
  });
  test('[UC-ENVIRONMENTS] happy: adding an environment on a vcluster plans the placement that pins its environment offering', async ({ page }) => {
    await open(page, '#/build/path?focus=new:env', { as: 'pat' });
    await view(page).locator('[data-envc-name]').fill('preview-e2e');
    await view(page).locator('.envcr summary').click();
    await view(page).locator('[data-envc-off]').fill(`demo.pacto.local/offerings/vcluster@sha256:${'c'.repeat(64)}`);
    // the create mode is the guided form of the shared draft: Add to draft, then the one Review and publish (#600 M16 phase 9)
    await view(page).locator('[data-envc-add]').click();
    const r = await review(page);
    await expect(r, 'the draft names the new environment and its offering').toContainText(`preview-e2e runs on the environment offering demo.pacto.local/offerings/vcluster@sha256:${'c'.repeat(12)}`); // a digest reads by its first 12 characters in a sentence
    await noProblem(r);
    await expect(r.locator('[data-cf-publish]'), 'the reviewed plan can be sent').toBeEnabled({ timeout: 15_000 });
    await discard(page);
  });
  // the product DRY audit (#600 M15l): every edit of the platform map is a draft edit the one Review and publish plans
  test('[UC-ENVIRONMENTS] edge: an environment\'s limits and a new placement are draft edits Review and publish plans', async ({ page }) => {
    const d = await env(page, 'test', 'pat');
    await d.locator('.envp-lim > summary').click();
    await d.locator('[data-env-lim="test|pods"]').fill('50'); await d.locator('[data-env-lim="test|pods"]').blur();
    // a joined cluster it is not placed on yet (the native select under the kit's combobox)
    await d.locator('.plc-add select').evaluate((sel: HTMLSelectElement) => { const on = [...document.querySelectorAll<HTMLElement>('.mt-card [data-plc]')].map((x) => (x.dataset.plc ?? '').split('/')[0]); const o = [...sel.options].find((x) => !on.includes(x.value)); if (o) { sel.value = o.value; sel.dispatchEvent(new Event('change', { bubbles: true })); } });
    await d.locator('[data-plc-add="test"]').click();
    await expect(d.locator('[data-plc] .more').filter({ hasText: 'added in this draft' }), 'the placement waits in the draft').toHaveCount(1);
    const r = await review(page);
    await expect(r, 'What changes names the limits').toContainText('Limits of test');
    await expect(r, 'and the placement').toContainText(/Place test on cluster /);
    await noProblem(r);
    await discard(page);
  });
  test('[UC-ENVIRONMENTS] edge: one New ladder action and one name per gate type on the Build map', async ({ page }) => {
    // the list is paged (audit r3 W31), so Find a block narrows it to the gate
    await open(page, '#/build/advanced?lq=rollout');
    await expect(view(page), 'the list names a gate as every surface does').toContainText('Progressive rollout (waves and error budget)');
    await open(page, '#/build/path', { as: 'pat' });
    await view(page).locator('[data-mnewl]').click();
    await expect(page, 'New ladder adds one and opens it').toHaveURL(/focus=ladder%3Aladder-1/);
    await expect(view(page).locator('.ladp[data-ladp="ladder-1"]'), 'the new ladder opens its panel').toBeVisible();
    await discard(page);
  });
  test('[UC-ENVIRONMENTS] edge: Temporary environments have one address that lists them and caps how long they run', async ({ page }) => {
    // edited on Path to production (#600 M16 phase 8: Delivery shows them read-only)
    await open(page, '#/build/path?focus=env:temporary');
    const d = view(page).locator('.mt-card');
    await expect(d, 'their section of the environment panel opens').toContainText('Temporary environments');
    await expect(d.getByLabel('Longest a temporary environment runs'), 'the platform map caps them').toBeVisible();
  });
  test('[UC-ENVIRONMENTS] happy: Build environments reads where an environment is placed from its published placement', async ({ page }) => {
    await open(page, '#/build/path');
    const l = await api(page, 'GET', '/api/block/list?kind=placement');
    const p = (l.body?.blocks ?? []).find((b: { values?: { environment?: string } }) => b.values?.environment === STAGING);
    expect(p, 'the installation publishes a placement for staging on the edge cluster').toBeTruthy();
    await expect((await env(page, STAGING)).locator('[data-led-off]'), 'its panel shows the placement\'s target').toHaveValue(p.values.target.offering);
  });
});

test.describe('CRUD: one panel per environment (Build, Delivery and a service)', () => {
  // an environment the platform map and Delivery's map both name, and the service with the most Stages
  const chosen = async (page: Page) => {
    const env = await api(page, 'GET', '/api/delivery/environments');
    const rows = ((env.body?.environments ?? []) as { service?: string; environment: string }[]).filter((r) => r.service);
    const by = new Map<string, Set<string>>(); for (const r of rows) (by.get(r.service!) || by.set(r.service!, new Set()).get(r.service!))!.add(r.environment);
    const [svc, envs] = [...by].sort((a, b) => b[1].size - a[1].size)[0] ?? [];
    return { svc: svc!, name: [...(envs ?? [])].find((e) => !e.includes('/')) ?? '' };
  };
  test('[UC-ENVIRONMENTS] happy: Build and Delivery open the same environment panel, and only Build plans the rename', async ({ page }) => {
    await open(page, '#/');
    const { name } = await chosen(page);
    expect(name, 'the demo delivers a service into an environment').toBeTruthy();
    await open(page, `#/build/path?focus=${encodeURIComponent('env:' + name)}`, { as: 'pat' });
    const b = view(page).locator(`.mt-card .envp[data-envp="${name}"]`);
    await expect(b.locator('.envp-def'), 'Build opens its definition first').toHaveAttribute('open', '');
    const f = b.locator('[data-env-name]'); await f.fill(`${name}-e2e`); await f.blur();
    await expect(page.locator('[data-bk-bar]'), 'the rename is in the draft').toContainText('1 unsaved change');
    // Delivery opens the same panel read-only, its live state first, and sends the edit to Path to production
    await open(page, `#/delivery?focus=${encodeURIComponent('env:' + name)}`);
    const d = view(page).locator(`.mt-card .envp[data-envp="${name}"]`);
    await expect(d.locator('.envp-live'), 'Delivery opens its live state first').toHaveAttribute('open', '');
    await d.locator('.envp-def > summary').click();
    await expect(d.locator('[data-env-name]'), 'Delivery edits nothing').toHaveCount(0);
    await expect(d.getByRole('link', { name: 'Edit in Path to production' })).toBeVisible();
    await open(page, `#/build/path?focus=${encodeURIComponent('env:' + name)}`, { as: 'pat' });
    await expect(b.locator('[data-env-name]'), 'the draft keeps the rename').toHaveValue(`${name}-e2e`);
    const r = await review(page);
    await expect(r, 'Review and publish plans the same change').toContainText(`Rename ${name} → ${name}-e2e`);
    await discard(page);
  });
  test('[UC-ENVIRONMENTS] happy: a service\'s ladder rung has one link, to its Stage, at 1440 and 390', async ({ page }) => {
    await open(page, '#/');
    const { svc } = await chosen(page);
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 900 });
      await open(page, `#/services/${encodeURIComponent(svc)}`);
      const rung = view(page).locator('.svc-lad [data-rung]').first();
      await expect(rung.locator('[data-rung-env]'), 'no second control to the same environment').toHaveCount(0);
      await rung.locator('b a').click();
      await expect(page, 'the rung opens its Stage').toHaveURL(/#\/(stages|targets)\//);
    }
  });
});

test.describe('CRUD: Stages and autonomy', () => {
  test('[UC-AUTONOMY] happy: the proposed installation ladder opens its decision, which confirms it', async ({ page }) => {
    await open(page, '#/build/path');
    await view(page).locator('[data-bk-proposed] a').first().click();
    await expect(page).toHaveURL(/#\/delivery\/decisions\//);
    await settled(page);
    const act = view(page).locator('[data-act]').first();
    await act.click();
    const d = dlg(page);
    await expect(d, 'confirming shows what will happen first').toContainText('What will happen');
    await expect(d.locator('[data-confirm]')).toBeVisible();
    await closes(page);
  });
  test('[UC-AUTONOMY] edge: a Stage page raises or lowers its autonomy through a planned decision', async ({ page }) => {
    // a Stage of a service the person's team owns: Who approves is read-only to anyone else (flow audit C1)
    await open(page, '#/stages/payments-service/prod');
    const b = view(page).locator('#st-auto button:not([disabled])').first();
    await expect(b, 'a Stage offers Who approves as three choices').toHaveText(/^(A person approves every change|Safe changes go on their own|Everything goes on its own)$/);
    await b.click();
    await expect(dlg(page), 'the change is planned first').toContainText('What will happen');
    await closes(page);
  });
});

test.describe('CRUD: operations (Delivery decisions)', () => {
  // a day-2 request the demo user may withdraw (its actions include cancel): payments-worker's held rollback, whose name
  // carries a digest of the demo's data, read from the link Home's To decide list draws to it (cold test 7 B1: an
  // operation waiting for a person is decided next to the promotions)
  const withdraw = async (page: Page) => {
    await open(page, '#/');
    await expect(view(page).locator('#me-queue [data-att]').first()).toBeVisible({ timeout: 20_000 });
    const more = view(page).locator('#me-queue').getByRole('button', { name: /^Show (\d+ more|all \d+)\b/ }).first();
    for (let i = 0; i < 4 && (await more.isVisible()); i++) await more.click();
    const link = view(page).locator('a[href*="#/delivery/decisions/"][href*="payments-worker-rollback-"]').first();
    await expect(link, 'Home links payments-worker\'s held rollback').toBeAttached({ timeout: 15_000 });
    // the address names the namespace and the operation (cold test 4 C2)
    await open(page, (await link.getAttribute('href'))!);
    // one confirm (M15l services P17): More's Withdraw request opens the acting kit's dialog directly
    await view(page).locator('.ph-more > button').click(); // its list floats on its own layer (kit/ovm.ts), outside the view
    await page.locator('[data-del^="withdraw:"]').filter({ visible: true }).first().click();
    await expect(dlg(page), 'withdrawing confirms first').toContainText(/Withdraw this .*request\?/);
    await expect(dlg(page)).toContainText('What will happen');
    await acceptGates(dlg(page));
    await dlg(page).locator('[data-confirm]').click();
  };
  test('[UC-DAY2-OP] happy: Withdraw request plans the delete, confirms and marks the request withdrawn', async ({ page }) => {
    await withdraw(page);
    await expect(view(page).locator('.del-st'), 'the request reads withdrawn').toContainText('Withdrawn');
  });
  test('[UC-DAY2-OP] edge: a withdrawn request asks again with changes', async ({ page }) => {
    await withdraw(page);
    const again = view(page).locator('[data-askagain]');
    await expect(again, 'Ask again with changes opens a new request').toBeVisible();
    await again.click();
    // the Stage's dialog of the same type opens for the new request, once: the page consumes ?op, so a reload never reopens it
    await expect(dlg(page), 'the Stage\'s dialog of the same type opens for the new request').toContainText('Roll back');
    await expect(page, 'on the Stage\'s page, its ?op consumed').toHaveURL(/#\/stages\/payments-worker\/[^?]+$/);
  });
});

test.describe('CRUD: declaration drafts', () => {
  test('[UC-DECLARE] edge: Edit on a draft marks it, and the Declare dialog\'s Save draft supersedes it', async ({ page }) => {
    await open(page, '#/services/legacy-billing?drafts=1');
    const e = view(page).locator('[data-draftedit="draft-3"]');
    await e.click();
    await expect(e, 'the draft is marked for editing').toHaveAttribute('aria-pressed', 'true');
    await expect(view(page), 'Declare supersedes the edited draft').toContainText('Declare saves a new draft that supersedes draft-3');
    await view(page).locator('[data-declare-fold] [data-declare]').click();
    await publishes(page, page.getByRole('dialog').locator('[data-cf-publish]'));
    await expect(page.getByRole('dialog').locator('[data-cf-result]'), 'the new draft supersedes the one edited').toContainText(/supersedes draft-3|stays open/, { timeout: 15_000 });
  });
});

test.describe('CRUD: saved Audit log views', () => {
  const saveView = async (page: Page) => {
    await open(page, '#/audit?act=promoted');
    await page.evaluate(() => localStorage.removeItem('pacto-audit-views'));
    await view(page).locator('[data-aud-save]').click();
    const nav = page.locator('nav[aria-label="Saved views"]');
    await expect(nav.locator('a.chip').first(), 'the saved view is listed').toBeVisible();
    return nav;
  };
  test('[UC-AUDIT] happy: Save this view keeps the filters as a saved view', async ({ page }) => {
    const nav = await saveView(page);
    await expect(page.locator('.toast, [role=status]').filter({ hasText: 'Saved the view' }).first()).toBeVisible();
    expect(await page.evaluate(() => JSON.parse(localStorage.getItem('pacto-audit-views') || '[]').length)).toBe(1);
    await expect(nav.locator('a.chip').first()).toHaveAttribute('href', /act=promoted/);
  });
  test('[UC-AUDIT] happy: a saved view opens the log with its filters', async ({ page }) => {
    const nav = await saveView(page);
    await open(page, '#/audit');
    await nav.locator('a.chip').first().click();
    await expect(page).toHaveURL(/act=promoted/);
  });
  test('[UC-AUDIT] edge: a saved view renames in place', async ({ page }) => {
    const nav = await saveView(page);
    await nav.locator('[data-savedren]').first().click();
    const f = nav.locator('input.chip');
    await f.fill('Promotions e2e'); await f.press('Enter');
    await expect(nav.locator('a.chip').first()).toHaveText('Promotions e2e');
  });
  test('[UC-AUDIT] edge: saving over a view of the same name with other filters asks before it replaces it', async ({ page }) => {
    const first = (await (await saveView(page)).locator('a.chip').first().innerText()).trim();
    await open(page, '#/audit?act=promoted&q=e2e-other');
    // R6-40: the offered name keeps every filter, so another set of filters is saved under the same name only when typed
    const same = async () => { await view(page).locator('[data-aud-name]').fill(first); await view(page).locator('[data-aud-save]').click(); };
    await same();
    const d = dlg(page);
    await expect(d, 'it asks first').toContainText('A saved view with this name keeps other filters');
    await d.locator('[data-dclose]').last().click(); // the foot's Close (the header's ✕ closes too)
    expect(await page.evaluate(() => JSON.parse(localStorage.getItem('pacto-audit-views') || '[]')[0]?.h), 'Cancel keeps the saved view').not.toContain('e2e-other');
    await same();
    await dlg(page).locator('[data-savedover]').click();
    await expect.poll(() => page.evaluate(() => JSON.parse(localStorage.getItem('pacto-audit-views') || '[]')[0]?.h), { message: 'Replace keeps these filters' }).toContain('e2e-other');
  });
  test('[UC-AUDIT] edge: a saved view removes', async ({ page }) => {
    const nav = await saveView(page);
    await nav.locator('[data-savedrm]').first().click();
    await expect(nav).toHaveCount(0);
    expect(await page.evaluate(() => JSON.parse(localStorage.getItem('pacto-audit-views') || '[]').length)).toBe(0);
  });
});

test.describe('CRUD: signed records (audit entries and evidence)', () => {
  const firstEvent = async (page: Page, kind: RegExp, subject: boolean) => {
    await open(page, '#/audit');
    const a = await api(page, 'GET', '/api/audit?limit=500');
    const e = (a.body?.events ?? []).find((x: { kind: string; subject?: string }) => kind.test(x.kind) && !!x.subject === subject);
    expect(e, `the log holds a ${kind} event`).toBeTruthy();
    return e as { digest: string; object: string; subject?: string };
  };
  test('[UC-AUDIT] edge: an audit entry links to the retire of its record, which plans first', async ({ page }) => {
    const e = await firstEvent(page, /vnd\.pacto\.bundle/, false);
    await open(page, `#/audit?focus=${e.digest}`);
    const r = view(page).locator(`[data-audretire="${e.digest}"]`);
    await expect(r).toHaveText(`Retire or deprecate ${e.object}`);
    await r.click();
    await expect(page).toHaveURL(new RegExp(`#/services/${e.object}`));
    await settled(page);
    // a service of another team reads its owner line and asks instead (#600 M16 phase 4): its owner deprecates it
    const owned = view(page).locator('.owner-line');
    if (await owned.count()) { await expect(owned).toContainText('Your changes go to them as drafts they review'); await view(page).locator('.ph-more > button').click(); await expect(page.locator('[data-del-ask]').filter({ visible: true }).first(), 'R13-22: the ask sits under More').toBeVisible(); return; }
    await view(page).locator('[data-del^="deprecate:"]').or(view(page).locator('button[aria-label="More actions"]')).first().click();
    if (await page.locator('body > .ovm-l, main .view.on .ovm-l').filter({ visible: true }).count()) await page.locator('[data-del^="deprecate:"]').filter({ visible: true }).first().click();
    await expect(dlg(page), 'the deprecation plans first').toContainText('Deprecate service');
    await closes(page);
  });
  test('[UC-EVIDENCE] happy: an evidence referrer reads in the Audit log with what it refers to and its signer', async ({ page }) => {
    const e = await firstEvent(page, /conformance|scan|spdx/, true);
    await open(page, `#/audit?focus=${e.digest}`);
    const card = view(page).locator('.mt-card');
    await expect(card, 'it names the record it refers to').toContainText(e.subject!);
    await expect(card, 'and who signed it').toContainText('signer');
  });
  test('[UC-EVIDENCE] edge: evidence sent again supersedes the older one, and both stay in the registry', async ({ page }) => {
    await open(page, '#/audit');
    const a = await api(page, 'GET', '/api/audit?limit=500');
    const ev = (a.body?.events ?? []) as { digest: string; subject?: string; kind: string; time: string }[];
    const old = ev.find((e) => e.subject && ev.some((x) => x.subject === e.subject && x.kind === e.kind && x.digest !== e.digest && x.time > e.time));
    expect(old, 'the log holds a superseded referrer').toBeTruthy();
    await open(page, `#/audit?focus=${old!.digest}`);
    const newer = view(page).locator('[data-audnewer]');
    await expect(view(page).locator('.mt-card'), 'both stay in the registry').toContainText('both stay in the registry');
    await newer.click();
    await expect(page).toHaveURL(/view=chain/);
  });
});

// ---- vulnerability exceptions: a person who owns the service accepts one advisory until a day, at most 30 days ahead ----
const EXC = '#/vulnerabilities/CVE-2026-39120?do=exception';
const excDrawer = (page: Page) => page.locator('.drawer[role=dialog]');
// excPublished: the drawer's ChangeFlow plans the record, shows it in Review and publish and publishes it by intent digest
// (a draft in the demo) (#600 M16 phase 11)
const excPublished = async (page: Page, text: string | RegExp) => {
  const d = excDrawer(page);
  await d.locator('[data-cf-review]').click();
  await planShows(d, text);
  await publishes(page, d.locator('[data-cf-publish]'));
  await expect(d.locator('[data-cf-result]'), 'the record is published or saved as a draft its owner accepts').toHaveAttribute('data-cf-result', /^(Published|Needs a second signature)$/, { timeout: 15_000 }); // R6-27: the result names the exception in its own words
};
test.describe('CRUD: vulnerability exceptions', () => {
  test('[UC-SECURITY-LENS] happy: Add an exception plans the record until a day and publishes it by its intent digest', async ({ page }) => {
    await open(page, EXC);
    const d = excDrawer(page);
    await expect(d.locator('[data-excform="add"]')).toBeVisible();
    await d.locator('[data-excreason]').fill('the vulnerable client path is unused');
    await excPublished(page, /"kind":"vulnerability".*"until":"\d{4}-\d\d-\d\d"/);
  });
  test('[UC-SECURITY-LENS] happy: the exceptions in force name when they expire, their signer and reason', async ({ page }) => {
    await open(page, EXC);
    const row = excDrawer(page).locator('[data-excrow="payments-batch"]').first();
    await expect(row, 'payments-batch carries an exception').toContainText(/expires \d{4}-\d\d-\d\d/);
    await expect(row).toContainText('signed by');
    await expect(row).toContainText('unused');
  });
  test('[UC-SECURITY-LENS] edge: Change expiry plans a newer record that supersedes the exception', async ({ page }) => {
    await open(page, EXC);
    const d = excDrawer(page);
    await d.locator('[data-excedit="payments-batch"]').first().click();
    await expect(d.locator('[data-excform="update"]')).toBeVisible();
    const until = await d.locator('[data-excuntil]').inputValue();
    const next = new Date(Date.parse(until) - 86_400_000).toISOString().slice(0, 10);
    await d.locator('[data-excuntil]').fill(next);
    await excPublished(page, `"until":"${next}"`);
  });
  test('[UC-SECURITY-LENS] edge: Withdraw plans the record that ends the exception', async ({ page }) => {
    await open(page, EXC);
    const d = excDrawer(page);
    await d.locator('[data-excwd="payments-batch"]').first().click();
    await expect(d.locator('[data-excform="withdraw"]')).toBeVisible();
    await expect(d.locator('[data-excuntil]'), 'a withdrawal names no until').toHaveCount(0);
    await d.locator('[data-excreason]').fill('fixed in the next release');
    await excPublished(page, '"withdrawn":true');
  });
});

// #600 M15l: the exception is reachable where a person looks for it: the revision drawer and the Security lens open it
test.describe('CRUD: vulnerability exceptions, where they are found', () => {
  test('[UC-SECURITY-LENS] happy: the revision drawer shows its exception and opens Change expiry on it', async ({ page }) => {
    await open(page, '#/vulnerabilities/CVE-2026-39120?focus=svc:payments-batch');
    const d = excDrawer(page);
    await expect(d.locator('[data-fitexc]'), 'the drawer names the exception that covers payments-batch').toContainText(/expires \d{4}-\d\d-\d\d, signed by/);
    await d.locator('[data-fitexc]').getByRole('link', { name: 'Change expiry' }).click();
    await expect(excDrawer(page).locator('[data-excform="update"]')).toBeVisible();
    await expect(excDrawer(page)).toContainText('Change the expiry on payments-batch');
  });
  test('[UC-SECURITY-LENS] happy: the Security lens lists the open advisories and the exceptions in force', async ({ page }) => {
    await open(page, '#/?show=all&lens=security');
    const l = view(page).locator('#sec-list');
    await expect(l.locator('[data-secadv="CVE-2026-48213"] a')).toHaveAttribute('href', '#/vulnerabilities/CVE-2026-48213');
    const row = l.locator('[data-secexc]').first();
    await expect(row, 'an exception in force names when it expires').toContainText(/expires \d{4}-\d\d-\d\d/);
    await row.locator('a').first().click();
    await expect(excDrawer(page).locator('[data-excform="update"]')).toBeVisible();
  });
});

// ---- VEX statements: the owner's statement is a vex/ document pacto ci scan attaches signed; the newest trusted one wins ----
const VEXP = '#/vulnerabilities/CVE-2026-48213?do=vex';
// vexDownloads: the drawer downloads the OpenVEX document and says where it goes
const vexDownloads = async (page: Page, text: RegExp) => {
  const d = excDrawer(page);
  const [dl] = await Promise.all([page.waitForEvent('download'), d.locator('[data-vexdl]').click()]);
  expect(dl.suggestedFilename()).toBe('cve-2026-48213.openvex.json');
  const body = await readFile(await dl.path(), 'utf8');
  expect(body, 'the document names the advisory and the status').toMatch(text);
  await expect(d.locator('[role=status]').filter({ hasText: 'the next CI scan attaches it' })).toBeVisible();
};
test.describe('CRUD: VEX statements', () => {
  test('[UC-SECURITY-LENS] happy: Download a VEX document saves the vex/ document pacto ci scan attaches', async ({ page }) => {
    await open(page, VEXP);
    const d = excDrawer(page);
    await expect(d.locator('[data-vexform="add"]')).toBeVisible();
    await d.locator('[data-vexwhy]').fill('the parser path never runs');
    await vexDownloads(page, /"name": "CVE-2026-48213"[\s\S]*"status": "not_affected"[\s\S]*the parser path never runs/);
  });
  test('[UC-SECURITY-LENS] happy: the VEX statements in force name their status and justification', async ({ page }) => {
    await open(page, VEXP);
    const row = excDrawer(page).locator('[data-vexrow="payments-ledger"]').first();
    await expect(row, 'payments-ledger carries its owner\'s statement').toContainText('not affected');
    await expect(row).toContainText('vulnerable code not in execute path');
  });
  test('[UC-SECURITY-LENS] edge: Download a new status saves a newer statement that supersedes the last', async ({ page }) => {
    await open(page, VEXP);
    const d = excDrawer(page);
    await d.locator('[data-vexedit="payments-ledger"]').first().click();
    await expect(d.locator('[data-vexform="update"]')).toBeVisible();
    await pick(page, d, 'Status', /^fixed$/);
    await vexDownloads(page, /"status": "fixed"/);
  });
  test('[UC-SECURITY-LENS] edge: Download a withdrawal saves a statement under investigation that ends the last', async ({ page }) => {
    await open(page, VEXP);
    const d = excDrawer(page);
    await d.locator('[data-vexwd="payments-ledger"]').first().click();
    await expect(d.locator('[data-vexform="withdraw"]')).toBeVisible();
    await vexDownloads(page, /"status": "under_investigation"/);
  });
});

// ---- waves: a progressive gate block on a step of the platform map (the demo's rollout on test → prod) ----
const openWaves = async (page: Page, as = 'pat') => {
  const card = await buildGate(page, 'waves', as);
  await expect(card, 'the waves gate names the gate block the platform map sets it with').toContainText('the gate block rollout on the platform map');
  return card;
};
test.describe('CRUD: waves', () => {
  test('[UC-PROMOTE] happy: a progressive gate plans its waves, their sizes, the wait and the error budget it keeps', async ({ page }) => {
    // a step with no progressive rollout yet takes one from Add a check (#600 M16 phase 9)
    await open(page, '#/build/path', { as: 'pat' });
    await view(page).locator('[data-mgate$=">prod-us"]').first().click();
    const card = view(page).locator('.mt-card');
    const sel = card.locator('select[data-gsel]').first();
    await sel.evaluate((x: HTMLSelectElement) => { x.value = 'progressive'; x.dispatchEvent(new Event('change', { bubbles: true })); });
    await card.locator('[data-gadd]').first().click();
    await card.getByLabel('Wait between waves (optional)').fill('5m');
    await card.getByLabel('Error budget that must remain, percent (optional)').fill('25');
    await card.locator('[data-gr-save]').click();
    const r = await review(page);
    await r.locator('summary', { hasText: 'Show the change (YAML)' }).click();
    const pre = r.locator('pre.code').first();
    await expect(pre, 'the plan carries every percentage typed as the sizes of the waves before the last').toContainText(/sizes:\s*- 10%\s*- 50%/, { timeout: 15_000 });
    await expect(pre).toContainText('type: progressive');
    await expect(pre).toContainText('5m');
    await expect(pre).toContainText('25');
    await expect(r.locator('[data-cf-publish]'), 'the reviewed plan can be sent').toBeEnabled();
    await discard(page);
  });
  test('[UC-PROMOTE] edge: Edit gate on the waves gate opens its waves prefilled and plans the change', async ({ page }) => {
    const d = await openWaves(page);
    await d.locator('[data-gedit]').click();
    await expect(d.getByLabel('Waves, in percent'), 'the waves the gate block sets are prefilled').toHaveValue('10,50,100');
    await expect(d.getByLabel('Wait between waves (optional)')).toHaveValue('10m');
    await d.getByLabel('Wait between waves (optional)').fill('15m');
    await d.locator('[data-gr-save="g"]').click();
    const r = await review(page);
    await expect(r, 'the drawer names the gate block it changes').toContainText(/Change the progressive rollout \(waves and error budget\) check rollout/i);
    await noProblem(r);
    await discard(page);
  });
  test('[UC-PROMOTE] edge: Remove from this step on the waves gate takes it off in the draft and Review and publish plans the map without it', async ({ page }) => {
    const d = await openWaves(page, 'pat');
    await d.locator('[data-gremove]').click();
    await expect(d.locator('[role=status]').filter({ hasText: 'in this draft' }), 'the removal stays a draft: nothing publishes from the gate').toContainText('off 1 step in this draft');
    const r = await review(page);
    await expect(r, 'What changes names the gate leaving its step').toContainText(/Remove gate waves from /);
    await discard(page);
  });
});

// ---- catalogs the installation imports (Where your platform lives) ----
const catalogDialog = async (page: Page, as = '') => {
  await open(page, '#/build/registry', { as });
  await view(page).locator('[data-cat-import="catalog"]').click();
  // the link lands on Offer something with ?import=catalog, which opens the dialog itself
  await dlg(page).waitFor({ state: 'visible', timeout: 20_000 });
  const d = dlg(page);
  await expect(d).toContainText('Import a catalog');
  return d;
};
test.describe('CRUD: catalogs', () => {
  test('[UC-SHARE-CATALOG] happy: Import a catalog plans its document and publishes it by its intent digest', async ({ page }) => {
    // a catalog is the platform team's: pat publishes it (anyone else sends it to them as a draft)
    const d = await catalogDialog(page, 'pat');
    await expect(d.locator('[data-cf-review]'), 'nothing to publish before every field').toBeDisabled();
    await d.locator('[data-catf="name"]').fill('partner-e2e');
    await d.locator('[data-catf="ref"]').fill('ghcr.io/partner/catalogs/platform:2.0.0');
    await d.locator('[data-catf="identity"]').fill('https://github.com/partner/catalog/.github/workflows/release.yml@refs/heads/main');
    await d.locator('[data-cf-review]').click();
    await planShows(d, 'ghcr.io/partner/catalogs/platform:2.0.0');
    await expect(d.locator('[data-cf-publish]'), 'the reviewed plan can be sent').toBeEnabled({ timeout: 15_000 });
    await publishes(page, d.locator('[data-cf-publish]'));
    await expect(d.locator('[data-cf-result]').or(d.locator('[role=alert]')).first(), 'the publish answers').toBeVisible({ timeout: 15_000 });
  });
  test('[UC-SHARE-CATALOG] edge: Change on an imported catalog plans its next declaration with the new reference', async ({ page }) => {
    const d = await catalogDialog(page);
    await d.locator('[data-catedit="acme-platform"]').click();
    await expect(d).toContainText('Change the catalog acme-platform');
    await expect(d.locator('[data-catf="ref"]'), 'the imported document is prefilled').not.toHaveValue('');
    await d.locator('[data-catf="ref"]').fill('registry.acme-platform.example/catalogs/platform:1.5.0');
    await d.locator('[data-cf-review]').click();
    await planShows(d, 'platform:1.5.0');
    await closes(page);
  });
});

// ---- an offering's defaults and limits for teams (D2, #706 W3 P3): created in Offer to teams' Choices (offer-defaults.spec.ts),
// read at the offering's own level, updated with Edit defaults and removed by clearing, each a plan of the offering's overlay ----
test.describe('CRUD: an offering\'s defaults', () => {
  test.skip(LIVE, 'the demo tab publishes into its own registry');
  test('[UC-OFFER-AUTHOR] happy: Edit defaults on an offering plans its overlay, its level reads it and Clear defaults removes it', async ({ page }) => {
    // create: an offering of its own with a default teams get, set in Offer to teams' Choices
    await offerFromInterface(page, 'pg-crud', async () => { const f = view(page).locator('[data-ovc-default="storageGi"]'); await expect(f).toBeVisible({ timeout: 20_000 }); await f.fill('20'); await f.press('Tab'); });
    await view(page).locator('[data-cf-publish]').click();
    await signInAgain(page);
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    // read: at the offering's own level
    await open(page, '#/build/offer/pg-crud?tab=built', { as: 'pat' });
    await expect(view(page).locator('[data-od-line="storageGi"]'), 'read at the offering\'s level').toContainText('default 20', { timeout: 30_000 });
    const edit = async (fill: () => Promise<void>, changes: RegExp) => {
      const box = view(page).locator('[data-offer-defaults]');
      await box.locator('[data-od-edit]').click({ timeout: 30_000 });
      await fill();
      await box.locator('[data-cf-review]').click();
      await expect(box.locator('[data-cf-verdict]')).toBeVisible({ timeout: 30_000 });
      await expect(box, 'the plan says what it changes').toContainText(changes);
      await box.locator('[data-cf-publish]').click();
      await signInAgain(page);
      await expect(box.locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    };
    // update: Edit defaults plans the overlay's next value
    await edit(async () => { const f = view(page).locator('[data-ovc-default="storageGi"]'); await f.fill('30'); await f.press('Tab'); }, /Storage: default 30/);
    // delete: Clear defaults plans every narrowing dropped
    await open(page, '#/build/offer/pg-crud?tab=built', { as: 'pat' });
    await edit(async () => { await view(page).locator('[data-od-clear]').click({ timeout: 20_000 }); }, /Clear every default and limit of pg-crud/);
  });
});
