// The page post-processors (#600, phase M2): what its renderFoci ran over every page after it drew.
// Truncated text gets its full text as a title, every <select> and <input list> gets the themed popup, rows that scroll
// sideways fade at the cut edge, every problem mark becomes a way in, and actions the page did not wire get an Agent
// prompt. installPost runs them whenever the page's DOM changes, so a component needs to do nothing for them.
import { drillKey } from '../data/shell/keys.ts';
import { curSel } from './selection.ts';
import { popRoom } from './ovm.ts';
import { withQ, pathOf } from './kit.ts';
import { humanText, human } from './human.ts';
import { rawFormIn } from './rawforms.ts';
import { settingSaid } from '../data/refusal.ts';
import { afterPress } from '../../lib/afterPress.ts';

// Any text the CSS cuts with an ellipsis gets its full text as a title, at whatever width it renders (one rule for every list, card and table)
let ELLIPSIS_SEL: string | null = null;
export function titleTruncated(root: ParentNode = document) {
  if (!ELLIPSIS_SEL) {
    const sel: string[] = [];
    for (const sh of document.styleSheets) {
      let rules: CSSRuleList; try { rules = sh.cssRules; } catch { continue; }
      const walk = (rs: CSSRuleList) => { for (const r of rs) { const g = r as CSSGroupingRule & CSSStyleRule; if (g.cssRules && !g.selectorText) walk(g.cssRules); else if (g.style && (g.style.textOverflow === 'ellipsis' || g.style.webkitLineClamp)) sel.push(g.selectorText); } };
      walk(rules);
    }
    ELLIPSIS_SEL = sel.join(',') || 'x-none';
  }
  const s = ELLIPSIS_SEL;
  requestAnimationFrame(() => { for (const el of root.querySelectorAll<HTMLElement>(s)) { if (el.closest('[title]') || el.querySelector('[title]')) continue; if (el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1) el.title = (el.textContent || '').trim().replace(/\s+/g, ' '); } });
}

const CHEVRON = '<svg class="dd-ch" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>';
let DD_SEQ = 0;
let DD_OPEN: ((focus?: boolean) => void) | null = null, DD_PLACE: (() => void) | null = null;
const option = (id: string, i: number, text: string, selected: boolean, disabled = false, more = '') => {
  const o = document.createElement('span'); o.className = 'dd-o'; o.setAttribute('role', 'option'); o.id = `${id}-o${i}`; o.setAttribute('aria-selected', String(selected));
  if (disabled) o.setAttribute('aria-disabled', 'true');
  o.textContent = text;
  if (more) { const m = document.createElement('span'); m.className = 'more'; m.textContent = more; o.append(' ', m); }
  return o;
};

