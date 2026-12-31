// prod-test on the real build (#600 M15c): producers and cloud identity in Build > The catalog, their one home, as the real product
// reads them from /api/block/* (the demo engine's producer registry). Each producer with its version, digest, signer,
// what uses it and its health per cluster; Install a producer refuses an unpinned package (ParameterOutOfRange) and an
// untrusted publisher (BlockPublisherNotTrusted) at its field; the generated policy holds only what the offerings allow;
// a static credential is a warning; Check the identity says how to compare it; Pacto's own access is the claims of
// accepted offerings; deleting a producer an offering uses is refused BlockInUse; the offering page says who creates what.
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 1000);
// the producers' one home is Build > The catalog (8869af20e6): Data sources links there and draws none of its own
await p.go('&as=pat#/build/catalog?open=producers'); /* pat, of the platform team that owns the producers */ const c = p.locator('#producers'); await c.getByText('provider-aws 1.14.0').first().waitFor({ timeout: 20000 }).catch(() => {});
const t = await c.innerText();
ok(/provider-aws\s+1\.14\.0/.test(t) && /cloudnative-pg\s+0\.23\.0/.test(t) && (await c.locator('.prod-l2 .mono[title*="sha256:"]').count()) >= 2 /* the digest in the version's tooltip */ && /used by postgresql/.test(t) && (await c.locator('[title^="signed by "]').count()) >= 1 /* the signer in the line's tooltip (text diet) */ && /hub-eu-west\s*: healthy/.test(t), 'Producers: each one per cluster with version, digest, signer, what uses it and health');
ok(/eu-prod\s*: missing, needed/.test(t) && (await c.locator('button', { hasText: 'Install on missing clusters' }).count()) >= 1, 'a producer missing where an offering needs it says so and offers to install it');
await p.click('[data-prinstall]'); const ref = p.locator('[data-pi="ref"]');
// the plan checks the package as it is typed (a FieldCheck): a refusal shows at the field and holds Plan the install (det3 rule)
const plan = async (v) => { await ref.fill(v); await ref.press('Tab'); await p.waitForTimeout(600); return p.locator('.prod-inst').evaluate((e) => e.innerText + ' ' + [e, ...e.querySelectorAll('[data-code]')].map((x) => x.getAttribute('data-code') || '').join(' ')); };
{ const e = await plan('xpkg.upbound.io/upbound/provider-aws-ec2:v1.14.0'); ok(/ParameterOutOfRange/.test(e) && /digest/.test(e) && (await ref.getAttribute('aria-invalid')) === 'true' && (await p.locator('.prod-inst [data-ferr="package"]').count()) === 1 && (await p.locator('.prod-inst [data-cf-review]').isDisabled()), `an unpinned package is refused at its field, which holds Plan the install: pin it by digest (${e.slice(0, 90)})`); }
{ const e = await plan('xpkg.example.io/stranger/provider-x:v1@sha256:' + 'a'.repeat(64)); ok(/BlockPublisherNotTrusted/.test(e), `an untrusted publisher is refused: BlockPublisherNotTrusted (${e.slice(0, 90)})`); }
{ const e = await plan('xpkg.upbound.io/upbound/provider-aws-ec2:v1.14.0@sha256:' + 'b'.repeat(64)); ok(!/ParameterOutOfRange|BlockPublisherNotTrusted|ArgumentInvalid/.test(e), `a pinned package from a trusted publisher plans (${e.replace(/\s+/g, ' ').slice(0, 90)})`); }
const pol = JSON.parse(await p.locator('.ci-pol').innerText()); const acts = pol.Statement.flatMap((s) => [].concat(s.Action));
ok(acts.length > 0 && acts.every((a) => /^rds:/.test(a)) && !acts.some((a) => /\*|iam:|ec2:/.test(a)), `the generated policy holds only what the offerings allow (${acts.length} actions)`);
await p.evaluate(() => { const s = document.querySelector('[data-ci="mode"]'); s.value = 'Secret'; s.dispatchEvent(new Event('change', { bubbles: true })); }); await p.waitForTimeout(300);
ok(/Long-lived secret; prefer workload identity/.test(await c.innerText()), 'a static credential is shown as a warning, its key from your secrets store');
await p.click('[data-cicheck]'); await p.waitForTimeout(300); ok(/pacto block test producer\/provider-aws --cluster hub-eu-west --attached-policy attached\.json: it compares it with the generated one/.test(await c.innerText()), 'Check the identity says how to compare the attached policy with the generated one');
ok(/Pacto may create only the claims of accepted offerings/.test(t), "Pacto's own access is shown: only the claims of accepted offerings");
await p.click('[data-del="producer:provider-aws"]'); await p.locator('#dlg-root [data-refusal], #dlg-root .callout').first().waitFor({ timeout: 15000 }).catch(() => {});
{ const d = await p.locator('#dlg-root [data-refusal], #dlg-root .callout').first().evaluate((e) => e.innerText + ' ' + [e, ...e.querySelectorAll('[data-code]')].map((x) => x.getAttribute('data-code') || '').join(' ')).catch(() => ''); ok(/BlockInUse/.test(d) && /postgresql/.test(d), `deleting a producer an offering uses is refused: BlockInUse with the offering (${d.slice(0, 90)})`); }
await p.keyboard.press('Escape');
await p.go('#/offerings/postgresql?tab=built'); /* How it is built */ await p.evaluate(() => document.querySelectorAll('#app details').forEach((d) => (d.open = true))); await p.waitForTimeout(300);
ok(/Pacto creates the request; \S+'s producer creates the resource with its own cloud identity, limited to what this offering allows/.test(await p.locator('#app').innerText()), 'the offering page says who creates what, with which identity');
await p.go('#/sources?focus=src:crossplane'); await p.scan('Crossplane');
await done('producers and cloud identity');
