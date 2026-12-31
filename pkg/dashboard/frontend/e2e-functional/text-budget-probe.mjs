// text-budget-probe: each rule of text-budget-lib.mjs fires on a constructed page that breaks it, and each exemption
// holds only what it names. Every text-budget run runs these first (a rule that cannot fire proves nothing); PROBE=1 alone.
import * as ENV from './env.mjs';
import { jobContext } from './serve-mem.mjs';
import { READ } from './text-budget-lib.mjs';
import { TEXT_BUDGET, TEXT_KINDS } from '../src/app/kit/textBudget.ts';
const { chromium } = await import(ENV.NM + 'playwright/index.mjs');

const w = (n, word = 'word') => Array.from({ length: n }, () => word).join(' ');
// [rule, name, html, fires, history?]; rule 'words' checks the page's word count instead: fires = the count expected
const CASES = [
  ['budget', 'a row over its budget', `<ul><li>${w(TEXT_BUDGET.row + 1)}</li></ul>`, true],
  ['budget', 'a row within its budget', `<ul><li>${w(TEXT_BUDGET.row)}</li></ul>`, false],
  ['budget', 'a control\'s label is the control\'s, not the row\'s', `<ul><li>${w(4)} <button>${w(30)}</button></li></ul>`, false],
  ['budget', 'a nested list is its own rows', `<ul><li>${w(4)}<ul><li>${w(10)}</li><li>${w(10)}</li></ul></li></ul>`, false],
  ['budget', 'code is not words', `<ul><li>${w(4)} <code>${w(30)}</code></li></ul>`, false],
  ['budget', 'a card over its budget', `<div class="card">${w(TEXT_BUDGET.card + 1)}</div>`, true],
  ['budget', 'a drawing\'s foot is held to the card budget', `<figure class="card fig2"><figcaption><h2>Q</h2></figcaption><p class="ffoot">${w(TEXT_BUDGET.card + 1)}</p></figure>`, true],
  ['budget', 'a drawing\'s aside is held to the card budget', `<figure class="card fig2"><figcaption><h2>Q</h2></figcaption><div class="fbody"><aside class="faside">${w(TEXT_BUDGET.card + 1)}</aside></div></figure>`, true],
  ['budget', 'a drawing\'s caption answer over its budget', `<figure class="card fig2"><figcaption><h2>Q</h2><span class="fa">${w(TEXT_BUDGET.caption + 1)}</span></figcaption></figure>`, true],
  ['budget', 'a chip over its budget', `<span class="chip">${w(TEXT_BUDGET.chip + 1)}</span>`, true],
  ['restates', 'prose repeats the page\'s own name', '<h1>Team payments</h1><p>Asked of team payments.</p>', true],
  ['restates', 'a row\'s own words repeat the page\'s own name', '<h1>Team payments</h1><ul><li>owned by payments since spring</li></ul>', true],
  ['restates', 'a link names the page\'s object', '<h1>Team payments</h1><p><a href="#/teams/payments">payments</a></p>', false],
  ['restates', 'a crumb names the page\'s object', '<h1>Team payments</h1><nav class="crumb">Teams / payments</nav>', false],
  ['restates', 'a longer identifier holds the name', '<h1>Team payments</h1><p>payments-service calls it</p>', false],
  ['restates', 'the server\'s own words the page quotes', '<h1>Team payments</h1><p data-served-text>refused: payments may not publish</p>', false],
  ['stamp', 'an absolute timestamp in prose', '<h1>x</h1><p>Published 2026-11-09 12:35</p>', true],
  ['stamp', 'an absolute timestamp in a table', '<h1>x</h1><table><tr><td>2026-11-09</td></tr></table>', false],
  ['stamp', 'an absolute timestamp in a tooltip', '<h1>x</h1><p title="2026-11-09">7 weeks ago</p>', false],
  ['stamp', 'an absolute timestamp on a history page', '<h1>x</h1><p>2026-11-09</p>', false, true],
  // the route's words: a disclosure's summary and a disabled control's why are words the page shows
  ['words', 'a summary and a control\'s why count in the route\'s words', '<h1>Title</h1><details><summary>one two three</summary></details><span data-act-why>four five</span><button>six</button>', 6],
];

const b = await chromium.launch(); const bc = await b.newContext(); jobContext(bc); const pg = await bc.newPage(); const bad = [];
for (const [rule, name, html, fires, history] of CASES) {
  await pg.setContent(`<main>${html}</main>`);
  const got = await pg.evaluate(READ, { budget: TEXT_BUDGET, kinds: TEXT_KINDS, history: !!history });
  if (rule === 'words') { if (got.words !== fires) bad.push(`words: "${name}" counted ${got.words}, want ${fires}`); continue; }
  const hit = got.out.filter((f) => f.rule === rule);
  if (fires !== hit.length > 0) bad.push(`${rule}: "${name}" ${fires ? 'did not fire' : `fired: ${hit.map((f) => f.msg).join('; ')}`}`);
}
await b.close();
for (const x of bad) console.log('FAIL probe ' + x);
console.log(bad.length ? `TEXT-BUDGET PROBES FAIL ${bad.length}` : `text-budget probes: ALL PASS (${CASES.length} constructed pages, each rule fires and each exemption holds)`);
if (bad.length) process.exit(1);