// One themed dropdown for every <select>: the native select stays in the DOM as the value holder (its input/change events still fire),
// an option's data-more (an adapter's catalog summary, cold test 12 M14) shows under its name in the list,
// and a select-only combobox with a listbox popup replaces its OS popup (APG select-only combobox pattern).
export function enhanceSelects(root: ParentNode = document) {
  for (const sel of root.querySelectorAll<HTMLSelectElement>('select:not([data-dd])')) {
    const id = 'dd' + ++DD_SEQ; sel.dataset.dd = id;
    const lab = sel.labels?.[0]; let name = sel.getAttribute('aria-label') || '';
    if (!name && lab) { const c = lab.cloneNode(true) as HTMLElement; c.querySelectorAll('select, .dd, small').forEach((x) => x.remove()); name = (c.textContent || '').trim().replace(/\s+/g, ' '); }
    const wrap = document.createElement('span'); wrap.className = `dd${sel.id ? ' dd-for-' + sel.id : ''}`;
    // constant markup: only the generated id goes in
    wrap.innerHTML = `<span class="dd-btn" role="combobox" tabindex="0" aria-haspopup="listbox" aria-expanded="false" aria-controls="${id}-lb" id="${id}-cb"><span class="dd-v"></span>${CHEVRON}</span><span class="dd-lb" role="listbox" id="${id}-lb" tabindex="-1" hidden></span>`;
    const cb = wrap.firstElementChild as HTMLElement, lb = wrap.lastElementChild as HTMLElement; (sel.closest('main') ?? document.body).appendChild(lb); // the popup lives on its own layer at the end of the page (fixed), not inside the card it serves; in the page's main landmark when the field is, so its options are never content outside every landmark
    const lby = sel.getAttribute('aria-labelledby');
    if (lby) { cb.setAttribute('aria-labelledby', lby); lb.setAttribute('aria-labelledby', lby); } else { cb.setAttribute('aria-label', name || 'Choose'); lb.setAttribute('aria-label', name || 'Choose'); }
    sel.after(wrap); sel.classList.add('dd-native'); sel.tabIndex = -1; sel.setAttribute('aria-hidden', 'true');
    // the select is hidden now, so focusing it focuses its combobox: every caller's sel.focus() (a "pick another" button, a
    // deep link to the field) reaches the control the person sees, and a select focused before it was drawn over hands on
    sel.focus = (o?: FocusOptions) => cb.focus(o); if (document.activeElement === sel) cb.focus();
    let act = -1, typed = '', typedT: ReturnType<typeof setTimeout> | undefined;
    const opts = () => [...sel.options];
    // cold test 12 B2: the trigger renders from the selected option, always: a value set in code, options the page replaces
    // (a list that finishes loading), an option it selects, a field it disables or marks invalid. Nothing else keeps a label.
    const sync = () => { cb.querySelector('.dd-v')!.textContent = sel.options[sel.selectedIndex]?.text || ''; const inv = sel.getAttribute('aria-invalid'); if (inv) cb.setAttribute('aria-invalid', inv); else cb.removeAttribute('aria-invalid'); if (sel.matches(':disabled')) cb.setAttribute('aria-disabled', 'true'); else cb.removeAttribute('aria-disabled'); };
    for (const k of ['value', 'selectedIndex'] as const) {
      const d = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, k)!;
      Object.defineProperty(sel, k, { configurable: true, get() { return d.get!.call(this); }, set(v) { d.set!.call(this, v); sync(); } });
    }
    // an option the page selects in code (a framework's bound value) says so too
    const od = Object.getOwnPropertyDescriptor(HTMLOptionElement.prototype, 'selected')!;
    const watch = () => { for (const o of sel.options) if (!Object.prototype.hasOwnProperty.call(o, 'selected')) Object.defineProperty(o, 'selected', { configurable: true, get() { return od.get!.call(this); }, set(v) { od.set!.call(this, v); sync(); } }); };
    watch();
    sel.addEventListener('change', sync);
    new MutationObserver(() => { watch(); sync(); }).observe(sel, { childList: true, subtree: true, characterData: true, attributes: true });
    const fs = sel.closest('fieldset'); if (fs) new MutationObserver(sync).observe(fs, { attributes: true, attributeFilter: ['disabled'] });
    const mark = () => { [...lb.children].forEach((o, i) => o.classList.toggle('act', i === act)); const o = lb.children[act] as HTMLElement | undefined; if (o) { cb.setAttribute('aria-activedescendant', o.id); const ot = o.offsetTop, ob = ot + o.offsetHeight; if (ot < lb.scrollTop) lb.scrollTop = ot; else if (ob > lb.scrollTop + lb.clientHeight) lb.scrollTop = ob - lb.clientHeight; } }; // scroll the list only, never the page
    // the popup opens above only into the room the sticky top bar leaves, so no option sits under it
    const place = () => { const r = cb.getBoundingClientRect(); const vw = document.documentElement.clientWidth; const p = popRoom(r, lb.scrollHeight, 320);
      lb.style.maxBlockSize = p.maxH + 'px'; lb.style.minInlineSize = r.width + 'px'; lb.style.maxInlineSize = Math.min(vw - 16, 480) + 'px'; const w = Math.min(Math.max(r.width, lb.scrollWidth), vw - 16); lb.style.left = Math.max(8, Math.min(r.left, vw - 8 - w)) + 'px';
      lb.style.bottom = ''; lb.style.top = p.top + 'px'; };
    const close = (focus = true) => { lb.hidden = true; cb.setAttribute('aria-expanded', 'false'); cb.removeAttribute('aria-activedescendant'); if (DD_OPEN === close) DD_OPEN = null; if (focus && document.contains(cb)) cb.focus(); };
    const open = () => { if (cb.getAttribute('aria-disabled')) return; lb.replaceChildren(...opts().map((o, i) => option(id, i, o.text, i === sel.selectedIndex, o.disabled, o.dataset.more ?? ''))); lb.hidden = false; cb.setAttribute('aria-expanded', 'true'); act = Math.max(0, sel.selectedIndex); place(); mark(); DD_OPEN = close; DD_PLACE = () => { const r = cb.getBoundingClientRect(); if (r.bottom < 0 || r.top > innerHeight) close(false); else place(); }; };
    const choose = (i: number) => { const o = sel.options[i]; if (!o || o.disabled) return; close(); if (i !== sel.selectedIndex) { sel.selectedIndex = i; sync(); sel.dispatchEvent(new Event('input', { bubbles: true })); sel.dispatchEvent(new Event('change', { bubbles: true })); } };
    const typeAhead = (ch: string) => { clearTimeout(typedT); typed += ch.toLowerCase(); typedT = setTimeout(() => (typed = ''), 600); const os = opts(); const start = typed.length === 1 ? act + 1 : act; for (let j = 0; j < os.length; j++) { const i = (start + j) % os.length; if (os[i].text.toLowerCase().startsWith(typed)) { act = i; mark(); return; } } };
    const at = (e: Event) => (e.target as Element).closest('.dd-o');
    cb.addEventListener('click', () => (lb.hidden ? open() : close()));
    lb.addEventListener('mousedown', (e) => e.preventDefault()); // keep focus on the combobox
    lb.addEventListener('click', (e) => { const o = at(e); if (o) choose([...lb.children].indexOf(o)); });
    lb.addEventListener('mousemove', (e) => { const o = at(e); if (o) { act = [...lb.children].indexOf(o); mark(); } });
    cb.addEventListener('blur', () => afterPress(() => { if (!lb.hidden) close(false); }));
    cb.addEventListener('keydown', (e) => {
      const n = sel.options.length, isOpen = !lb.hidden; const k = e.key; let done = true;
      if (!isOpen) { if (k === 'ArrowDown' || k === 'ArrowUp' || k === 'Enter' || k === ' ') open(); else if (k === 'Home') { open(); act = 0; mark(); } else if (k === 'End') { open(); act = n - 1; mark(); } else if (k.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) { open(); typeAhead(k); } else done = false; }
      else if (k === 'ArrowDown') { act = Math.min(n - 1, act + 1); mark(); } else if (k === 'ArrowUp') { if (e.altKey) choose(act); else { act = Math.max(0, act - 1); mark(); } }
      else if (k === 'Home') { act = 0; mark(); } else if (k === 'End') { act = n - 1; mark(); } else if (k === 'PageDown') { act = Math.min(n - 1, act + 10); mark(); } else if (k === 'PageUp') { act = Math.max(0, act - 10); mark(); }
      else if (k === 'Enter' || k === ' ') choose(act); else if (k === 'Escape') close(); else if (k === 'Tab') { choose(act); done = false; }
      else if (k.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) typeAhead(k); else done = false;
      if (done) { e.preventDefault(); e.stopPropagation(); }
    });
    lab?.addEventListener('click', (e) => { if (!(e.target as Element).closest('.dd, a[href], button, input, textarea')) { e.preventDefault(); cb.focus(); } });
    sync();
  }
  enhanceDatalists(root);
}

