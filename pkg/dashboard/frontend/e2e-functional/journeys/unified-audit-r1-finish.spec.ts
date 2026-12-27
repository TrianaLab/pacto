// Unified audit round 1, the items lanes 1 and 3 left: one regression journey per finding, each over the shared rule
// that fixes its class (docs/superpowers/plans/2026-12-21-unified-audit-round-1.md).
import fs from 'fs';
import * as yaml from 'js-yaml';
import { test, expect, open, view, api } from './lib';
import { teamOwnerKey } from '../../src/lib/team.ts';

test.describe('UC-AUDIT', () => {
  test('[UC-AUDIT] edge: U39 the CSV export writes every time on the reader clock with its offset', async ({ page }) => {
    await open(page, '#/audit');
    await view(page).locator('.aud-x > button').click();
    await expect(page.locator('.aud-xm').first()).toContainText('Times are on your clock');
    const [dl] = await Promise.all([page.waitForEvent('download', { timeout: 10_000 }), page.locator('[data-aud-export="csv"]').first().click()]);
    const text = fs.readFileSync((await dl.path())!, 'utf8');
    const times = text.split('\n').slice(1).filter(Boolean).map((l) => l.split(',')[0]);
    expect(times.length, 'the export holds events').toBeGreaterThan(0);
    for (const t of times.filter((x) => !x.startsWith('0001-'))) expect(t, 'an offset, never UTC Z').toMatch(/[+-]\d\d:\d\d$/);
  });

  test('[UC-AUDIT] edge: U38 a promotion links the approval behind it even under an action filter, and Escape keeps a ticked filter', async ({ page }) => {
    await open(page, '#/audit?act=promoted');
    await view(page).locator('li.aud-e').first().click();
    const dec = view(page).locator('.aud-dec li[data-aud-dec="approved"] a').first();
    await expect(dec, 'the approval of the same version').toBeVisible();
    await dec.click();
    await expect(view(page).locator('.aud-dec li[data-aud-dec="promoted"]').first(), 'and back to the promotion').toBeVisible();
    // the whole log (Showing: Everything), so the Where list holds the environments of every team's events
    await open(page, '#/audit?show=all');
    await view(page).locator('[data-lbx="af-env"] .lbx-btn').click();
    await page.locator('#af-env-o1').click();
    await page.keyboard.press('Escape');
    await expect.poll(() => page.evaluate(() => location.hash), 'Escape applies the tick').toContain('env=');
  });
});

test.describe('UC-BACKUP', () => {
  test('[UC-BACKUP] edge: U40 a restore impact names the service once', async ({ page }) => {
    // Lena is on team billing, which operates subscriptions (one permission result, W03)
    await open(page, '#/services/subscriptions/data/database', { as: 'lena' });
    await view(page).locator('[data-db-backups] [data-db-restore]').click();
    const kv = page.locator('[role=dialog] .kv dd').first();
    await expect(kv).toContainText('Restoring database', { timeout: 20_000 });
    expect(((await kv.textContent()) ?? '').match(/(?<![\w-])subscriptions(?![\w-])/g), "the service once").toHaveLength(1);
  });
});


