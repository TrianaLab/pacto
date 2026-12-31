import { test, expect } from '@playwright/test';
import { openPort, view, api, noErrors } from './vulnPort';

// W9 (B5, D9): a decision draws the server's judgement and nothing of its own. On a held change of the demo, the served
// warnings (an advisory on the open vulnerabilities of the version it moves to, or that Pacto cannot tell them) come first,
// right under the header; Approve's confirm step lists exactly the gates the step evaluation serves with accept, each an
// Unknown (a Fail or a Not applicable gate never asks), and every other unknown the operation serves; and the page says
// who the decision will be signed as.
test.describe.configure({ timeout: 180_000 });

type Unknown = { gate?: string; check: string };
type Gate = { type: string; name?: string; verdict: string; accept?: boolean; accepts?: Unknown[] };
type Held = { namespace: string; name: string; readOnly?: boolean };

test('a decision draws its served warnings first and accepts only the served unknowns', async ({ page }) => {
  const errs = await openPort(page, '#/delivery');
  const inbox = await api(page, '/api/delivery/inbox');
  const held: Held[] = (inbox.held ?? []).filter((h: Held) => !h.readOnly);
  expect(held.length, 'the demo holds a change the reader decides').toBeGreaterThan(0);
  // the change on a version with an open critical advisory when the demo holds one, else the first one held
  const ops = await Promise.all(held.map((h) => api(page, `/api/delivery/operations/${h.namespace}/${h.name}`)));
  const i = Math.max(0, ops.findIndex((o) => (o.warnings ?? []).some((w: { severity: string }) => w.severity === 'critical')));
  const h = held[i], op = ops[i];
  expect(op.warnings?.length, 'a change that moves a version serves its advisory warning').toBeGreaterThan(0);
  await page.goto(`/index.html?live=0#/delivery/decisions/${encodeURIComponent(h.namespace)}/${encodeURIComponent(h.name)}`);
  const v = view(page);
  const warns = v.locator('[data-dec-warnings]');
  await expect(warns).toBeVisible({ timeout: 60_000 });
  await expect(warns).toContainText(op.warnings[0].text);
  // first: right under the page header, before the gates
  const gates = v.locator('section[aria-labelledby="dg-h"]');
  if (await gates.count()) expect(await warns.evaluate((w, g) => !!(w.compareDocumentPosition(g!) & Node.DOCUMENT_POSITION_FOLLOWING), await gates.elementHandle())).toBe(true);
  if (op.signAs) await expect(v.locator('[data-sign-as]')).toHaveText(`Will sign as ${op.signAs}.`);
  // the gates the server serves with accept are the only ones the confirm step asks, and each is an Unknown
  const step = await api(page, `/api/delivery/steps?namespace=${encodeURIComponent(h.namespace)}&operation=${encodeURIComponent(h.name)}`);
  const served: Gate[] = (step.steps?.[0]?.gates ?? []).filter((g: Gate & { in?: boolean }) => g.in);
  for (const g of served.filter((x) => x.accept)) expect(g.verdict, `${g.type} asks for acceptance`).toBe('Unknown');
  const approve = view(page).locator('.ph [data-act^="approve:"]').first();
  if (await approve.count()) {
    await approve.click();
    await page.locator('[data-confirm]').waitFor({ timeout: 30_000 });
    const asked = await page.locator('[data-accept-gate]').evaluateAll((xs) => xs.map((x) => (x as HTMLElement).dataset.acceptGate));
    // and a row of its own for every other unknown the operation serves (a check no gate draws, the advisory unknown of an
    // unread vulnerability state): what is ticked is every unknown the record signs
    const drawn = served.filter((g) => g.accept).flatMap((g) => g.accepts ?? []);
    const rest = ((op.accepts ?? []) as Unknown[]).filter((u) => !drawn.some((x) => (x.gate ?? '') === (u.gate ?? '') && x.check === u.check)).map((u) => `unknown:${u.gate ?? ''}/${u.check}`);
    expect(asked.sort()).toEqual([...served.filter((g) => g.accept).map((g) => g.name || g.type), ...rest].sort());
  }
  noErrors(errs);
});