// A text field with suggestions (<input list>) gets the same themed popup: an editable combobox with list autocomplete (APG),
// typing filters the suggestions, free text stays allowed. The datalist stays as the data source.
export function enhanceDatalists(root: ParentNode = document) {
  for (const inp of root.querySelectorAll<HTMLInputElement>('input[list]:not([data-dl])')) {
    const dl = document.getElementById(inp.getAttribute('list')!) as HTMLDataListElement | null; if (!dl) continue; const id = 'dd' + ++DD_SEQ; inp.dataset.dl = id; inp.removeAttribute('list');
    inp.autocomplete = 'off'; inp.setAttribute('role', 'combobox'); inp.setAttribute('aria-autocomplete', 'list'); inp.setAttribute('aria-expanded', 'false'); inp.setAttribute('aria-controls', id + '-lb');
    const lb = document.createElement('span'); lb.className = 'dd-lb'; lb.id = id + '-lb'; lb.setAttribute('role', 'listbox'); lb.setAttribute('aria-label', inp.getAttribute('aria-label') || inp.labels?.[0]?.textContent?.trim() || 'Suggestions'); lb.hidden = true; (inp.closest('main') ?? document.body).appendChild(lb);
    let act = -1, shown: { v: string; t: string }[] = [];
    const all = () => [...dl.options].map((o) => ({ v: o.value, t: (o.textContent || '').trim() }));
    const place = () => { const r = inp.getBoundingClientRect(); const vw = document.documentElement.clientWidth; const p = popRoom(r, lb.scrollHeight, 320); lb.style.maxBlockSize = p.maxH + 'px'; lb.style.minInlineSize = r.width + 'px'; lb.style.maxInlineSize = Math.min(vw - 16, 480) + 'px'; lb.style.left = Math.max(8, Math.min(r.left, vw - 8 - Math.max(r.width, lb.scrollWidth))) + 'px'; lb.style.top = p.top + 'px'; lb.style.bottom = ''; };
    const mark = () => { [...lb.children].forEach((o, i) => o.classList.toggle('act', i === act)); const o = lb.children[act]; if (o) { inp.setAttribute('aria-activedescendant', o.id); o.scrollIntoView?.({ block: 'nearest' }); } else inp.removeAttribute('aria-activedescendant'); };
    const close = () => { lb.hidden = true; inp.setAttribute('aria-expanded', 'false'); inp.removeAttribute('aria-activedescendant'); if (DD_OPEN === close) DD_OPEN = null; };
    const open = (filter: boolean) => { const s2 = filter ? inp.value.trim().toLowerCase() : ''; shown = all().filter((o) => !s2 || `${o.v} ${o.t}`.toLowerCase().includes(s2)).slice(0, 200);
      if (!shown.length) { close(); return; } lb.replaceChildren(...shown.map((o, i) => option(id, i, o.v, o.v === inp.value, false, o.t && o.t !== o.v ? o.t : '')));
      lb.hidden = false; inp.setAttribute('aria-expanded', 'true'); act = -1; place(); mark(); if (DD_OPEN && DD_OPEN !== close) DD_OPEN(false); DD_OPEN = close; DD_PLACE = place; };
    const choose = (i: number) => { const o = shown[i]; if (!o) return; close(); inp.value = o.v; inp.dispatchEvent(new Event('input', { bubbles: true })); inp.dispatchEvent(new Event('change', { bubbles: true })); };
    inp.addEventListener('focus', () => open(false)); inp.addEventListener('click', () => lb.hidden && open(false));
    inp.addEventListener('input', (e) => { if (e.isTrusted) open(true); });
    inp.addEventListener('blur', () => afterPress(() => close()));
    lb.addEventListener('mousedown', (e) => e.preventDefault()); lb.addEventListener('click', (e) => { const o = (e.target as Element).closest('.dd-o'); if (o) choose([...lb.children].indexOf(o)); });
    inp.addEventListener('keydown', (e) => { const k = e.key, n = shown.length, isOpen = !lb.hidden; let done = true;
      if (k === 'ArrowDown') { if (!isOpen) open(false); else { act = Math.min(n - 1, act + 1); mark(); } } else if (k === 'ArrowUp' && isOpen) { act = Math.max(0, act - 1); mark(); }
      // R5-12: Enter takes the marked suggestion, else keeps what was typed and closes the list, so it never stays open over
      // the next action (Continue); Enter then does what it does in the field
      else if (k === 'Enter' && isOpen && act >= 0) choose(act); else if (k === 'Enter' && isOpen) { close(); done = false; } else if (k === 'Escape' && isOpen) close(); else done = false;
      if (done) { e.preventDefault(); e.stopPropagation(); } });
  }
}

