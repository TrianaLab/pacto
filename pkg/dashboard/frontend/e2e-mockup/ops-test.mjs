import * as ENV from './env.mjs';
import { arrivesGate } from './arrives.mjs'; await arrivesGate('ops-test'); // on the real build: the arrives-with expectations of jobs.yaml
import { realGate } from './real.mjs'; await realGate('ops-test'); // on the real build: the same behaviours read from the real page (ops-test.real.mjs)
// Governed day-2 operations, break-glass, levels (observe / govern / platform + scope), the model starter and agent-service.
const { memServe } = await import('./serve-mem.mjs'); /* the mockup from memory, no single-threaded server in the loop */
const NM = ENV.NM;
const fs = await import('fs'); const DET = fs.readFileSync(ENV.DET, 'utf8');
const { chromium } = await import(NM + 'playwright/index.mjs'); const AxeBuilder = (await import(NM + '@axe-core/playwright/dist/index.mjs')).default;
const BASE = ENV.PAGE + '?live=0';
const b = await chromium.launch(); const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m); const errs = [];
const ctx = await b.newContext({ viewport: { width: 1440, height: 1000 } }); await memServe(ctx); await ctx.addInitScript(DET); const p = await ctx.newPage(); p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { for (let i = 0; i < 4; i++) { try { await p.goto(BASE + '&n=' + Math.random() + h); break; } catch { await p.waitForTimeout(400); } } await p.waitForTimeout(900); };
const setLevel = (v) => p.evaluate((x) => { const A = JSON.parse(localStorage.getItem('pacto-settings-applied') || '{}'); }, v);
await go('#/services/payments-api');
ok(await p.locator('.ops [data-op]').count() === 8, 'a service shows the Operations group: restart, scale, rotate secret, pause, resume, roll back, restore, break-glass');
ok(/Changed without a plan/.test(await p.textContent('#app')) && /kubectl edit deployment/.test(await p.textContent('.noplan')) && /bob@acme\.io/.test(await p.textContent('.noplan')) && /does not block/.test(await p.textContent('.noplan')), 'a change without a plan shows as a finding naming who did it, never blocking');
await p.click('.ops [data-op^="scale-override|"]'); await p.waitForTimeout(300); let d = await p.textContent('#dlg-root');
ok(/reverts at \d\d:\d\d/.test(d) && /agents may prepare; production needs an approval/.test(d) && /pacto delivery operation scale-override/.test(d) && /pacto_delivery_operation_plan \{type: scale-override/.test(d) && !/kubectl(?!.*break-glass)/.test(d.replace(/break-glass only[^.]*/g, '')), 'Scale: replicas, a mandatory expiry ("reverts at"), who may run it, Code with the operation tool, no kubectl');
await p.click('#dlg-root [data-opgo]'); await p.waitForTimeout(200); ok(/ParameterRequired/.test(await p.textContent('#dlg-root')), 'a temporary override needs a reason (ParameterRequired)');
await p.fill('[data-opf="reason"]', 'traffic spike'); await p.click('#dlg-root [data-opgo]'); await p.waitForTimeout(400); ok(/production waits for an approval/.test(await p.textContent('#toast')), 'production operations wait for an approval');
await go('#/services/payments-api'); await p.click('.ops [data-op^="restart|"]'); await p.waitForTimeout(200); await p.click('#dlg-root [data-opgo]'); await p.waitForTimeout(300);
await go('#/audit?act=operated'); ok(await p.locator('.aud-e').count() >= 1 && /restart/.test(await p.textContent('.aud-list')), 'operations land in the Audit log');
await go('#/audit?act=changed%20without%20a%20plan'); ok(await p.locator('.aud-e').count() === 3 && /agent:ops-bot/.test(await p.textContent('.aud-list')), 'changes without a plan are in the Audit log with the identity, person or agent');
// staging: confirm with undo
await go('#/delivery?focus=env:staging'); ok(await p.locator('.mt-card .ops [data-op]').count() === 8, 'the Delivery zoom carries the same Operations group');
await p.click('.mt-card .ops [data-op^="restart|"]'); await p.waitForTimeout(200); await p.click('#dlg-root [data-opgo]'); await p.waitForTimeout(300); ok(await p.isVisible('#toast [data-undo]'), 'outside production: confirm with a 10-second undo');
// levels: observe shows only the prompt; govern proposes scale and rotate
await go('#/settings'); ok(/observe/.test(await p.textContent('#app')) && /govern/.test(await p.textContent('#app')) && /Scope/.test(await p.textContent('#app')) && /one namespace/i.test(await p.textContent('#app')), 'Settings: one write scale observe → govern → platform, and a separate Scope');
ok(/Level platform/.test(await p.textContent('#prof-level')) && !(await p.locator('text=Profile platform').count()), 'the sidebar names the level, not a profile');
await go('#/services/payments-api');
const L = await p.evaluate(() => { sessionStorage.setItem('pacto-settings-applied', JSON.stringify({ profile: 'observe' })); return [LEVEL(), opMode('restart'), opMode('scale-override')]; }); ok(L.join() === 'observe,prompt,prompt', `observe: operations show only the prompt and the command (${L})`);
const G = await p.evaluate(() => { sessionStorage.setItem('pacto-settings-applied', JSON.stringify({ profile: 'govern' })); const r = [opMode('restart'), opMode('pause'), opMode('scale-override'), opMode('rotate-secret')]; sessionStorage.removeItem('pacto-settings-applied'); return r; }); ok(G.join() === 'run,run,propose,propose', `govern: restart and pause run, scale and rotate are proposed through GitOps (${G})`);
const im = await p.evaluate(() => [setImpact('profile', 'platform', 'govern'), setImpact('scope', 'wholeCluster', 'oneNamespace')]); ok(/Stops: Pacto no longer applies/.test(im[0]) && /Requests:/.test(im[0]) && /no ClusterRole/.test(im[1]), 'moving a level says what it adds, the permissions it requests and what stops');
// break-glass
await go('#/settings'); ok(/read-only on workloads · operates through Pacto/.test(await p.textContent('#set-agents')), 'each agent identity shows its Kubernetes access');
await p.evaluate(() => localStorage.removeItem('pacto-breakglass')); await go('#/settings'); await p.click('[data-bg-req]'); ok(/ParameterRequired/.test(await p.textContent('#bg-err')), 'break-glass needs a reason');
await p.fill('[data-bg="reason"]', 'incident 4211: gateway stuck'); await p.click('[data-bg-req]'); await p.waitForTimeout(200); ok(/waits for a person/.test(await p.textContent('#breakglass')), 'a request waits for a person');
await p.click('[data-bg-ok]'); await p.waitForTimeout(200); ok(/active · \d+ min left/.test(await p.textContent('#breakglass')), 'approved: active with a countdown, it revokes itself');
await p.click('[data-bg-rev]'); await p.waitForTimeout(200); ok(/None\./.test(await p.textContent('#breakglass')), 'Revoke ends it');
await go('#/audit?act=break-glass%20approved'); ok(await p.locator('.aud-e').count() >= 1, 'break-glass steps are recorded in the Audit log');
await go('#/'); await p.click('#connect-btn'); await p.waitForTimeout(300); await p.click('.dlg [data-connect]'); await p.waitForTimeout(300); ok(/Operate through Pacto; use the cluster directly only for break-glass/.test(await p.textContent('#dlg-root')), 'the Connect panel says operate through Pacto'); await p.keyboard.press('Escape');
// model starter and the agent-service golden path
await go('#/build/new?from=starter&step=1'); ok(/AI/.test(await p.textContent('#app')) && /model/.test(await p.textContent('#app')), 'the starter catalog has model in an AI group');
await go('#/build/new?goal=offer&use=model&step=4'); const mt = await p.textContent('#app'); ok(/OPENAI_BASE_URL/.test(mt) && /never/i.test(mt) && /AIGatewayRoute|InferenceService/.test(mt) && /tokens\/min/.test(mt), 'model: an OpenAI-compatible endpoint and a Secret reference, a per-service quota, never the key');
const rc = await p.evaluate(() => [modelCheck([{ n: 'model', type: 'enum', values: ['x'], def: 'x' }])?.code, modelCheck(STARTER_SCHEMA.model.map((x) => (x.n === 'tokensPerMinute' ? { ...x, def: '900000' } : x)))?.code, modelCheck(STARTER_SCHEMA.model.map((x) => (x.n === 'model' ? { ...x, def: 'qwen2.5-32b' } : x)), 'production')?.code]);
ok(rc.join() === 'ClassNotOffered,ParameterOutOfRange,OfferingNotAccepted', `model refusals use catalog codes (${rc})`);
await go('#/golden-paths/agent-service'); ok(/What does agent-service generate/.test(await p.textContent('#app')) && /sandbox\.yaml/.test(await p.textContent('#app')) && /model\.yaml/.test(await p.textContent('#app')), 'agent-service shows what it generates');
for (const r of ['#/services/payments-api', '#/settings', '#/golden-paths/agent-service', '#/build/new?goal=offer&use=model&step=4']) { await go(r); const f = await p.evaluate(() => window.__vqa()); const ax = await new AxeBuilder({ page: p }).include('#app').analyze(); ok(!f.length && !ax.violations.length, `${r}: detectors ${f.length} ${f.slice(0, 2).map((x) => x.cat + ' ' + x.el).join(' | ')} axe ${ax.violations.map((v) => v.id).join(',') || 0}`); }
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `OPS FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'operations and levels: ALL PASS'); await b.close(); process.exit(out.some((x) => x.startsWith('FAIL')) ? 1 : 0);
