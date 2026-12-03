import * as ENV from './env.mjs';
import { realGate } from './real.mjs'; await realGate('aud-section-test'); // on the real build: the same behaviours read from the real page (M9)
// aud-section: every entity view carries a compact Audit log section (Amendment 2026-11-29 of 600) and it never shows an event
// about another object or outside the viewer's view. For each entity route: exactly one section; every row and Chain block is about
// the object or its children (the expectation is derived from the route and the fleet data, never from the section itself);
// "Open in Audit log" lands on a list with the same filter; the Agent line and the Code view carry `pacto fleet audit --object <ref>`
// and pacto_fleet_audit; a viewer who may not read platform settings sees no platform-object event, only a hidden count.
// Also: every entity route the visual suite knows (vqa-routes) has the section. Usage: node aud-section-test.mjs
const { memServe } = await import('./serve-mem.mjs');
const NM = ENV.NM;
const { chromium } = await import(NM + 'playwright/index.mjs');
const { ROUTES } = await import('./vqa-routes.mjs');
const BASE = ENV.PAGE + '?live=0';
const out = []; const ok = (c, m) => out.push((c ? 'ok   ' : 'FAIL ') + m);
// an entity route: the page of one object (list pages, flows and the Audit log itself are not)
const ENTITY = /^#\/(services\/[^/?]+(\/(contract|v\/[^/?]+))?(\?(?!.*declare).*)?$|offerings(\/[^/?]+)?(\?(?!.*accept).*)?$|golden-paths\/[^/?]+$|stages\/|clusters\/|sources\/(?!connect|add-cluster|touched)[^/?]+$|sources\?focus=src:|owners\/|domains\/|vulnerabilities\/CVE-2026|settings(\?(?!.*step).*)?$|build\?focus=gb:|build\?focus=env:[^/]+$|delivery\?focus=env:)/;
const CASES = ['#/services/payments-api', '#/services/legacy-billing', '#/services/payments-api/contract', '#/offerings/postgresql', '#/golden-paths/go-http-postgres',
  '#/build?focus=gb:no-critical-vulns', '#/stages/payments-api/production', '#/build?focus=env:production', '#/delivery?focus=env:staging', '#/clusters/eu-prod',
  '#/sources/k8s-production', '#/sources?focus=src:opencost', '#/sources?focus=src:core', '#/owners/payments-edge', '#/domains/payments', '#/offerings', '#/settings', '#/vulnerabilities/CVE-2026-48213'];