// Rows that scroll sideways (tabs, the context bar) fade at the cut edge, so a clipped word reads as "more this way"
const SCROLLERS = '.tabs, #ctx, .tw, .lad.wide';
export function markScrollers() { for (const el of document.querySelectorAll(SCROLLERS)) { const more = el.scrollWidth > el.clientWidth + 1; el.classList.toggle('fade-end', more && el.scrollLeft + el.clientWidth < el.scrollWidth - 2); el.classList.toggle('fade-start', more && el.scrollLeft > 2); } }

// The entity each isometric model draws (IsoStage registers it without an attribute, so the scene's markup stays the
// recorded one): its state badge is the model's problem mark, as a glyph on a [data-ent] row is in 2D.
export const isoEnts = new WeakMap<Element, { ent: string; pk?: string }>();
const isoOf = (el: Element) => { const g = el.closest('.iso-n'); return g ? isoEnts.get(g) ?? { ent: '' } : null; };
const isoEnt = (el: Element) => isoOf(el)?.ent ?? null;

// Every problem mark is a way in: focusable, labelled, opens the drill for its context.
export function markProblems(root: ParentNode = document) {
  // a model's state badge draws a few pixels wide at the drawing's scale: under a finger it is no touch target (24 px), so
  // on a coarse pointer the model itself and the list beside the drawing open the cause instead (#600 M15r)
  const finger = typeof matchMedia === 'function' && matchMedia('(pointer: coarse)').matches;
  // a mark an earlier pass drew is read again even when its component redrew it out of these selectors (its glyph turned
  // ok, its data-drill gone), so a mark that no longer opens a cause loses its role and label
  const drawn = ', .pmark, [aria-label$="explain cause"]';
  for (const el of root.querySelectorAll<HTMLElement>((finger ? '[data-drill], .fn-gp, .pill, .g-err, .g-warn, .g-unknown' : '[data-drill], .fn-gp, .pill, .g-err, .g-warn, .g-unknown, .iso-n .bdg') + drawn)) {
    if (el.closest('.drill-head, .howto, .keys, .legend2, #gloss-tip')) continue; if (el.closest('a, button, summary')) { el.classList.add('pmark-in'); continue; }
    // a glyph with no cause to open stays a plain glyph: a mark that opens nothing is a dead control. A mark that is its own
    // button (a drill's finding, which zooms to its cause) opens something. A mark drawn on an earlier pass is known by
    // the label it wrote, never by its pmark class alone: a component that redraws its class (a card whose state turned
    // ok) drops pmark and leaves the role and label, a dead "explain cause" button (UC-EXPLAIN-CAUSE owner)
    const candidate = !!el.dataset.drill || el.classList.contains('fn-gp') || el.classList.contains('pill') || !!el.closest('[data-ent]') || !!isoProblem(el);
    if (!candidate || (!problemFor(el) && !el.hasAttribute('data-zoom'))) { if (el.classList.contains('pmark') || /(^| )explain cause$/.test(el.getAttribute('aria-label') ?? '')) { el.classList.remove('pmark'); el.removeAttribute('role'); el.removeAttribute('tabindex'); el.removeAttribute('aria-label'); } continue; }
    el.removeAttribute('aria-hidden'); if (!el.hasAttribute('tabindex')) el.setAttribute('tabindex', '0'); el.setAttribute('role', 'button'); el.classList.add('pmark');
    const vis = (el.textContent || '').trim(); const why = el.dataset.reason || (el.closest<HTMLElement>('[data-ent]')?.dataset.ent || isoEnt(el) || '').split(':').slice(1).join(':');
    el.setAttribute('aria-label', `${vis} ${why ? why + ': ' : ''}explain cause`.trim());
  }
}
// Which drill a problem mark opens: its own data-drill, else the data layer's answer for the entity it sits on (or the
// page's selection). Unanswered, it opens none.
export const problems: { of: (ent: string) => string | null } = { of: (ent) => (ent.startsWith('svc:') ? drillKey(ent.slice(4)) : null) };
// a model's drill: its problem key, else the data layer's answer for the entity it draws
const isoProblem = (el: Element) => { const o = isoOf(el); return o ? o.pk || (o.ent ? problems.of(o.ent) : null) : null; };
export function problemFor(el: HTMLElement) {
  if (el.dataset.drill) return el.dataset.drill;
  const iso = isoOf(el); if (iso) return isoProblem(el); // a model's badge opens its own problem's cause, never the page's
  // a figure's glyph sits beside the node it marks: that node is its host
  const host = el.closest<HTMLElement>('[data-ent]') ?? (el.classList.contains('fn-g') ? (el.previousElementSibling as HTMLElement | null)?.closest<HTMLElement>('[data-ent]') : null); const s = curSel(); const ek = host ? host.dataset.ent! : s ? s.k + ':' + s.n : '';
  return ek ? problems.of(ek) : null;
}

