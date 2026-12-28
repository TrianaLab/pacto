// fact-divergence-probe: each rule of fact-divergence-lib.mjs fires on a constructed page that breaks it, and stays quiet on
// one that keeps it. Every fact-divergence run runs these first (a rule that cannot fire proves nothing); PROBE=1 alone.
import * as ENV from './env.mjs';
import { COLLECT, queries, judge } from './fact-divergence-lib.mjs';
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');

const fig = (key, n, at = '{}', extra = '') => `<span class="fact" data-fact="${key}" data-fact-value="${n}" data-fact-at='${at}' ${extra}>${n} services</span>`;
const may = (ask, enabled, why = '') => `<button data-may-ask="${ask}" ${enabled ? '' : 'disabled aria-describedby="w"'}>Approve</button>${why ? `<span id="w">${why}</span>` : ''}`;
const known = (total, rows = []) => ({ known: true, total, rows });
const mayAns = (allowed, why = '') => known(1, [`allowed=${allowed}&why=${why}`]);
// [rule, name, pages [{route, html, served}], ctx, fires]
const CASES = [
  [1, 'one fact over one object reads two numbers on two routes', [{ route: '#/', html: '<h2>Errors <span data-fact="services.error" data-fact-of="payments" data-fact-value="8">✕ 8</span></h2>' }, { route: '#/teams/payments', html: '<h2>Errors <span data-fact="services.error" data-fact-of="payments" data-fact-value="9">✕ 9</span></h2>' }], {}, true],
  [1, 'one fact over one scope, read once, drawn two ways on two routes', [{ route: '#/', html: `<h2>Errors ${fig('services.error', 8)}</h2>`, served: { 'services.error|{}': known(9) } }, { route: '#/teams/payments', html: `<h2>Errors ${fig('services.error', 9)}</h2>`, served: { 'services.error|{}': known(9) } }], {}, true],
  [1, 'a figure differs from its served fact', [{ route: '#/', html: `<p>${fig('services.error', 8)}</p>`, served: { 'services.error|{}': known(9) } }], {}, true],
  [1, 'one fact reads one number everywhere and its served one', [{ route: '#/', html: `<p>${fig('services.error', 9)}</p>`, served: { 'services.error|{}': known(9) } }, { route: '#/x', html: `<p>${fig('services.error', 9)}</p>`, served: { 'services.error|{}': known(9) } }], {}, false],
  [1, 'two pages each draw the answer they read at two moments', [{ route: '#/', html: `<p>${fig('delivery.moving', 3)}</p>`, served: { 'delivery.moving|{}': known(3) } }, { route: '#/delivery', html: `<p>${fig('delivery.moving', 4)}</p>`, served: { 'delivery.moving|{}': known(4) } }], {}, false],
  [1, 'two surfaces of one page draw one fact two ways', [{ route: '#/', html: `<p>${fig('services.error', 8)}</p><ul><li>${fig('services.error', 9)}</li></ul>`, served: { 'services.error|{}': known(9) } }], {}, true],
  [7, 'a sum the registry declares differs from its parts on one page', [{ route: '#/', html: `<section><h2>To do</h2><p>${fig('todo.view', 18)} ${fig('todo.decide', 3)} ${fig('todo.fix', 14)} ${fig('todo.review', 0)}</p></section>` }], {}, true],
  [7, 'a sum the registry declares equals its parts', [{ route: '#/', html: `<section><h2>To do</h2><p>${fig('todo.view', 18)} ${fig('todo.decide', 3)} ${fig('todo.fix', 15)} ${fig('todo.review', 0)}</p></section>` }], {}, false],
  [7, 'a legend draws a headline and two of its parts, leaving one out', [{ route: '#/vulnerabilities/CVE-1', html: `<p>${fig('cve.affected', 3, '{"object":"CVE-1"}')}</p><p>${fig('cve.production', 1, '{"object":"CVE-1"}')} ${fig('cve.idle', 0, '{"object":"CVE-1"}')}</p>` }], {}, true],
  [7, 'a legend draws a headline and every part, adding up', [{ route: '#/vulnerabilities/CVE-1', html: `<p>${fig('cve.affected', 3, '{"object":"CVE-1"}')}</p><p>${fig('cve.production', 1, '{"object":"CVE-1"}')} ${fig('cve.runningElsewhere', 2, '{"object":"CVE-1"}')} ${fig('cve.idle', 0, '{"object":"CVE-1"}')}</p>` }], {}, false],
  [7, 'a subset draws more than its whole', [{ route: '#/', html: `<p>${fig('todo.fix', 16)}</p><p>${fig('problems.open', 15)}</p>` }], {}, true],
  [7, 'a share drawn beside its whole without saying "of"', [{ route: '#/metrics', html: `<p>median over ${fig('metric.leadTime', 80, '{"window":"90d"}')} promotions</p><p>${fig('metric.promotions', 114, '{"window":"90d"}')}</p>` }], {}, true],
  [7, 'a share drawn beside its whole says it "of" the whole', [{ route: '#/metrics', html: `<p>median over ${fig('metric.leadTime', 80, '{"window":"90d"}')} of 114 promotions</p><p>${fig('metric.promotions', 114, '{"window":"90d"}')}</p>` }], {}, false],
  [7, 'a To do says nothing to do over open problems, naming nobody', [{ route: '#/services/orders-service', html: `<p data-none="todo.fix" data-fact-at='{"service":"orders-service"}'>Nothing to do on orders-service.</p>`, served: { 'problems.open|{"service":"orders-service"}': known(3) } }], {}, true],
  [7, 'a To do with no problem of yours names who fixes the open ones', [{ route: '#/services/orders-service', html: `<p data-none="todo.fix" data-fact-at='{"service":"orders-service"}' data-none-reason>Nothing for you to do: team commerce fixes its 3 problems.</p>`, served: { 'problems.open|{"service":"orders-service"}': known(3) } }], {}, false],
  [7, 'a To do says nothing to do with no open problem', [{ route: '#/services/a', html: `<p data-none="todo.fix" data-fact-at='{"service":"a"}'>Nothing to do on a.</p>`, served: { 'problems.open|{"service":"a"}': known(0) } }], {}, false],
  [7, 'an environment draws Stages to look at with no way to them', [{ route: '#/delivery', html: `<p>${fig('environment.attention', 13, '{"object":"prod"}')} to look at</p>` }], {}, true],
  [7, 'an environment draws Stages to look at as a link to them', [{ route: '#/delivery', html: `<p><a href="#/delivery?focus=env:prod">${fig('environment.attention', 13, '{"object":"prod"}')} to look at</a></p>` }], {}, false],
  [7, 'one request reads two states on two pages', [{ route: '#/offerings/requests', html: '<ul><li><span data-state-of="request:a/cache" data-state-word="Creating">cache · Creating, step 3 of 4</span></li></ul>' }, { route: '#/services/a', html: '<ul><li><span data-state-of="request:a/cache" data-state-word="Claimed, not created">Claimed, not created</span></li></ul>' }], {}, true],
  [7, 'one request reads one state on two pages', [{ route: '#/offerings/requests', html: '<ul><li><span data-state-of="request:a/cache" data-state-word="Claimed, not created">x</span></li></ul>' }, { route: '#/services/a', html: '<ul><li><span data-state-of="request:a/cache" data-state-word="Claimed, not created">y</span></li></ul>' }], {}, false],
  [7, 'a canvas disc shows part of its domain without saying so', [{ route: '#/', html: `<canvas data-groups='[{"key":"payments","kind":"domain","n":29,"of":32,"said":"29 services"}]'></canvas>` }], {}, true],
  [7, 'a canvas disc says it shows 29 of 32', [{ route: '#/', html: `<canvas data-groups='[{"key":"payments","kind":"domain","n":29,"of":32,"said":"29 of 32 services shown"}]'></canvas>` }], {}, false],
  [7, 'a lens banner with no count', [{ route: '#/?lens=unowned', html: '<div data-lens="unowned">No owner lens. Showing services with no owner across everything.</div>' }], {}, true],
  [7, 'a lens banner with its count', [{ route: '#/?lens=unowned', html: `<div data-lens="unowned">No owner lens. ${fig('services.unowned', 12)}.</div>` }], {}, false],
  [7, 'a Stage cannot name the version its served versions name', [{ route: '#/stages/orders-service/prod', html: '<p>prod · orders-service: a version Pacto cannot name runs in prod</p>', served: { 'service.versionStates|{"object":"orders-service"}': known(1, ['1.2.0\trunning\tprod,test']) } }], {}, true],
  [7, 'a Stage names the version that runs there', [{ route: '#/stages/orders-service/prod', html: '<p>prod · orders-service: 1.2.0 runs in prod</p>', served: { 'service.versionStates|{"object":"orders-service"}': known(1, ['1.2.0\trunning\tprod,test']) } }], {}, false],
  [7, 'a Stage that runs nothing Pacto names says so', [{ route: '#/stages/a/prod', html: '<p>a version Pacto cannot name runs in prod</p>', served: { 'service.versionStates|{"object":"a"}': known(1, ['1.0.0\tnext\t']) } }], {}, false],
  [1, 'a fact said in words reads another number than its figure on another route', [{ route: '#/', html: `<p>${fig('services.staged', 14, '{"object":"prod"}')}</p>`, served: { 'services.staged|{"object":"prod"}': known(14) } }, { route: '#/build/path', html: '<p>Services here 32 services: open one</p>', said: [{ key: 'services.staged', scope: { object: 'prod' }, total: 32, text: '32 services' }], served: { 'services.staged|{"object":"prod"}': known(14) } }], {}, true],
  [2, 'a heading counts 3 over 2 rows', [{ route: '#/', html: `<section><h3>Consumers ${fig('service.consumers', 3)}</h3><ul><li><a href="#/services/a">a</a></li><li><a href="#/services/b">b</a></li></ul></section>`, served: { 'service.consumers|{}': known(3) } }], {}, true],
  [2, 'a heading counts 3 over 2 rows and "+1 more"', [{ route: '#/', html: `<section><h3>Consumers ${fig('service.consumers', 3)}</h3><ul><li><a href="#/services/a">a</a></li><li><a href="#/services/b">b</a></li></ul><p>+1 more</p></section>`, served: { 'service.consumers|{}': known(3) } }], {}, false],
  [3, 'a settled page says it could not read', [{ route: '#/', html: '<h2>Fix</h2><p>Pacto could not read the problems, so what to fix is unknown</p>' }], {}, true],
  [3, 'a figure drawn unknown while the served fact is known', [{ route: '#/', html: `<span class="fact" data-fact="todo.fix" data-fact-at='{}' title="problem: unknown, Pacto cannot tell">unknown</span>`, served: { 'todo.fix|{}': known(15) } }], {}, true],
  [3, 'an empty fixture says unknown', [{ route: '#/audit', html: '<p>Reading unknown of unknown</p>' }], { empty: true }, true],
  [3, 'a limitation that names the source it could not read is the true state', [{ route: '#/', html: '<ul><li>Declaration unverified: Pacto could not read the Pacto targets where inferred services from source scale-fleet run (services: 4, namespaces: 3)</li></ul>' }], {}, false],
  [3, 'a failed fixture may say it could not read', [{ route: '#/', html: '<p>Pacto could not read the problems</p>' }], { failed: true }, false],
  [4, 'one service reads ✓ on a tile and ✕ in a list', [{ route: '#/teams/payments', html: '<ul><li class="tile"><a href="#/services/card-tokens">card-tokens</a> <i class="g g-ok"></i></li></ul>' }, { route: '#/', html: '<ul><li><a href="#/services/card-tokens">card-tokens</a> <span class="g g-err">✕</span></li></ul>' }], {}, true],
  [4, 'one service reads ✕ everywhere', [{ route: '#/teams/payments', html: '<ul><li><a href="#/services/card-tokens">card-tokens</a> <i class="g g-err"></i></li></ul>' }, { route: '#/', html: '<ul><li><a href="#/services/card-tokens">card-tokens</a> <span class="g g-err">✕</span></li></ul>' }], {}, false],
  [5, 'a view-only person is offered what the served answer refuses', [{ route: '#/offerings', html: may('@offering:cache|request', true), served: { 'person.may|{"object":"@offering:cache|request"}': mayAns(false, 'view') } }], {}, true],
  [5, 'a known owner reads as unknown to the gate', [{ route: '#/stages/pay-agent/prod', html: may('@stage:pay-agent/prod|operate', false, 'Pacto has not read which team owns it, so who may act on it is unknown'), served: { 'person.may|{"object":"@stage:pay-agent/prod|operate"}': mayAns(false, 'noowner'), 'object.owner|{"object":"stage:pay-agent/prod"}': known(1, ['team:payments']) } }], {}, true],
  [5, 'a control refused for a person the served answer allows', [{ route: '#/delivery/decisions/x', html: may('@team:growth|decide', false, 'You have view-only access: team growth can decide it.'), served: { 'person.may|{"object":"@team:growth|decide"}': mayAns(true) } }], {}, true],
  [5, 'a To do badge differs from the served todo fact', [{ route: '#/', html: `<nav aria-label="x">${fig('todo.own', 19)}</nav>`, served: { 'todo.own|{}': known(18) } }], {}, true],
  [5, 'a false "change nobody made" toast', [{ route: '#/', html: '', toasts: ['19 things left your to-do: Pacto read a change nobody on this page made.'] }], {}, true],
  [5, 'a control offered exactly when allowed', [{ route: '#/', html: may('@service:a|publish', true), served: { 'person.may|{"object":"@service:a|publish"}': mayAns(true) } }], {}, false],
  [5, 'a view-only person is offered a write outside the permission path', [{ route: '#/offerings', html: '<button class="btn">Add to a service</button>' }], { viewOnly: true }, true],
  [5, 'a person who may change things sees a write outside the permission path', [{ route: '#/offerings', html: '<button class="btn">Add to a service</button>' }], {}, false],
  [6, 'a page showing one team draws a fleet figure', [{ route: '#/delivery?show=media-team', html: `<p>${fig('delivery.passed', 18)}</p>`, served: { 'delivery.passed|{}': known(18), 'delivery.passed|{"team":"team:media"}': known(0) } }], {}, true],
  [6, 'a team address under a fleet lens draws a team figure', [{ route: '#/?show=payments&lens=unowned', html: `<p>${fig('services', 4, '{"team":"team:payments"}')}</p>`, served: { 'services|{"team":"team:payments"}': known(4) } }], {}, true],
  [6, 'a team address under a fleet lens draws the fleet\'s figure', [{ route: '#/?show=payments&lens=unowned', html: `<p>${fig('services', 40)}</p>`, served: { 'services|{}': known(40) } }], {}, false],
  [6, 'a team address under a team lens draws a fleet figure', [{ route: '#/?show=payments&lens=security', html: `<p>${fig('security.advisories', 9)}</p>`, served: { 'security.advisories|{}': known(9), 'security.advisories|{"team":"team:payments"}': known(2) } }], {}, true],
  [6, 'a page showing one team draws a figure the server takes no team for', [{ route: '#/audit?show=payments', html: `<p>${fig('audit.registries', 4)}</p>`, served: { 'audit.registries|{}': known(4), 'audit.registries|{"team":"team:payments"}': { known: false, failed: true, noTeam: true } } }], {}, false],
  [6, 'a page showing one team draws that team\'s figure', [{ route: '#/delivery?show=media-team', html: `<p>${fig('delivery.passed', 0, '{"team":"team:media"}')}</p>`, served: { 'delivery.passed|{"team":"team:media"}': known(0) } }], {}, false],
  [7, 'a page nobody typed in shows a field error', [{ route: '#/sources/connect?kind=cloud&step=2', html: '<div class="form"><label>Account<input aria-invalid="true" aria-label="Cloud account"></label></div><a class="btn" aria-disabled="true">Review</a><span class="more" data-act-why>Fix this before you continue: Cloud account is required: give aws:, gcp: or azure:</span>' }], {}, true],
  [7, 'a page nobody typed in says a check could not run', [{ route: '#/vulnerabilities/x?do=exception', html: '<span class="more" data-act-why>Pacto could not check these values (Pacto refused the request at accept vulnerability.reason: cannot be empty), so they cannot be used yet.</span>' }], {}, true],
  [7, 'a page nobody typed in says the next step to take', [{ route: '#/sources/connect?kind=cloud&step=2', html: '<div class="form"><label>Account<input aria-label="Cloud account"></label><p class="ferr" hidden></p></div><span class="more" data-act-why>Fill in the cloud account to continue.</span>' }], {}, false],
  [7, 'a background refresh unmounts an open drawer', [{ route: '#/sources/connect?kind=argocd&step=3', html: '<p>x</p>', refreshLost: ['drawer "Review and publish"'] }], {}, true],
  [7, 'a next step lands on a page that focuses nothing of what it names', [{ route: '#/services/orders-service?edit=1&focus=http', html: '', landing: { drawn: true, notFound: false, unknown: '', focused: false, acts: [], text: 'Serve the protocol the http interface declares', from: '#/ drill', focus: 'http' } }], {}, true],
  [7, 'a next step to do something lands where every control is refused', [{ route: '#/build/path', html: '', landing: { drawn: true, notFound: false, unknown: '', focused: true, acts: [{ label: 'Add an environment', enabled: false, ask: true }], text: 'Next: Choose where new-svc runs', from: '#/services/new-svc', focus: '' } }], {}, true],
  [7, 'a next step lands focused where the reader can act', [{ route: '#/services/orders-service?edit=1&focus=http', html: '', landing: { drawn: true, notFound: false, unknown: '', focused: true, acts: [{ label: 'Review and publish', enabled: true, ask: true }], text: 'Serve the protocol the http interface declares', from: '#/ drill', focus: 'http' } }], {}, false],
  [7, 'a page says one restriction twice', [{ route: '#/stages/orders-service/prod', html: '<p>Only team commerce can operate orders-service. Ask Carol or open the team.</p><section><p>Only team commerce can operate orders-service. Ask Carol or open the team.</p></section>' }], {}, true],
  [7, 'a page offers one action twice to one place', [{ route: '#/vulnerabilities/x', html: '<a class="btn" href="#/x?do=plan">Plan the upgrade</a><div><a class="btn" href="#/x?do=plan">Plan the upgrade</a></div>' }], {}, true],
  [7, 'a list repeats a sentence on its rows', [{ route: '#/delivery/published', html: '<ul><li><p>Publishing does not deliver it: each environment takes it as its level says.</p></li><li><p>Publishing does not deliver it: each environment takes it as its level says.</p></li></ul>' }], {}, false],
  // rule 5, one identity (R17-20): one team drawn in two spellings on one page, and in its one name everywhere
  [5, 'one team drawn as commerce-team and commerce', [{ route: '#/teams/payments', html: '<ul><li><a href="#/teams/commerce-team">commerce-team</a></li><li><a href="#/teams/commerce">commerce</a></li><li><a href="#/teams/commerce?tab=all">All</a></li></ul>' }], {}, true],
  [5, 'one team drawn in its one name', [{ route: '#/teams/payments', html: '<ul><li><a href="#/teams/commerce" data-ent="team:commerce">commerce</a></li><li><a href="#/teams/commerce">team commerce</a></li></ul>' }], {}, false],
  // rule 7, person lane (R17-04): a person-scoped figure on a fleet card, and the same figure addressed to its reader
  [7, 'a person-scoped figure drawn as the fleet\'s', [{ route: '#/', html: `<article class="card"><h3>Breaking-change impact</h3><p>${fig('todo.decide', 3)} wait at a gate.</p></article>` }], {}, true],
  [7, 'a person-scoped figure addressed to its reader', [{ route: '#/', html: `<article class="card"><h3>Delivery</h3><p>${fig('todo.own.decide', 3)} for you</p></article>` }], {}, false],
  [7, 'a fleet figure on a fleet card', [{ route: '#/', html: `<article class="card"><h3>Breaking-change impact</h3><p>${fig('decisions.waiting', 3)} wait at a gate.</p></article>` }], {}, false],
];