const RESTRICTED = ['#/offerings', '#/build?focus=gb:no-critical-vulns', '#/sources?focus=src:argocd', '#/services/payments-api', '#/clusters/eu-prod'];
const b = await chromium.launch(); const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } }); await memServe(ctx); const p = await ctx.newPage(); const errs = []; p.on('pageerror', (e) => errs.push(e.message));
const go = async (h) => { await p.goto(BASE + '&n=' + Math.random() + h); await p.waitForTimeout(500); };
// the expectation, in the page: which events may appear for this route (object and children), from the route and the fleet data
const expect = () => { const h = location.hash; const seg = h.split('?')[0].replace(/^#\//, '').split('/').map(decodeURIComponent); const f = new URLSearchParams(h.split('?')[1] || '').get('focus') || '';
  const blk = (e) => e.type !== 'contract' && e.type !== 'image'; const S = (names) => { const N = new Set(names); return (e) => N.has(e.name); };
  if (seg[0] === 'services' && (seg[2] === 'contract' || seg[2] === 'v')) { const { H } = historyOf(svcByName(seg[1])); const ver = (H.find((r) => r.ver === seg[3]) || H.filter((r) => !r.held).at(-1)).ver; return { ref: 'service/' + seg[1], ok: (e) => e.name === seg[1] && e.ver === ver }; }
  if (seg[0] === 'services') return { ref: 'service/' + seg[1], ok: S([seg[1]]) };
  if (seg[0] === 'offerings' && seg[1]) return { ref: 'offering/' + seg[1], ok: (e) => e.name === seg[1] && blk(e) };
  if (seg[0] === 'offerings') return { ref: 'catalog/platform', ok: (e) => blk(e) && ['platform-catalog', ...OFFERINGS.map((o) => o.n), ...GOLDEN.map((g) => g.n)].includes(e.name) };
  if (seg[0] === 'golden-paths') return { ref: 'golden-path/' + seg[1], ok: (e) => e.name === seg[1] && blk(e) };
  if (seg[0] === 'stages') return { ref: `stage/${seg[1]}/${seg[2]}`, ok: (e) => e.name === seg[1] && e.env === seg[2] };
  if (seg[0] === 'clusters') return { ref: 'cluster/' + seg[1], ok: S(F().nodes.filter((v) => !v.external && clustersOf(v).includes(seg[1])).map((v) => v.name)) };
  if (seg[0] === 'sources' && seg[1]) return { ref: 'source/' + seg[1], ok: S([seg[1]]) };
  if (seg[0] === 'sources' && f === 'src:core') return { ref: 'installation/pacto', ok: S(['pacto-install', 'pacto-settings', ...PACTO_SELF.map((x) => x[0])]) };
  if (seg[0] === 'sources') return { ref: 'source/' + f.slice(4), ok: S([f.slice(4)]) };
  if (seg[0] === 'owners') return { ref: 'team/' + seg[1], ok: S(svcRows().filter((v) => v.team === seg[1]).map((v) => v.name)) };
  if (seg[0] === 'domains') return { ref: 'domain/' + seg[1], ok: S(svcRows().filter((v) => v.domain === seg[1]).map((v) => v.name)) };
  if (seg[0] === 'vulnerabilities') { const a = advOf(seg[1]); return { ref: 'vulnerability/' + seg[1], ok: (e) => a.hits.some((x) => x.svc === e.name) && VACTS.includes(e.act) && (!e.vuln || e.vuln === a.id) }; }
  if (seg[0] === 'settings') return { ref: 'settings/pacto', ok: S(['pacto-settings']) };
  if (f.startsWith('gb:')) return { ref: 'gate/' + f.slice(3), ok: S([f.slice(3)]) };
  if (f.startsWith('env:')) { const id = f.slice(4); const nm = (seg[0] === 'delivery' ? lmModel().L : mGraph().L).rungs.find((r) => r.id === id)?.name || id; return { ref: 'environment/' + nm, ok: (e) => e.env === nm }; }
  return null; };
const check = (restricted) => p.evaluate(([src, restricted]) => { const X = eval(`(${src})`)(); const secs = [...document.querySelectorAll('#app .aud-mini')]; if (secs.length !== 1) return { err: `${secs.length} Audit log sections` };
  const s = secs[0]; const ev = (id) => audEvents().find((e) => e.id === id); const ids = [...s.querySelectorAll('[data-aev]')].map((x) => x.dataset.aev); const bad = ids.map(ev).filter((e) => !e || !X.ok(e) || (restricted && AUD_PLATFORM.has(e.type)));
  const open = [...s.querySelectorAll('a')].find((a) => a.textContent.trim() === 'Open in Audit log'); const line = s.querySelector('.agentline')?.textContent || '';
  return { ref: X.ref, rows: s.querySelectorAll('.aud-e').length, chain: s.querySelectorAll('.ch-blk, .ch-ref').length, bad: bad.map((e) => e ? `${e.name}@${e.ver} ${e.type} ${e.env}` : 'unknown id'), href: open?.getAttribute('href') || '', line, hid: s.querySelector('.aud-hid')?.textContent || '', code: !!document.querySelector('#app .ph .code-btn') }; }, [expect.toString(), restricted]);
let nonEmpty = 0;
for (const r of CASES) { await go(r); const o = await check(false); if (o.err) { ok(false, `${r}: ${o.err}`); continue; } if (o.rows) nonEmpty++;
  ok(!o.bad.length, `${r}: ${o.rows} rows and ${o.chain} Chain blocks, all about ${o.ref} or its children${o.bad.length ? '; outside: ' + o.bad.slice(0, 3).join(', ') : ''}`);
  ok(o.line.includes(`pacto fleet audit --object ${o.ref}`) && /pacto_fleet_audit \{object: "/.test(o.line), `${r}: the Agent line reads pacto fleet audit --object ${o.ref} and pacto_fleet_audit with the object (${o.line.slice(0, 90)})`);
  if (o.code) { await p.click('#app .ph .code-btn'); await p.waitForTimeout(300); const t = await p.evaluate(() => document.querySelector('#dlg-root .dlg')?.textContent || ''); ok(t.includes(`pacto fleet audit --object ${o.ref}`) && t.includes('pacto_fleet_audit'), `${r}: the Code view shows the object's Audit log query`); await p.keyboard.press('Escape'); }
  if (o.href) { await go(o.href); const rows = await p.evaluate(() => [...document.querySelectorAll('#app .aud-list .aud-e')].map((x) => x.dataset.ev)); await go(r); const leak = await p.evaluate(([src, ids]) => { const X = eval(`(${src})`)(); return ids.map((id) => audEvents().find((e) => e.id === id)).filter((e) => !X.ok(e)).map((e) => `${e.name}@${e.ver}`); }, [expect.toString(), rows]);
    ok(!leak.length, `${r}: Open in Audit log carries the filter (${rows.length} rows on its first page, ${leak.length} outside${leak.length ? ': ' + leak.slice(0, 3).join(', ') : ''})`); } else ok(false, `${r}: no Open in Audit log link`); }
ok(nonEmpty >= CASES.length - 4, `most cases show history (${nonEmpty} of ${CASES.length} non-empty), so the containment checks are not vacuous`);
for (const r of RESTRICTED) { await go(r + (r.includes('?') ? '&' : '?') + 'as=viewer'); const o = await check(true); if (o.err) { ok(false, `${r} as viewer: ${o.err}`); continue; }
  ok(!o.bad.length, `${r} as a viewer who may not read platform settings: no platform-object event shown (${o.rows} rows${o.hid ? ', ' + o.hid : ''})${o.bad.length ? '; shown: ' + o.bad.slice(0, 3).join(', ') : ''}`); }
{ await go('#/offerings?as=viewer'); const t = await p.textContent('#app .aud-mini'); ok(/\d+ events? about platform objects hidden/.test(t), 'the hidden platform history is counted, never silently dropped'); }
// coverage: every entity route the visual suite knows carries the section
const ents = [...new Set(ROUTES.filter((r) => ENTITY.test(r)))]; const miss = [];
for (const r of ents) { await go(r); if ((await p.$$('#app .aud-mini')).length !== 1) miss.push(r); }
ok(ents.length >= 30 && !miss.length, `every entity route has exactly one Audit log section (${ents.length} routes${miss.length ? '; missing: ' + miss.slice(0, 6).join(' ') : ''})`);
ok(!errs.length, 'no page errors ' + errs.slice(0, 2).join(' | '));
console.log(out.join('\n')); console.log(out.some((x) => x.startsWith('FAIL')) ? `AUD-SECTION FAILS ${out.filter((x) => x.startsWith('FAIL')).length}` : 'aud-section: ALL PASS'); await b.close();
