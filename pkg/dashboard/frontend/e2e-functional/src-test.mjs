// src-test on the real build: Data sources, the Connect pattern and Add a cluster over the demo engine's answers.
// Publishing a source arrives with 511-S9 (the flow checks the values, then says so); a cluster joins through Add a cluster.
import { pageKit } from './kit.mjs';
import { signInAgain } from './env.mjs';
const { open, ok, done } = await pageKit();
for (const theme of ['light', 'dark']) for (const [w, h] of [[1440, 900], [390, 844]]) {
  const p = await open(w, h, theme); const T = `${w} ${theme}`;
  await p.go('#/build/path/sources');
  ok(await p.locator('#app .ph a.btn.primary', { hasText: 'Connect a data source' }).isVisible() && /\S/.test(await p.textContent('#app [data-src-gap]')), `${T} #/build/path/sources: Connect a data source (primary) and the one-sentence gap summary`);
  ok((await p.locator('#src-cards .src-c').count()) === 12, `${T} one card per kind of source (${await p.locator('#src-cards .src-c').count()})`);
  ok(await p.locator('#src-cards .src-c.src-none').count() > 0 && /connected/.test(await p.textContent('#src-cards')), `${T} cards say connected or not connected, never invented`);
  // W35 RC37 (a701b7d1d): a found cluster has one home and one verb, Join <cluster> from Add a cluster
  if (await p.locator('.src-sug a').count()) { const j = p.locator('.src-sug a[data-found-home^="cluster:"]').first(); ok(await j.isVisible() && /^Join \S/.test((await j.textContent()).trim()) && /^#\/build\/path\/clusters\/add\?/.test(await j.getAttribute('href') || ''), `${T} a cluster Pacto found is offered to join`); }
  if (theme === 'light') await p.scan(`${T} #/build/path/sources`);
  await p.locator('#app .ph a.btn.primary', { hasText: 'Connect a data source' }).click(); await p.settle();
  ok(/step=1/.test(await p.hash()) && /What/.test(await p.textContent('#app .pipe')) && await p.locator('#app .dcard.pick').count() >= 9, `${T} Connect: What lists every kind`);
  // a source is the platform team's to publish (cold test 12 B8): pat (team platform) walks Connect to its publish
  await p.go('&as=pat#/build/path/sources/connect?kind=argocd&step=2');
  ok(/Choices/.test(await p.textContent('#app .pipe [aria-current="step"]')), `${T} Connect: Choices for Argo CD`);
  const ep = p.locator('#app input[data-f="ep"]'); await ep.fill('ftp://nope'); await ep.press('Enter'); await p.settle();
  // the server says which mistake it judges first (an ftp URL to a host outside sources.allowedHosts: HostNotAllowed, pkg/block
  // checkSourceDoc), so the field shows that code, whichever it is
  ok((await p.locator('#app #src-ep-e[data-code]:not([hidden])').count()) > 0 && /\S/.test(await p.textContent('#app #src-ep-e')) && /* the code rides on the message, which says it in plain words (raw-code) */ (await p.getAttribute('#app .flow-nav [data-next]', 'aria-disabled')) === 'true', `${T} an invalid endpoint is refused with its code and blocks Next`);
  await p.locator('#app input[data-f="ep"]').fill('https://argocd.acme.example'); await p.locator('#app input[data-f="ep"]').press('Enter'); await p.settle(); // under the demo's sources.allowedHosts (*.acme.example)
  ok((await p.getAttribute('#app .flow-nav [data-next]', 'aria-disabled')) === null, `${T} a valid endpoint unblocks Next`);
  const named = await p.locator('#app input[data-f="name"]').inputValue();
  // Review and publish is the one drawer (ChangeFlow drawer): Next lands on its button, which opens it
  await p.click('#app .flow-nav [data-next]'); await p.settle(); if (!(await p.locator('[data-cf-publish]').count())) { await p.click('#app [data-cf-review]'); await p.settle(); }
  ok(/What changes/.test(await p.textContent('body')), `${T} Preview the impact`);
  ok(/Read only: Pacto never writes to Argo CD/.test(await p.textContent('body')) && /Pacto checks the document, the allowed hosts/.test(await p.textContent('body')), `${T} Review says what Pacto reads and what it checked`);
  await p.click('[data-cf-publish]'); await signInAgain(p); await p.waitForFunction(() => !!document.querySelector('[data-cf-result]'), null, { timeout: 15000 }).catch(() => {});
  // R6-12: the one Result is Connect's done step; it names the source the review published, never the next free name
  const res = await p.textContent('[data-cf-result]').catch(() => '');
  ok(new RegExp(`Source ${named} is connected`).test(res) && /Pacto reads Argo CD on its next snapshot/.test(res) && /step=done&(?:\S+&)?ref=oci%3A%2F%2F\S+%40sha256%3A[0-9a-f]{64}/.test(await p.evaluate(() => location.hash)), `${T} Publish signs the source declaration and the address names it by its digest`);
  await p.go('#/build/path/sources/connect?kind=k8s&step=2'); ok(await p.locator('#app a[href="#/build/path/clusters/add"]').count() >= 1, `${T} a cluster connects by joining the fleet: Add a cluster`);
  await p.go('#/build/path/clusters/add');
  ok(await p.locator('#app .card', { hasText: 'Clusters Pacto found' }).isVisible() && await p.locator('#app .card', { hasText: 'In the fleet' }).isVisible(), `${T} Add a cluster: found clusters and the fleet`);
  const man = await p.textContent('#app'); ok(!/eyJ|sk-[A-Za-z0-9]{8}/.test(man), `${T} the install never shows a secret`);
  if (theme === 'light') await p.scan(`${T} add-cluster`);
  if (await p.locator('#app a.btn', { hasText: 'Join' }).count()) { await p.locator('#app a.btn', { hasText: 'Join' }).first().click(); await p.settle(); ok(/Requested[\s\S]*Member installed[\s\S]*Approved[\s\S]*Joined/.test(await p.textContent('#app .join-life')) && await p.locator('#app .join-st').isVisible(), `${T} Join shows the join lifecycle and the member's state`); }
  await p.go('#/build/path/sources/k8s-production'); ok(/What does this source tell Pacto\?/.test(await p.textContent('#app')) && await p.locator('#app .aud-mini').count() === 1, `${T} a source page asks what it tells Pacto and has its Audit log section`);
  ok(!(await p.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)), `${T} no horizontal scroll`);
  await p.context().close();
}
await done('sources and clusters');