const b = await chromium.launch(); const pg = await b.newPage(); const bad = [];
for (const [rule, name, pages, ctx, fires] of CASES) {
  const read = [];
  for (const x of pages) {
    await pg.setContent(`<div id="app">${x.html}</div>`);
    await pg.evaluate((said) => { window.__pactoFactsSaid = () => said; }, x.said || []);
    const obs = await pg.evaluate(COLLECT); obs.toasts = x.toasts || []; obs.refreshLost = x.refreshLost || []; if (x.landing) obs.landing = x.landing;
    // every served read judge needs is in the case (a probe that forgot one would pass for the wrong reason)
    const served = x.served || {}; for (const [k, at] of queries(obs, x.route)) if (!(k + '|' + at in served)) served[k + '|' + at] = { known: true, total: obs.figs.find((f) => f.key === k)?.n ?? 0, rows: [] };
    read.push({ route: x.route, obs, served });
  }
  const got = judge(read, ctx).filter((v) => v.a === rule);
  if (fires !== got.length > 0) bad.push(`rule ${rule}: "${name}" ${fires ? 'did not fire' : `fired: ${got.map((v) => v.seen).join('; ')}`}`);
}
await b.close();
for (const x of bad) console.log('FAIL probe ' + x);
console.log(bad.length ? `FACT-DIVERGENCE PROBES FAIL ${bad.length}` : `fact-divergence probes: ALL PASS (${CASES.length} constructed pages, each rule fires and holds)`);
if (bad.length) process.exit(1);
