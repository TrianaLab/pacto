// text-budget-lib: what text-budget.mjs reads off a settled page (READ, run in the page), apart from the browser walk so
// the probes (text-budget-probe.mjs) hold each rule and each of its exemptions to a constructed page.
// READ: the findings of one settled page, in the page
export const READ = ({ budget, kinds, history }) => {
  const vis = (x) => !!x && x.checkVisibility?.({ checkOpacity: true, visibilityProperty: true }) && !x.closest('[aria-hidden=true], [inert], .visually-hidden, [hidden]');
  const T = (x) => (x?.textContent || '').replace(/\s+/g, ' ').trim();
  const main = document.querySelector('main') || document.querySelector('#app') || document.body;
  // a control's own words (its label, a field's hint, a pager) are the control's, not an element's prose; the page reads
  // them all the same: a disclosure's summary and a disabled control's why ([data-act-why]) count in the route's words
  const NOTWORDS = 'button, .btn, [role=button], select, input, textarea, label, summary, .pager, [data-pager], [data-act-why], .who-can, code, pre, .cm-editor, svg, canvas, .visually-hidden, [aria-hidden=true], [hidden]';
  const NOTPAGE = 'button, .btn, [role=button], select, input, textarea, label, .pager, [data-pager], .who-can, code, pre, .cm-editor, svg, canvas, .visually-hidden, [aria-hidden=true], [hidden]';
  // the words an element shows by default: its visible text less its controls, code and nested rows
  const shown = (el, skip, not = NOTWORDS) => { let s = ''; const tw = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const p = n.parentElement; if (!p || p.closest(not) || (skip && ((q) => q && q !== el && el.contains(q))(p.closest(skip))) || !vis(p)) continue; s += ' ' + n.nodeValue; }
    return s.replace(/\s+/g, ' ').trim(); };
  const words = (s) => (s.match(/[A-Za-z0-9][^\s]*/g) || []).length;
  const label = (el) => (el.tagName.toLowerCase() + (typeof el.className === 'string' && el.className ? '.' + el.className.trim().split(/\s+/)[0] : ''));
  const out = [];
  for (const [kind, sel] of Object.entries(kinds)) for (const el of main.querySelectorAll(sel)) {
    if (!vis(el) || el.closest('nav, #side, [role=menu], [role=listbox], .cm-editor, table, [role=dialog]')) continue;
    if (kind === 'row' && el.parentElement?.closest('li')) continue;
    const s = shown(el, kind === 'card' ? 'li, .card, .tile, .plate, ol, ul' : kind === 'row' ? 'li' : null); const n = words(s);
    if (n > budget[kind]) out.push({ rule: 'budget', el: `${kind} ${label(el)}`, msg: `${n} words, budget ${budget[kind]}: "${s.slice(0, 110)}"` });
  }
  // the page's own names: its heading's name (less the kind word) and its Showing's team
  const h1 = T(main.querySelector('h1')).replace(/^(Team|Domain|Service|Offering|Cluster|Person|Golden path|Stage|Outside system|Repository)\s+/i, '');
  const showing = (T(document.querySelector('[data-scope-picker], button[aria-haspopup][aria-label^="Showing"], .scope-btn')).match(/Showing:?\s*([\w.-]+)/) || [])[1] || '';
  const names = [...new Set([h1, showing].map((x) => x.trim()).filter((x) => x && x.length >= 3 && !/\s/.test(x) && !/^(Home|Delivery|Build|Offerings|Metrics|Settings|everything|all)$/i.test(x)))];
  const esc = (x) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const seen = new Set();
  // the name said as itself in the page's own prose, a row's own words included: never inside a longer identifier or path
  // (golden-path/http-service, "hub-eu-west / prod / orders-service"), a link, a crumb, a chip or a station, and never in the
  // words the server wrote that the page quotes ([data-served-text]: a finding, a refusal)
  if (names.length) { const re = new RegExp(`(?<![\\w./#-])(?<!/ )(?:${names.map(esc).join('|')})(?![\\w/-])(?! /)`, 'i');
    const tw = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const p = n.parentElement; if (!p || !re.test(n.nodeValue || '') || p.closest('a, button, h1, .ph, nav, label, select, option, input, code, pre, .mono, .crumb, .iso-crumb, .pager, [data-pager], [role=tab], [role=dialog], table, .cm-editor, svg, .tag, .chip, .pill, .stn, .strip4, [data-served-text]') || !vis(p)) continue;
      const blk = p.closest('p, li, dd, td, summary, h2, h3, h4, span, div') || p; if (seen.has(blk)) continue; seen.add(blk);
      out.push({ rule: 'restates', el: label(blk), msg: `repeats the page's "${names.join('", "')}": "${T(blk).slice(0, 110)}"` }); } }
  if (!history) { const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = tw.nextNode(); n; n = tw.nextNode()) { const p = n.parentElement; if (!p || !/\b\d{4}-\d{2}-\d{2}\b/.test(n.nodeValue || '') || p.closest('table, [data-history], code, pre, input, textarea, select, .cm-editor, script, style') || !vis(p)) continue;
      const blk = p.closest('p, li, dd, td, summary, span, div') || p; if (seen.has(blk)) continue; seen.add(blk);
      out.push({ rule: 'stamp', el: label(blk), msg: `absolute time outside a tooltip: "${T(blk).slice(0, 110)}"` }); } }
  return { out, words: words(shown(main, null, NOTPAGE)) };
};