test.describe('UC-OWNERS', () => {
  test('[UC-OWNERS] edge: U43 Stripe reads Run by its vendor beside the vendor owner external/stripe, which links back to it', async ({ page }) => {
    await open(page, '#/externals/stripe');
    await expect(view(page).locator('[data-ext-vendor]')).toHaveText('Run by its vendor');
    await expect(view(page).locator('.ph .tag.dash'), 'never Unclaimed beside its vendor').toHaveCount(0);
    await open(page, '#/teams/external%2Fstripe');
    const n = view(page).locator('[data-owner-vendor]');
    await expect(n).toContainText('vendor of an outside system');
    await n.locator('a').click();
    await expect(page).toHaveURL(/#\/externals\/stripe/);
  });
});

test.describe('UC-PROMOTE', () => {
  test('[UC-PROMOTE] edge: U06 a Stage header and its ladder box read one word for what runs there', async ({ page }) => {
    await open(page, '#/stages/pay-agent/prod');
    const head = (await view(page).locator('.ph-verdict').first().textContent()) ?? '';
    expect(head, 'never verified in every target beside an unknown box').not.toContain('every placed target');
    const said = head.replace(/^Running [^:]+: /, '');
    if (said !== head) await expect(view(page).locator('.svc-lad'), 'the box says what the header says').toContainText(said);
  });
});

test.describe('UC-CONTRACT', () => {
  test('[UC-CONTRACT] edge: U06 a compare against a missing version states no validity or signature', async ({ page }) => {
    await open(page, '#/services/payments-reconciler/contract?compare=9.9.9..1.0.0');
    // R13-28: the compare opens on the Changes tab, which says the pair it cannot find and never swaps in another pair
    await expect(view(page).locator('[data-cmp-none]')).toContainText('could not compare 9.9.9 with 1.0.0');
    await expect(view(page).locator('[data-chg-diff]')).toHaveCount(0);
  });
});

test.describe('UC-BACKUP', () => {
  test('[UC-BACKUP] edge: U06 a data box whose backups succeed never reads Can\'t tell', async ({ page }) => {
    await open(page, '#/services/subscriptions/data/database');
    await expect(view(page).locator('[data-db-backups]')).toBeVisible();
    await expect(view(page).locator('[data-db-status]')).not.toContainText("Can't tell");
  });
});

test.describe('UC-METRICS', () => {
  test.skip(!!process.env.BASE_URL, 'the run records are the browser demo’s');
  test('[UC-METRICS] edge: U14 This month, one service, a data box strip, and match and completeness agree with their sections', async ({ page }) => {
    await open(page, '#/metrics?window=month');
    await expect(view(page).locator('a.segb[aria-current=true]')).toHaveText('This month');
    await expect(view(page).locator('#m-cfr .v')).toHaveText(/%|No data in this window|Unknown/);
    const now = (await view(page).getByText(/^Match \d+% · completeness \d+%/).first().textContent()) ?? '';
    const [m, c] = [...now.matchAll(/(\d+)%/g)].map((x) => x[1]);
    await expect(view(page).getByText(`${m}%`, { exact: true }).first(), 'match tile agrees with its section').toBeVisible();
    await expect(view(page).getByText(`${c}%`, { exact: true }).first(), 'completeness agrees with its section').toBeVisible();
    await view(page).locator('[data-lbx="m-svc"] .lbx-btn').click();
    await page.locator('#m-svc-o1').click();
    await expect.poll(() => page.evaluate(() => location.hash)).toContain('svc=');
    await open(page, '#/services/subscriptions/data/database');
    await expect(view(page).locator('.met-mini')).toBeVisible();
  });
});

test.describe('UC-ENVIRONMENTS', () => {
  // U11: one rule for every step's gates. ◆ the gates the platform map's YAML declares, ◇ the gates the services' Stages
  // add; each step's card lists exactly those, and both match the YAML plus the Stages (the environments read)
  test('[UC-ENVIRONMENTS] edge: U11 every step draws its platform gates and the gates services added, drawn = counted = YAML plus Stages', async ({ page }) => {
    await open(page, '#/build/advanced');
    const doc = yaml.load(await view(page).locator('#cv-src').inputValue()) as { ladders: { name: string; path: string[]; gates?: Record<string, string[]> }[] };
    const env = (await api(page, 'GET', '/api/delivery/environments')).body as { ladders: { id: string; name: string; segments: { from: string; to: string; gates: { type: string; block?: string }[] }[] }[] };
    // the Stages' gates a release check counts, one per name as the rows draw them (an error budget is Progressive rollout)
    const NAME: Record<string, string> = { budget: 'waves' }, AFTER = ['soak', 'verify'];
    const src = (lid: string, step: string) => {
      // a ladder no Stage follows yet is the YAML's alone: its gates are the map's, none added by a service
      const l = env.ladders.find((x) => x.id === lid), [a, b] = step.split('>');
      const gs = (l?.segments.find((x) => x.from === a && x.to === b)?.gates ?? []).filter((g) => !AFTER.includes(g.type));
      const y = doc.ladders.find((x) => (l ? x.name === l.name : x.path.join('>') === lid));
      const plat = new Set((y?.gates?.[step] ?? []).map((n) => gs.find((g) => g.block === n)?.type ?? n).map((t) => NAME[t] ?? t));
      return { plat: plat.size, svc: new Set(gs.filter((g) => !g.block).map((g) => NAME[g.type] ?? g.type).filter((t) => !plat.has(t))).size };
    };
    await open(page, '#/build/path');
    const marks = await view(page).locator('[data-mgate] [data-mplat]').evaluateAll((ms) => ms.map((m) => [m.closest('[data-mgate]')!.getAttribute('data-mgate')!, Number(m.getAttribute('data-mplat')), Number(m.getAttribute('data-msvc')), m.textContent ?? ''] as const));
    expect(marks.length, 'the map draws its steps').toBeGreaterThan(0);
    expect(marks.some(([id, , svc]) => !id.startsWith('test>prod:') && svc > 0), 'a ladder the YAML gives no gates still draws the gates its Stages add').toBe(true);
    for (const [id, plat, svc, text] of marks) {
      const i = id.lastIndexOf(':'), lid = id.slice(0, i), step = id.slice(i + 1);
      expect({ plat, svc }, `${id}: counted = the YAML plus the Stages`).toEqual(src(lid, step));
      expect(text, `${id}: the mark draws each kind`).toBe([plat || !svc ? `◆ ${plat}` : '', svc ? `◇ ${svc}` : ''].filter(Boolean).join(' '));
      await view(page).locator(`[data-mgate="${id}"]`).click();
      const card = view(page).locator('.mt-card');
      await expect(card.locator(`[data-gplat="${lid}"]`), `${id}: its card`).toBeVisible();
      expect(await card.locator(`[data-gplat="${lid}"] > li:not(.more)`).count(), `${id}: drawn platform gates`).toBe(plat);
      expect(await card.locator(`[data-gsvc="${lid}"] > li`).count(), `${id}: drawn gates added by services`).toBe(svc);
      await card.locator('[data-mup]').click();
    }
    const names = doc.ladders.map((l) => l.name);
    expect(names.some((n) => /production/.test(n)) || doc.ladders.some((l) => l.path.includes('production') && l.path.includes('prod')), 'one name for production').toBe(false);
  });
});

test.describe('UC-ENVIRONMENTS', () => {
  test('[UC-ENVIRONMENTS] edge: U32 a temporary environment is one form with no stepper of its own, and U33 a gate form is titled and says whom it holds', async ({ page }) => {
    await open(page, '#/build/path?focus=new:env');
    const f = view(page).locator('[data-envc="new"]');
    await f.locator('[data-envc-life=temporary]').check();
    await expect(f.locator('[data-envc-svc]')).toBeVisible();
    await expect(f.locator('.cf-steps'), 'no stepper inside the form').toHaveCount(0);
    await open(page, '#/build/path', { as: 'pat' });
    await view(page).locator('[data-mgate$=">prod-us"]').first().click();
    const sel = view(page).locator('.mt-card').getByLabel('Kind of gate').filter({ visible: true }).first();
    await expect(sel).toBeVisible();
    // the kit draws a select as its own listbox: pick the first kind the step can take
    await sel.click();
    const lb = await sel.getAttribute('aria-controls');
    await page.locator(lb ? `[id="${lb}"]:visible [role=option]:not([aria-disabled=true])` : '[role=option]:visible:not([aria-disabled=true])').filter({ hasNotText: 'Pick a kind' }).first().click();
    await view(page).locator('.mt-card [data-gadd]').filter({ visible: true }).first().click();
    await expect(view(page).locator('[data-gr-title]')).toContainText('New gate:');
    await expect(view(page).locator('[data-gr-holds]')).toContainText(/hold/);
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test('[UC-ADD-CLUSTER] edge: R5-26 (plan D15) ?goal=producer opens Add a cluster, its one home, and the catalog\'s producer row installs a package', async ({ page }) => {
    await open(page, '#/build/new?goal=producer');
    await expect(page).toHaveURL(/#\/sources\/add-cluster/);
    await open(page, '#/build/catalog?import=producer');
    await expect(view(page).locator('li[data-bk-focus="1"][data-bk-ref-kind="producer"]')).toBeVisible();
    await expect(view(page).locator('[data-bk-import="producer"] a')).toHaveAttribute('href', '#/sources?focus=src:crossplane&install=1');
    await open(page, '#/build/path');
    await view(page).locator('[data-bk-plane-go="cluster"]').click();
    await expect(page).toHaveURL(/#\/sources\/add-cluster/);
  });
});

test.describe('UC-SETTINGS', () => {
  test('[UC-SETTINGS] edge: U15 one control gives an agent read-only access, and who may not reads who can', async ({ page }) => {
    await open(page, '#/settings/agents', { as: 'pat' });
    const give = view(page).locator('[data-add-agent="read"]');
    await expect(give).toContainText('Give an agent read-only access');
    await give.click();
    // R6-34 (RC58): with a read-only grant published already, the control adds the agent to it (Who may connect), never a
    // second grant of the same level
    await expect(page).toHaveURL(/goal=agent.*(mode=read|step=3)|(mode=read|step=3).*goal=agent/);
    // round 3 W34 (RC58): who is off team platform gets the same form, which goes to team platform as a draft; a view-only
    // person (Val) gets no form and reads who can (W03 RC02)
    await open(page, '#/settings/agents', { as: 'lena' });
    await expect(view(page).locator('[data-add-agent="read"]')).toBeVisible();
    await expect(view(page).locator('[data-add-agent-draft]')).toContainText('goes to them as a draft');
    await open(page, '#/settings/agents', { as: 'val' });
    await expect(view(page).locator('[data-add-agent]')).toHaveCount(0);
  });
});

test.describe('UC-HOME', () => {
  test.skip(!!process.env.BASE_URL, 'the audit states are the browser demo’s');
  test('[UC-HOME] edge: U44 ?state=empty opens every route as an organization with nothing in it yet', async ({ page }) => {
    test.info().annotations.push({ type: 'allow-lint', description: '.*' });
    for (const h of ['#/', '#/delivery', '#/audit']) {
      await page.goto(`?live=0&state=empty${h}`);
      await expect(view(page)).not.toContainText(/\d+ things to do/, { timeout: 30_000 });
      await expect(view(page).locator('.empty, [data-empty], .more').first()).toBeVisible();
    }
  });
});

test.describe('UC-APPROVE', () => {
  test.skip(!!process.env.BASE_URL, 'the expired decision is the browser demo’s');
  test('[UC-APPROVE] edge: U44 a decision that stopped waiting says it expired and waits for nobody', async ({ page }) => {
    await open(page, '#/delivery/decisions/prod-eu/pay-agent-promote-expired');
    await expect(view(page).locator('.ph-verdict').first()).toContainText('Expired');
    await expect(view(page)).not.toContainText('waits for a person');
    await expect(view(page).getByRole('button', { name: /^(Approve|Reject)$/ })).toHaveCount(0);
  });
});

test.describe('UC-EXTERNAL', () => {
  test('[UC-EXTERNAL] edge: U31 Take ownership reviews in the drawer every publish uses, with its steps named as ChangeFlow names them', async ({ page }) => {
    await open(page, '#/externals/stripe');
    await view(page).locator('[data-declare^="external:"]').first().click();
    const d = page.locator('[role=dialog].apdrawer');
    await expect(d, 'a slide panel, never a centred modal').toBeVisible();
    await expect(d.locator('.cf-steps li')).toHaveText(['Edit', 'Review and publish', 'Result']);
  });
});

test.describe('UC-HOME', () => {
  test('[UC-HOME] edge: U13 and U36 a count names its scope and its partial sources, and a team page lists what waits on the team', async ({ page }) => {
    await open(page, '#/');
    await expect(view(page).locator('#ov-ext > summary').first()).toContainText(/in this view, \d+ in the fleet|outside system/);
    const sub = view(page).locator('#kpi-sub');
    if (await sub.getAttribute('data-kpi-partial')) await expect(sub).toContainText(/from the sources that answered|unknown/);
    await open(page, '#/teams/payments');
    await expect(view(page).locator('[data-decide-n]').first()).toContainText('waiting on team payments');
  });
});

test.describe('UC-SECURITY-LENS', () => {
  test('[UC-SECURITY-LENS] edge: U37 leaving the lens is named so, never Show everything, and a filter keeps Not available to its category', async ({ page }) => {
    await open(page, '#/?lens=security');
    await expect(view(page).locator('[data-lens-leave="security"]')).toHaveText('Leave the Security lens');
    await expect(view(page).locator('#modebar')).not.toContainText('Show everything');
    await open(page, '#/offerings');
    const all = Number(await view(page).locator('[data-not-available]').getAttribute('data-not-available').catch(() => '0'));
    const cat = await view(page).locator('a[href*="cat="]').first().getAttribute('href').catch(() => null);
    if (cat) { await open(page, cat); const n = Number(await view(page).locator('[data-not-available]').getAttribute('data-not-available').catch(() => '0')); expect(n, 'a filter never grows Not available').toBeLessThanOrEqual(all); }
  });
});

test.describe('UC-SERVICE', () => {
  test('[UC-SERVICE] edge: U26 a page names an address parameter it ignored and opens itself without it', async ({ page }) => {
    await open(page, '#/services/payments-service?nosuchparam=1');
    const n = view(page).locator('[data-unknown-params]');
    await expect(n).toHaveAttribute('data-unknown-params', 'nosuchparam', { timeout: 10_000 });
    await n.locator('a').click();
    await expect(page).not.toHaveURL(/nosuchparam/);
  });
});

test.describe('UC-AUDIT', () => {
  // U37: the Audit log reads the one Showing scope every scoped page reads, through the same selector
  test('[UC-AUDIT] edge: U37 the Audit log reads the Showing scope: a team\'s log holds the events of its services', async ({ page }) => {
    await open(page, '#/audit?show=all');
    await expect(view(page).locator('.show-f .show-btn'), 'the one scope selector').toBeVisible();
    // the heading is the served fact audit.events over the page's filters and scope
    const fe = () => view(page).locator('[data-aud-count] [data-fact="audit.events"]');
    const total = async () => { await expect(fe()).toHaveAttribute('data-fact-value', /^\d+$/); return Number(await fe().getAttribute('data-fact-value')); };
    const all = await total();
    expect(all, 'the whole log').toBeGreaterThan(0);
    const owners = (await api(page, 'GET', '/api/fleet/entities?kinds=owner&limit=10')).body as { entities?: { label: string }[] };
    let narrower = false;
    for (const t of (owners.entities ?? []).map((o) => o.label).filter(Boolean).slice(0, 6)) {
      await open(page, `#/audit?show=${encodeURIComponent(t)}`);
      await expect(view(page).locator('.show-f .show-btn')).toContainText(t);
      const n = await total();
      const want = (await api(page, 'GET', `/api/audit?limit=1&scope=teams&teams=${encodeURIComponent(teamOwnerKey(t))}`)).body as { total: number };
      expect(n, `${t}: the page counts what the API counts for the team`).toBe(want.total);
      expect(n, `${t}: never more than the whole log`).toBeLessThanOrEqual(all);
      if (n < all) narrower = true;
    }
    expect(narrower, 'a team\'s log is narrower than the whole log').toBe(true);
  });
});

test.describe('UC-SECURITY-LENS', () => {
  test('[UC-SECURITY-LENS] edge: U37 the Security lens recolours the map: the services carrying an open advisory are drawn red', async ({ page }) => {
    await open(page, '#/?show=all&lens=security');
    const cv = view(page).locator('canvas#cv');
    await expect(cv).toHaveAttribute('data-sec', /^\d+$/, { timeout: 15_000 });
    expect(Number(await cv.getAttribute('data-sec')), 'carriers drawn').toBeGreaterThan(0);
    await expect(cv).toHaveAttribute('aria-label', /Security lens: the \d+ services? that carry an open advisory are drawn red/);
    await expect(view(page).locator('#modebar')).not.toContainText('does not colour');
  });
});

test.describe('UC-OFFER-ACCEPT', () => {
  // U42: a found offering (a Crossplane XRD) is listed in one place, The catalog's Bring in what you already run, and
  // accepted on one path, its Build page's drawer; the create flow's old Accept address lands there with its query kept
  test('[UC-OFFER-ACCEPT] edge: U42 a found XRD is brought in from The catalog and accepted on its Build page alone', async ({ page }) => {
    await open(page, '#/build/catalog');
    await expect(view(page).locator('[data-bk-accept="s3-bucket"]')).toHaveAttribute('href', '#/build/offer/s3-bucket?accept=1');
    await open(page, '#/build/new?goal=offer&step=1');
    await expect(view(page).locator('[data-cf-bringin] a')).toHaveAttribute('href', '#/build/catalog?open=bring-in');
    await expect(view(page).locator('[data-cfpick="found|s3-bucket"]'), 'never listed a second time').toHaveCount(0);
    await open(page, '#/build/new?goal=offer&step=1&use=s3-bucket&from=palette', { as: 'pat' }); // team platform offers it (flow audit C1)
    await expect(page, 'the old Accept address, its query kept').toHaveURL(/#\/build\/offer\/s3-bucket\?accept=1&from=palette$/);
    await expect(page.getByRole('dialog'), 'the one Declare drawer opens').toBeVisible({ timeout: 10_000 });
  });
});

test.describe('UC-OFFER-ACCEPT', () => {
  // maintainer finding (the U04 class): the Declare dialog's owner is the one entity picker, fed from the fleet: it lists the
  // teams, starts at your team, refuses one that does not exist, and the version reads semver before anything is planned
  test('[UC-OFFER-ACCEPT] edge: the Declare owner is picked from the teams Pacto reads and the version reads semver', async ({ page }) => {
    await open(page, '#/build/offer/gcs-bucket?accept=1', { as: 'pat' });
    const d = page.getByRole('dialog');
    const owner = d.locator('[data-declf="owner"]');
    await expect(owner, 'the one picker').toHaveAttribute('data-entity-pick', 'team');
    await expect(owner, 'your own team first').not.toHaveValue('');
    const teams = await d.locator('[data-entity-fld="team"] + datalist option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value));
    expect(teams.length, 'it lists the teams').toBeGreaterThan(1);
    // a field says it is invalid once it is left (round 3 W15, use:form), never while it is typed
    await owner.fill('no-such-team-e2e');
    await owner.blur();
    await expect(d.locator('[data-code="ArgumentInvalid"]')).toContainText('No team is called no-such-team-e2e');
    await expect(d.locator('[data-cf-review]'), 'nothing is planned for a team that does not exist').toBeDisabled();
    await owner.fill(teams[0]);
    await d.locator('[data-declf="version"]').fill('v1');
    await expect(d.locator('[data-cf-review]'), 'a version that is not semver waits').toBeDisabled();
    await d.locator('[data-declf="version"]').fill('1.0.0');
    await expect(d.locator('[data-cf-review]')).toBeEnabled();
  });
});
