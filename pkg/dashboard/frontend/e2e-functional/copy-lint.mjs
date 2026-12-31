// Copy lint (#600 M12c, blind audit 2026-12-03 suite change 5): the words a person reads on a route or in a dialog
// must never be stub copy, story ids, leaked code values or broken grammar. crawl.mjs runs it on the visible view and on
// every overlay a click opens; each hit becomes a failure keyed "<route>@<width> lint:<rule>" that a known-defects.yaml
// crawler entry can cover with the DEFECTS.md row of the finding it catches.
// Text inside pre, code, textarea and the Code view is a file or a command, not copy: the caller leaves it out. A .mono
// span is the dashboard's markup for a command, a code or a value: the caller also passes the copy without it as prose, and
// the PROSE rules (a placeholder in a command, a classification, a media type or an id beside its words) read only that.

// rule id -> regex over the visible text; `head` rules read only headings, dialog titles and labels
export const RULES = [
  ['stub', /\barrives? with\b/i],
  ['story-id', /\b5[01]\d-S\d+[a-z]?\b/],
  ['object', /\[object Object\]/],
  ['placeholder', /<[a-z][a-z-]*>/],
  ['undefined', /\bundefined\b|\bNaN\b/],
  ['typeerror', /TypeError|Cannot read propert/],
  // a count of one with a plural noun ("1 services"); words that end in s in the singular are allowed, and a 1 that ends
  // a name (preview-e0f134d1) is no count
  ['plural', /(?<![\w.,:/-])1 (?!(?:[a-z]*ss|status|is|was|has|its|this|plus|yes|us|series|analysis|basis|always|across|unless|perhaps|ms|bus|gas|news|expires|axis|alias|chassis|lens|canvas|focus|corpus|campus|bonus|virus|census|nexus|thus|kubernetes|aws|dns|https?|tls|cors|sbs|os)\b)([a-z]{2,}s)\b/],
  // a count of one with a plural verb ("1 need a look"; unified audit round 1, U48: copy is grammatical)
  ['agreement', /(?<![\w.,:/-])1 (?:[a-z]+ )?(?:need|have|are|were|wait|run|call|use|depend|fail|pass)\b(?! to\b)(?! (?:[a-z]+ed|is|was|has|waits)\b)(?= [a-z])/],
  // (a word the next verb follows is the noun: "1 run failed", "1 use is left")
  ['dot-spacing', /[^\s(·]·|·[^\s)·]/],
  ['empty-list', /: \./],
  ['sentence-space', /\b[a-z]{2,}\.[A-Z][a-z]/],
  ['repeated-word', /(?<![\w./:-])([a-z][\w-]{2,}) \1(?![\w-])/i],
  // one name three times in one sentence ("replaces the data subscriptions reads in subscriptions, so subscriptions sees";
  // unified audit round 1, U40, RC42): a sentence names a thing once and says it, its or there after
  ['repeated-name', /(?<![\w-])([a-z][\w-]{5,})(?![\w-])(?:[^.;:!?,·\u2063]*?(?<![\w-])\1(?![\w-])){2}/i], // a list (commas, dots) repeats a word by design
  ['uuid', /\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-/],
  ['media-type', /application\/vnd\./],
  // a classification enum in prose (NON_BREAKING) has words; a stable catalog code (INTERFACE_ABSENT) is a code the
  // dashboard shows beside its reason and an agent searches by, so it is not an enum here
  ['enum', /\b(?:NON_BREAKING|POTENTIAL_BREAKING|BREAKING)\b/],
  ['not-on-dashboard', /not available on this dashboard yet|not on the new dashboard yet|could not load/i],
  ['unnamed-env', /unnamed environment/i],
  ['example-host', /\b(?:registry|grafana)\.example\b/],
  // W28 W38 (RC22, RC34): raw forms reach people only behind Code or Ask an agent. A Go duration (168h, 1h0m0s) is said
  // through the one duration formatter; the Kubernetes API server is said in words; a pacto command is the Code view's or
  // an agent's, never page copy (crawl.mjs already leaves pre, code and the Code view out of the text)
  ['go-duration', /(?<![\w.:/-])\d+(?:h\d+m\d+s|h\d+m|m\d+s|h)(?![\w-])/],
  ['apiserver', /\bapiserver\b/i],
  ['cli-text', /(?<![\w/-])pacto (?:block|cluster|ci|publish|delivery|mcp|fleet|init|validate|doc|dashboard|verify|push|pull|skills|diff|graph|explain|export|login)\b/],
  // a camelCase key or code (notFound, issuerURL, adapterChange) and a snake_case enum (not_affected) in prose have words
  // (kit/human.ts); a dotted settings path is a key, never copy
  ['camel-case', /(?<![\w./:@-])[a-z]{2,}[A-Z][A-Za-z]*(?![\w-])/],
  // a refusal code in PascalCase that opens a clause ("Not possible: The conflict: ReasonRequired: reason: …"): the
  // camel-case rule reads a lower-case start only, so a code the server put before its words is read here; a brand
  // in camel case (GitHub: …) is a name
  ['raw-code', /(?<![\w./:@-])(?!(?:GitHub|GitLab|JavaScript|TypeScript|PagerDuty|OpenTelemetry):)[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+:(?=\s|$)/],
  ['dotted-key', /(?<![\w/-])[a-z]+(?:\.[a-z][A-Za-z]*)*\.[a-z]+[A-Z][A-Za-z]*(?![\w-])/],
  // a block's value path in a refusal ("The field values.sizes rises"): the one humanizer names the field (kit/rawforms.ts
  // 'value path', the same expression: raw-text.detector.test.ts holds them equal)
  ['value-path', /(?<![\w./:@#-])(?:(?:environments|adapters)\[[^\]\s]+\]\.|adapters\.[a-z0-9-]+\.)?(?:values|adapterValues|spec)\.(?!(?:ya?ml|json|md|txt|tgz)\b)[A-Za-z_][\w-]*/],
  ['snake-enum', /(?<![\w./:@-])[a-z]+_[a-z]+(?:_[a-z]+)*(?![\w./-])/],
  ['media-type-any', /(?<![\w-])application\/[a-z.+-]{3,}/i],
  // a schema pattern shown as a regular expression instead of its rule in words (cold test C4: SchemaForm ruleOf)
  ['raw-pattern', /\^\(?\[[^\]]{2,}\][^\s]*\$/],
];
export const HEAD_RULES = [['digest-title', /sha256:[0-9a-f]{40,}/], ['raw-title', /^[a-z-]+:[a-z0-9-]+/]];

export const PROSE = new Set(['placeholder', 'enum', 'media-type', 'uuid', 'camel-case', 'raw-code', 'dotted-key', 'value-path', 'snake-enum', 'go-duration', 'apiserver', 'media-type-any']);
// lint({ text, prose, heads }): the rules that fire and a short sample of each
export function lint({ text = '', prose = text, heads = [] }) {
  const out = [];
  for (const [rule, re] of RULES) { const t = PROSE.has(rule) ? prose : text, m = t.match(re); if (m) out.push({ rule, sample: around(t, m.index, m[0].length) }); }
  for (const h of heads) for (const [rule, re] of HEAD_RULES) if (re.test(h) && !out.some((o) => o.rule === rule)) out.push({ rule, sample: h.slice(0, 80) });
  return out;
}
const around = (s, i, n) => s.slice(Math.max(0, i - 30), i + n + 30).replace(/\s+/g, ' ').trim();

// hrefLint(href): a link a person can follow never carries a serialised object or a placeholder, and stays on this app
export function hrefLint(href) {
  if (/\[object|undefined|%3C|<|%5Bobject/i.test(href)) return 'href-broken';
  if (/^\.\/#\/fleet\b|^#\/fleet\b/.test(href)) return 'href-legacy';
  return '';
}

// hrefNames(href): the entity names an in-app link's address carries, the one rule every control key folds names by (the
// crawler's labels and siblingGaps): the path segments of its hash route after the area, decoded, never a query key or
// value. A ?tab=security or ?show=all is the page's state, not an entity, so a label reading "Show all" keeps its words.
// Self-contained: crawl.mjs installs it in the page as window.__hrefNames.
export function hrefNames(href) {
  return href.replace(/^[^#]*#\//, '').split('?')[0].split('/').slice(1).map((s) => decodeURIComponent(s))
    .filter((s) => s.length > 2 && !/^(services|offerings|golden-paths|owners|teams|people|clusters|domains|externals|targets|stages|delivery|sources|audit|settings|build|metrics|feed|changes|repositories|vulnerabilities|contract|create|step|tab|new|open|v)$/.test(s));
}

// controlName(x): the name a control is keyed by, in the order a browser names it: its aria-label, its <label>, then the
// words it draws (a button, a link, a summary), a field's placeholder, and its title only when it draws no words. A title
// is a description: keyed first, every chain block read "Digest sha256:…" once ChainOne gave each a digest tooltip
// (crawl 2026-12-31: x-build-offer-history's published version row and its Chain blocks seemed gone). Self-contained:
// crawl.mjs installs it in the page as window.__controlName.
export function controlName(x) {
  const field = /^(INPUT|SELECT|TEXTAREA)$/.test(x.tagName), text = field ? '' : (x.textContent || '').trim();
  return (x.getAttribute('aria-label') || (x.labels && x.labels[0] && x.labels[0].textContent) || text || x.getAttribute('placeholder') || x.getAttribute('title') || x.getAttribute('name') || x.value || '').trim().replace(/\s+/g, ' ').slice(0, 60);
}

// siblingGaps(): a repeated card (an article, a .card or .tile among at least three siblings of its kind) that lacks a
// control two or more of its siblings have (blind audit 2026-12-03, suite change 1, catalog-07). An inferred card is
// muted and differs by design, so muted cards are left out. Runs in the page (page.evaluate) beside window.__hrefNames.
// A control's key is its label with the card's own names (its heading, heading words, its links' hrefNames) and digits as *.
// ponytail: cards only; a table row that lacks a row action is a design choice often enough to need its own allowlist
export function siblingGaps() {
  const vis = (x) => x.checkVisibility?.({ visibilityProperty: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert]');
  const root = document.querySelector('main .view.on') || document.querySelector('#app');
  const cls = (c) => (typeof c.className === 'string' ? c.className : '');
  const card = (c) => (c.tagName === 'ARTICLE' || /(^|\s)(card|tile)(\s|$)/.test(cls(c))) && !/(^|\s)muted(\s|$)/.test(cls(c));
  const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const out = [];
  for (const p of new Set([...root.querySelectorAll('article, .card, .tile')].map((a) => a.parentElement))) {
    // repeated cards are alike: the same element and classes (the builder's palette, drawing and details are three panels,
    // not three cards of one list)
    const all = [...p.children].filter((c) => card(c) && vis(c)), kind = (c) => c.tagName + ' ' + (cls(c).trim().split(/\s+/)[0] || '');
    const top = all.length ? [...Map.groupBy(all, kind).values()].sort((a, b) => b.length - a.length)[0] : [];
    const cards = top;
    if (cards.length < 3) continue;
    const name = (c) => (c.querySelector('h2, h3, h4, strong')?.textContent || '').trim().replace(/\s+/g, ' ');
    const keys = cards.map((c) => {
      const words = new Set([...name(c).split(' '), ...[...c.querySelectorAll('a[href^="#/"]')].flatMap((a) => window.__hrefNames(a.getAttribute('href')))].filter((w) => w.length > 2));
      const re = words.size ? new RegExp('(?<![\\w-])(' + [...words].sort((a, b) => b.length - a.length).map(esc).join('|') + ')(?![\\w-])', 'g') : null;
      return new Set([...c.querySelectorAll('button, a[href], [role=button], summary')].filter(vis).map((b) => { let l = (b.getAttribute('aria-label') || b.textContent || '').trim().replace(/\s+/g, ' '); const n = name(c); if (n.length > 2) l = l.split(n).join('*'); if (re) l = l.replace(re, '*'); return (b.tagName === 'A' ? 'link:' : 'button:') + l.replace(/\d[\d.,:%]*/g, '#').slice(0, 40); }).filter((k) => !/:[*#\s]*$/.test(k)));
    });
    // each control as it reads, unfolded: a heading that shares a word with a control the cards all have ("How has this
    // contract changed over time?" beside "How to read it") folds that control to "* to read it", yet the card has it
    const raws = cards.map((c) => new Set([...c.querySelectorAll('button, a[href], [role=button], summary')].filter(vis).map((b) => (b.tagName === 'A' ? 'link:' : 'button:') + (b.getAttribute('aria-label') || b.textContent || '').trim().replace(/\s+/g, ' ').replace(/\d[\d.,:%]*/g, '#').slice(0, 40))));
    const count = new Map(); for (const s of keys) for (const k of s) count.set(k, (count.get(k) || 0) + 1);
    // a card has a folded control when one of its controls reads as the key with each * spelled: "* to read it" is the
    // "How to read it" of a card whose heading has no How (crawl 2026-12-31: four Metrics figures read as lacking it)
    const has = (i, k) => keys[i].has(k) || raws[i].has(k) || (k.includes('*') && [...raws[i]].some((r) => new RegExp('^' + k.split('*').map(esc).join('.+') + '$').test(r)));
    for (const [k, n] of count) if (n >= 2 && n < cards.length) cards.forEach((c, i) => { if (!has(i, k)) out.push({ key: k, card: name(c).slice(0, 40) || '#' + i }); });
  }
  return out;
}

// self-check: node e2e-functional/copy-lint.mjs
if (import.meta.url === `file://${process.argv[1]}`) {
  const hit = (t, r) => lint({ text: t }).some((x) => x.rule === r);
  const cases = [['Repositories arrive with 508-S9', 'stub'], ['see 515-S15', 'story-id'], ['#/golden-paths/[object Object]', 'object'], ['run in <repository>', 'placeholder'],
    ['1 services', 'plural'], ['payments· 3', 'dot-spacing'], ['Teams that call it: .', 'empty-list'], ['done.Back', 'sentence-space'], ['check check', 'repeated-word'], ['1 need a look', 'agreement'], ['replaces the data subscriptions reads in subscriptions so subscriptions sees it', 'repeated-name'],
    ['k8s:5b0c6c3e-7f1a-4c55-9d1e', 'uuid'], ['NON_BREAKING', 'enum'], ['unnamed environment', 'unnamed-env'], ['grafana.example/d/x', 'example-host'], ['in the form ^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$.', 'raw-pattern'],
    ['expires after 168h', 'go-duration'], ['every 1h0m0s', 'go-duration'], ['the apiserver refused it', 'apiserver'], ['then run pacto cluster list', 'cli-text'], ['or pacto ci', 'cli-text'],
    ['it returned notFound here', 'camel-case'], ['set dashboard.auth.oidc.issuerURL', 'dotted-key'], ['review.Import an adapterChange owner', 'camel-case'], ['status not_affected', 'snake-enum'], ['The field values.sizes rises', 'value-path'], ['environments[prod].values.storageGi is outside', 'value-path'], ['Not possible: The conflict: ReasonRequired: reason: say why', 'raw-code'], ['Application/vnd.oci.image.manifest.v1+json', 'media-type-any']];
  for (const [t, r] of cases) if (!hit(t, r)) throw new Error(`${r} misses "${t}"`);
  for (const t of ['2 findings: INTERFACE_ABSENT', 'preview-4e4fb8b1 replaces preview-0a4e8632', '1 run failed.', '1 call \u2063 1 call', 'Backup · Backup bucket · Backup retention', 'backup, backup bucket, backup retention', '1 status', '2.1 services', 'payments · 3', 'e.g. a', 'v1.2.0', '1 of 3 targets', 'a null value deletes it', 'lowercase letters, numbers and dashes, up to 63 characters', 'preview-e0f134d1 keeps running', 'every 7 days', 'eBPF and gVisor', 'iPhone', 'Pacto checks it', 'pacto.yaml', 'a 24-hour clock', 'v1.2.0-rc1', 'the macro view', 'GitHub: connected', 'StatefulSet orders-db', 'PostgreSQL: 16', 'set it in values.yaml', 'The sizes field rises']) { const r = lint({ text: t }); if (r.length) throw new Error(`false hit on "${t}": ${JSON.stringify(r)}`); }
  if (lint({ text: 'verify <file> · INTERFACE_ABSENT', prose: 'Run it' }).length || !lint({ text: 'a', prose: 'the change is NON_BREAKING' }).length) throw new Error('prose rules');
  if (hrefLint('#/golden-paths/%5Bobject%20Object%5D') !== 'href-broken' || hrefLint('./#/fleet/x') !== 'href-legacy' || hrefLint('#/services/a')) throw new Error('hrefLint');
  // the class test of hrefNames: an entity name in the path is folded, a query key or value never is, nor the area
  const hn = (h) => JSON.stringify(hrefNames(h));
  if (hn('#/services/payments-service?tab=security&show=all') !== '["payments-service"]' || hn('#/externals/stripe/contract?open=all') !== '["stripe"]'
    || hn('#/delivery?stage=prod') !== '[]' || hn('./index.html#/owners/sven.T') !== '["sven.T"]' || hn('#/repositories/github.com%2Facme%2Fx') !== '["github.com/acme/x"]') throw new Error('hrefNames');
  // and nothing else in e2e-functional folds a link's address by splitting its query (one rule, not one per detector);
  // goal-divergence.mjs keys no control: its names are what a flow's address hands its form, ?focus=service:x included
  const fs = await import('fs'); const dir = new URL('.', import.meta.url).pathname;
  for (const f of fs.readdirSync(dir).filter((n) => /\.(mjs|ts)$/.test(n) && n !== 'goal-divergence.mjs')) if (/split\(\/\[[^\]]*\?[^\]]*=[^\]]*\]\//.test(fs.readFileSync(dir + f, 'utf8'))) throw new Error(`${f} splits an address on its query: use hrefNames`);
  // the class test of siblingGaps: a control a card's heading folds is the control its siblings spell out, and a control
  // a card really lacks is still a gap
  const { JSDOM } = await import('jsdom');
  const fig = (h, ctl) => `<figure class="card"><h2>${h}</h2>${ctl}</figure>`;
  const how = '<details><summary>How to read it</summary></details>';
  const dom = new JSDOM(`<div id="app"><div>${fig('How many services break?', how + '<button>Open</button>')}${fig('How fast is it?', how + '<button>Open</button>')}${fig('Is the fleet easier to check?', how + '<button>Open</button>')}${fig('Which changes failed?', how)}</div></div>`);
  dom.window.Element.prototype.checkVisibility = () => true;
  dom.window.Element.prototype.getBoundingClientRect = () => ({ width: 10, height: 10 });
  Object.assign(globalThis, { document: dom.window.document, window: Object.assign(dom.window, { __hrefNames: hrefNames }) });
  const gaps = siblingGaps();
  // the class test of controlName: a control's words come before its title, a field's label before its placeholder
  const named = (h) => { const d = new JSDOM(h).window.document.body.firstElementChild; return controlName(d); };
  if (named('<button title="Digest sha256:ab">payments@1.0.0 published</button>') !== 'payments@1.0.0 published' || named('<button title="Fit the drawing"></button>') !== 'Fit the drawing'
    || named('<button aria-label="Close" title="x">✕</button>') !== 'Close' || named('<input placeholder="Search" title="t">') !== 'Search') throw new Error('controlName');
  if (gaps.some((g) => /to read it/.test(g.key)) || !gaps.some((g) => g.key === 'button:Open' && g.card === 'Which changes failed?')) throw new Error(`siblingGaps: ${JSON.stringify(gaps)}`);
  console.log('copy-lint: self-check ok');
}
