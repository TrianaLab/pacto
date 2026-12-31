// aud-section-test on the real build: an entity view of the ops area (a data source) has exactly one compact Audit log
// section about that object only; Open in Audit log carries the object filter; the Agent line names pacto fleet audit
// --object and pacto_fleet_audit with the object as one string (the tool splits a comma list). Entity views of the other areas carry theirs with their own phases (M5, M7, M8).
import { pageKit } from './kit.mjs';
const { open, ok, done } = await pageKit();
const p = await open(1440, 900);
for (const id of ['k8s-production', 'k8s-production-workloads']) {
  await p.go(`#/build/path/sources/${id}`);
  const s = await p.evaluate((id) => { const S = [...document.querySelectorAll('#app .aud-mini')]; if (S.length !== 1) return { n: S.length };
    const x = S[0]; return { n: 1, objs: [...x.querySelectorAll('.aud-e .aud-l1 a')].map((a) => a.textContent.split(/[@ ]/)[0]), href: [...x.querySelectorAll('a')].find((a) => a.textContent.trim() === 'Open in Audit log')?.getAttribute('href') || '', line: x.querySelector('.agentline')?.textContent || '', rows: x.querySelectorAll('.aud-e').length }; }, id);
  ok(s.n === 1, `#/build/path/sources/${id}: one Audit log section (${s.n})`); if (s.n !== 1) continue;
  ok(s.objs.every((o) => o === id) && s.rows <= 5, `#/build/path/sources/${id}: ${s.rows} rows, all about ${id}`);
  ok(s.line.includes(`pacto fleet audit --object ${id}`) && /pacto_fleet_audit \{object: "/.test(s.line), `#/build/path/sources/${id}: the Agent line reads pacto fleet audit --object ${id} and pacto_fleet_audit`);
  // the drill of the one pattern: the object filter, plus the way back to this page (from, fl)
  ok(s.href.split('?')[0] === '#/audit' && new URLSearchParams(s.href.split('?')[1]).get('obj') === id, `#/build/path/sources/${id}: Open in Audit log carries the object filter (${s.href})`);
  await p.go(s.href); const objs = await p.locator('#app .aud-list .aud-e .aud-l1 a').allTextContents(); ok(objs.every((o) => o.split(/[@ ]/)[0] === id), `#/build/path/sources/${id}: the Audit log it opens lists only ${id} (${objs.length} rows)`);
}
await done('aud-section');