// No per-row Agent prompt (flow audit C4): Ask an agent lives in the page header, a dialog or a list header only
// (AgentPrompt.svelte), so nothing decorates the page's own buttons with one any more.

// Run the post-processors whenever the page's DOM changes, plus the popups'
// and the scrollers' page-wide handlers. Returns the uninstaller.
// Side-by-side catalog cards: the action rows sit at the bottom and share the tallest row's height, so they line up
//
export function eqActions(root: ParentNode = document) {
  for (const g of root.querySelectorAll('#app .offcards, #app .gpcards, #app .cards')) {
    const A = [...g.querySelectorAll<HTMLElement>(':scope > .dcard > .actions')]; A.forEach((a) => (a.style.minBlockSize = ''));
    const rows = new Map<number, HTMLElement[]>(); A.forEach((a) => { const k = Math.round(a.parentElement!.getBoundingClientRect().top); (rows.get(k) || rows.set(k, []).get(k)!).push(a); });
    for (const R of rows.values()) { const m = Math.max(...R.map((a) => a.offsetHeight)); R.forEach((a) => (a.style.minBlockSize = m + 'px')); }
  }
}

// The render-time humanizer (W28, RC22): the last pass over every page's text, so a code, a Go duration, a media type, a
// prefixed identity or a UTC clock a view drew as it came reads in words whichever component drew it. A file, a command
// or a value a person copies (pre, code, a field, the Code view, .mono, [data-raw]) stays as written, and so does a
// catalog code (INTERFACE_ABSENT), which humanText leaves to the reason beside it only when it is UPPER_SNAKE.
const RAW = 'pre, code, textarea, input, select, script, style, .codeview, .mono, [data-raw], [contenteditable=true]';
const HUMAN_TRIGGER = /team:|pod-spec|nclaimed|[a-z][A-Z]|\d[hms]\b|[Aa]pplication\/|UTC|oidc:|agent:|apiserver|sha256:|run pacto |\(`?pacto |\.[a-z]+[A-Z]|=[^\s&]*&|-(?:freeze|pause)-|@|\b([A-Za-z][a-z]+) \1\b/;
const humanizeNode = (n: Node) => {
  const t = n.nodeValue ?? '';
  // R16-14 (RC22): the trigger is the humanizer's own words plus every raw form of the one list (kit/rawforms.ts), so no
  // form humanText words is left unread because a separate trigger list forgot it (the API path, the indexed field path)
  if (t.trim().length < 3 || !(HUMAN_TRIGGER.test(t) || rawFormIn(t)) || n.parentElement?.closest(RAW)) return;
  // a command a server's sentence names ('… and run pacto ci') is Ask an agent's, never page copy (humanText)
  const h = humanText(t)
    // a dotted key with a camelCase part reads as the setting it is (delivery.breakGlass.enabled: the Emergency access
    // setting, data/refusal.ts settingSaid), else as its last part in words (spec.kubeConfig: kube config); the whole key
    // is read, never a camelCase part of it
    .replace(/(?<![\w/.-])[a-z][A-Za-z0-9]*(?:\.[a-z][A-Za-z0-9]*)+(?![\w-])/g, (k) => (/[A-Z]/.test(k) ? settingSaid(k) || human(k.split('.').filter((x) => x !== 'enabled').pop()!) : k));
  if (h !== t) n.nodeValue = h;
};
export function humanizeText(root: Node = document.body) {
  if (root.nodeType === Node.TEXT_NODE) return humanizeNode(root);
  const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  for (let n = w.nextNode(); n; n = w.nextNode()) humanizeNode(n);
}

export function installPost() {
  let queued = 0;
  const run = () => { queued = 0; humanizeText(); markProblems(); titleTruncated(); enhanceSelects(); requestAnimationFrame(() => { markScrollers(); eqActions(); }); };
  // a select is themed in the mutation's own microtask, so no reader (a person's click, an agent's script) ever meets the
  // native one that is about to hide; the rest waits for the next frame
  const mo = new MutationObserver(() => { enhanceSelects(); if (!queued) queued = requestAnimationFrame(run); });
  // a mark's cause is its data-drill or the entity it sits on: a component that redraws either in place (a card whose
  // state turned ok drops its data-drill) moves no node, so the observer reads those attributes too
  mo.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-drill', 'data-ent'] });
  // a text a component rewrote in place reads in words too (its own write changes nothing the second time)
  const mt = new MutationObserver((rs) => { for (const r of rs) humanizeText(r.target); });
  mt.observe(document.body, { characterData: true, subtree: true });
  run();
  // popups whose select is gone
  const onhash = () => setTimeout(() => document.querySelectorAll('body > .dd-lb, main > .dd-lb').forEach((lb) => { if (!document.querySelector(`[aria-controls="${CSS.escape(lb.id)}"]`)) lb.remove(); }), 0);
  const ondown = (e: PointerEvent) => { if (DD_OPEN && !(e.target as Element).closest('.dd, .dd-lb')) DD_OPEN(false); };
  let truncT: ReturnType<typeof setTimeout> | undefined;
  const onresize = () => { DD_OPEN?.(false); clearTimeout(truncT); truncT = setTimeout(() => { titleTruncated(); markScrollers(); eqActions(); }, 200); };
  // the popup follows its field while the page scrolls; a sideways scroller updates its fades
  const onscroll = (e: Event) => { const t = e.target as Element; if (DD_OPEN && !t.closest?.('.dd-lb')) DD_PLACE?.(); if (t.matches?.(SCROLLERS)) markScrollers(); };
  // the mark handlers: a problem mark (or a mark inside a link or button) opens the drill for its cause instead of
  // what it sits in; inside the drill only a mark with its own drill moves. Enter and Space press a focused mark.
  const onmark = (e: MouseEvent) => {
    const m = (e.target as Element).closest?.<HTMLElement>('.pmark, .pmark-in'); if (!m) return;
    const key = m.closest('.drill') ? m.dataset.drill : problemFor(m); if (!key) return;
    e.preventDefault(); e.stopPropagation(); location.hash = withQ(pathOf(), { drill: key, dp: '' });
  };
  const onmarkkey = (e: KeyboardEvent) => { const t = e.target as HTMLElement; if ((e.key === 'Enter' || e.key === ' ') && t.classList?.contains('pmark')) { e.preventDefault(); t.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true })); } };
  addEventListener('hashchange', onhash); document.addEventListener('pointerdown', ondown, true); addEventListener('resize', onresize); document.addEventListener('scroll', onscroll, true);
  document.addEventListener('click', onmark, true); document.addEventListener('keydown', onmarkkey);
  return () => { mo.disconnect(); mt.disconnect(); removeEventListener('hashchange', onhash); document.removeEventListener('pointerdown', ondown, true); removeEventListener('resize', onresize); document.removeEventListener('scroll', onscroll, true); document.removeEventListener('click', onmark, true); document.removeEventListener('keydown', onmarkkey); };
}
// cold test 15 C6: a deep link to a field puts the person on it: the field is found once it is drawn (tries every 100 ms,
// up to max), a fold around it opens, a select the page draws as a dropdown is reached through its combobox, and it scrolls
// into view and takes the focus. Every deep link to a field reads this one rule. Resolves the element focused, or null.
export function focusField(find: () => HTMLElement | null | undefined, max = 30): Promise<HTMLElement | null> {
  return new Promise((done) => {
    let n = 0;
    const go = () => {
      const el = find();
      if (!el) { if (++n < max) setTimeout(go, 100); else done(null); return; }
      for (let d = el.closest('details'); d; d = d.parentElement?.closest('details') ?? null) d.open = true;
      const t = el.matches('.dd-native') ? el.nextElementSibling?.querySelector<HTMLElement>('.dd-btn') ?? el : el;
      t.scrollIntoView?.({ block: 'center' }); t.focus();
      done(t);
    };
    go();
  });
}

// reveal (V39b, RC39): a panel that opens on a person's click (a focus panel, a details box) scrolls into view and takes
// focus, so it never opens below the fold unseen. Use as an attachment: <section {@attach reveal}>. Its heading takes focus
// when it has one (tabindex -1), else the panel.
export function reveal(el: HTMLElement) {
  const f = requestAnimationFrame(() => {
    el.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' });
    const h = el.querySelector<HTMLElement>('h2[tabindex], h3[tabindex], [data-reveal-focus]');
    if (!el.hasAttribute('tabindex') && !h) el.setAttribute('tabindex', '-1');
    (h ?? el).focus({ preventScroll: true });
  });
  return () => cancelAnimationFrame(f);
}
