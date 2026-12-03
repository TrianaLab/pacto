import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';
import { LAYOUT_COHESION_PENDING } from '../src/lib/cohesionAllowlist';

// The detector rules of the approved mockup (docs/superpowers/mockup-suite, #600 amendments
// 26f to 26l and 2026-11-28) that were not layout-gate rules yet, ported to the dashboard
// (#600 P35). `detectors.ts`, not `*.spec.ts`, so Playwright does not collect it;
// layoutGate.ts re-exports it, the layout matrix runs the static rules at every viewport
// and axe.spec.ts runs the interactive ones once per route.
//
// Static (detectorProblems, in the page, no click):
//  - noUidLabels (Decision 5): no visible text outside a code or copy element shows a raw
//    uid (8-4-4 hex) or a sha256 digest of 12 hex or more;
//  - contrast: every encoded line (a figure wire, a metro track) reaches 3:1 against the
//    background behind it, its opacity included;
//  - centredLabel: a single-line button label sits within 2px of its box's centre;
//  - siblingButtonsMatch: in one action group every non-primary button shares border,
//    radius, height and font size;
//  - degenerateLabels: three or more siblings of one list, option or choice group never
//    read the same, and no option of a choice group is one character (a digit excepted);
//  - gateOnLine: a metro marker sits within 2px of its own line's segment;
//  - gateStacksDoNotOverlap: no two metro markers (gate stacks and waiting counts) intersect,
//    whatever their line or segment (maintainer report 2026-11-29: the stacks before
//    production collided).
// Interactive (one route at a time, the page as the route opened it):
//  - nothingOverTopbar: scrolled, nothing of the page paints over the top bar;
//  - openStateProblems: each popover, listbox, menu, dialog and disclosure opened in
//    turn: the static rules and axe while open (the open-state sweep), the trigger keeps
//    its size and the page outside the overlay does not move (noLayoutShiftOnOpen), a
//    dialog opens on screen below the top bar and takes focus (zoom-in-viewport), keeps
//    Tab inside and Escape closes it without losing focus to the body;
//  - deadButtonProblems: a visible enabled button does something observable within
//    400ms (noDeadButton);
//  - liveTickProblems: with the route's own state open (a zoom, a drill, a panel) and
//    again inside each open state of the sweep, a live tick lands twice, once with the
//    same answers and once with changed ones, and no open element, figure or live region
//    is detached or re-created, loses focus or flashes, scroll stays, and with the same
//    answers no open element's box moves (noRemountOnLiveTick, #600 P36d).
// A leakage check (no view of one item renders tokens unique to another) needs the create
// flow, which waits for 510-S10 (P26-P27a); P39 adds it there.

const AXE_TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];
// Overlays: what may cover the page, and what never counts as the page moving.
const OVERLAY = '[popover], [role=listbox], [role=menu], [role=dialog], dialog, [role=tooltip], [role=status].toast, .toast, [data-overlay]';

/** detectorProblems runs the static detector rules over the page as it is. */
export async function detectorProblems(page: Page): Promise<string[]> {
  return page.evaluate(([OVERLAY_SEL, pending]) => {
    const out: string[] = [];
    const pageId = document.querySelector('main[data-page]')?.getAttribute('data-page') ?? '';
    const modal = document.querySelector('dialog:modal');
    const root = modal ?? document.querySelector('#app') ?? document.body;
    const shown = (el: Element) => (el as HTMLElement).checkVisibility?.({ visibilityProperty: true, opacityProperty: true }) !== false && el.getClientRects().length > 0;
    const say = (el: Element) => `<${el.tagName.toLowerCase()}${el.getAttribute('data-testid') ? ` ${el.getAttribute('data-testid')}` : ''}> "${(el.textContent ?? '').trim().replace(/\s+/g, ' ').slice(0, 40)}"`;

    // noUidLabels: a raw identifier as a label. A code, copy or title-only value is its home.
    const RAW = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}|sha256:[0-9a-f]{12,}/i;
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    const named = new Set<Element>();
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const t = n.textContent ?? '';
      const host = n.parentElement;
      if (!host || !RAW.test(t) || named.has(host) || pending.includes(pageId)) continue;
      if (host.closest('code, pre, kbd, samp, .copyable, [data-copy], textarea, script, style, [aria-hidden="true"], .visually-hidden, svg')) continue;
      if (!shown(host)) continue;
      named.add(host);
      out.push(`noUidLabels (page ${pageId}): ${say(host)} shows ${t.match(RAW)![0]} as a label`);
    }

    // contrast: encoded lines at 3:1 against what is behind them.
    const rgb = (c: string) => { const m = c.match(/[\d.]+/g)?.map(Number) ?? [0, 0, 0, 0]; return { r: m[0], g: m[1], b: m[2], a: m.length > 3 ? m[3] : 1 }; };
    const lum = ({ r, g, b }: { r: number; g: number; b: number }) => {
      const f = (v: number) => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4; };
      return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
    };
    const behind = (el: Element) => {
      for (let p: Element | null = el.parentElement; p; p = p.parentElement) {
        const c = rgb(getComputedStyle(p).backgroundColor);
        if (c.a >= 0.99) return c;
      }
      return rgb(getComputedStyle(document.body).backgroundColor);
    };
    for (const line of root.querySelectorAll('svg .wire path.w, svg line.mm-t')) {
      if (!shown(line)) continue;
      const cs = getComputedStyle(line);
      if (cs.stroke === 'none' || cs.display === 'none' || line.closest('.mm-dim, .wire.off')) continue;
      let alpha = rgb(cs.stroke).a * parseFloat(cs.strokeOpacity || '1');
      for (let p: Element | null = line; p && p !== root; p = p.parentElement) alpha *= parseFloat(getComputedStyle(p).opacity || '1');
      const bg = behind(line), fg = rgb(cs.stroke);
      const mix = { r: fg.r * alpha + bg.r * (1 - alpha), g: fg.g * alpha + bg.g * (1 - alpha), b: fg.b * alpha + bg.b * (1 - alpha) };
      const [hi, lo] = [lum(mix), lum(bg)].sort((a, b) => b - a);
      const ratio = (hi + 0.05) / (lo + 0.05);
      if (ratio < 3) out.push(`contrast: an encoded line (${line.getAttribute('class')}) reaches ${ratio.toFixed(2)}:1, under 3:1`);
    }

    // centredLabel and siblingButtonsMatch, over the shared buttons.
    const btns = [...root.querySelectorAll('.btn')].filter((b) => shown(b) && !b.closest(OVERLAY_SEL));
    for (const b of btns) {
      const r = b.getBoundingClientRect();
      if (r.height >= 48 || getComputedStyle(b).display === 'contents') continue;
      const cs = getComputedStyle(b);
      if (cs.justifyContent && /start|left|space-between/.test(cs.justifyContent)) continue;
      // The label the reader sees: its text nodes, never a visually hidden name.
      const q: DOMRect[] = [];
      const tw = document.createTreeWalker(b, NodeFilter.SHOW_TEXT);
      for (let n = tw.nextNode(); n; n = tw.nextNode()) {
        if (!(n.textContent ?? '').trim() || n.parentElement?.closest('.visually-hidden, [hidden]')) continue;
        const rg = document.createRange();
        rg.selectNodeContents(n);
        q.push(...[...rg.getClientRects()].filter((x) => x.width > 0.5 && x.height > 0.5));
      }
      if (!q.length) continue;
      const tl = Math.min(...q.map((x) => x.left)), tr = Math.max(...q.map((x) => x.right)), tt = Math.min(...q.map((x) => x.top)), tb = Math.max(...q.map((x) => x.bottom));
      if (tb - tt > 26 || tr - tl > r.width) continue;
      const L = r.left + parseFloat(cs.borderLeftWidth) + parseFloat(cs.paddingLeft), R = r.right - parseFloat(cs.borderRightWidth) - parseFloat(cs.paddingRight);
      const T = r.top + parseFloat(cs.borderTopWidth) + parseFloat(cs.paddingTop), B = r.bottom - parseFloat(cs.borderBottomWidth) - parseFloat(cs.paddingBottom);
      const dx = (tl + tr) / 2 - (L + R) / 2, dy = (tt + tb) / 2 - (T + B) / 2;
      if (Math.abs(dx) > 2 || Math.abs(dy) > 2) out.push(`centredLabel: ${say(b)} label off centre by ${dx.toFixed(1)}px, ${dy.toFixed(1)}px`);
    }
    const groups = new Map<Element, Element[]>();
    for (const b of btns) {
      if (b.matches('.btn-primary, .btn-danger, [aria-pressed="true"], [aria-current]:not([aria-current="false"]), [aria-selected="true"]')) continue;
      const p = b.parentElement;
      if (p) groups.set(p, [...(groups.get(p) ?? []), b]);
    }
    for (const items of groups.values()) {
      if (items.length < 2) continue;
      const sig = (el: Element) => {
        const cs = getComputedStyle(el);
        const icon = !(el.textContent ?? '').trim() || /^[^\p{L}\p{N}]$/u.test((el.textContent ?? '').trim());
        return [cs.borderTopWidth, cs.borderTopStyle, cs.borderTopLeftRadius, Math.round(el.getBoundingClientRect().height), icon ? '' : cs.fontSize];
      };
      const S = items.map(sig);
      const count = new Map<string, number>();
      for (const s of S) count.set(s.join('|'), (count.get(s.join('|')) ?? 0) + 1);
      const major = [...count.entries()].sort((a, b) => b[1] - a[1])[0][0].split('|');
      const NAMES = ['border width', 'border style', 'radius', 'height', 'font size'];
      S.forEach((s, i) => {
        const diff = s.map((v, k) => (String(v) !== major[k] && !(k === 4 && (!v || !major[k])) ? `${NAMES[k]} ${v} vs ${major[k]}` : '')).filter(Boolean);
        if (diff.length) out.push(`siblingButtonsMatch: ${say(items[i])} differs from its sibling buttons: ${diff.join(', ')}`);
      });
    }

    // degenerateLabels: one list or choice group with three or more items reading the same.
    const text = (el: Element) => (el.textContent ?? '').trim().replace(/\s+/g, ' ');
    const lists: [Element, Element[], boolean][] = [];
    for (const g of root.querySelectorAll('ul, ol, [role=listbox], [role=radiogroup], [role=group], fieldset')) {
      if (!shown(g)) continue;
      const choice = g.matches('[role=listbox], [role=radiogroup], fieldset') || !!g.querySelector(':scope > * input[type=checkbox], :scope > * input[type=radio]');
      const kids = [...g.children].filter((k) => shown(k) && k.getAttribute('aria-hidden') !== 'true');
      lists.push([g, kids, choice]);
    }
    for (const [g, kids, choice] of lists) {
      const by = new Map<string, number>();
      for (const k of kids) { const t = text(k); if (t) by.set(t, (by.get(t) ?? 0) + 1); }
      // A label, never a sentence: identical rows of data are the data's business.
      for (const [t, n] of by) if (n >= 3 && t.length <= 32) out.push(`degenerateLabels: ${n} items of ${say(g).slice(0, 40)} all read "${t.slice(0, 40)}"`);
      if (choice) {
        const one = kids.filter((k) => text(k).length === 1 && !/^\d$/.test(text(k)));
        if (one.length) out.push(`degenerateLabels: ${one.length} options of ${say(g).slice(0, 40)} are one character`);
      }
    }

    // gateOnLine: each metro marker on its own line's segment. gateStacksDoNotOverlap: no
    // two markers intersect, on one segment or across segments and lines.
    for (const mm of root.querySelectorAll('[data-testid="metro-map"]')) {
      const tracks = [...mm.querySelectorAll('line[data-track]')].map((l) => {
        const svg = (l as SVGLineElement).ownerSVGElement!.getBoundingClientRect();
        const [x1, y1, x2, y2] = ['x1', 'y1', 'x2', 'y2'].map((a) => parseFloat(l.getAttribute(a) ?? '0'));
        return { track: l.getAttribute('data-track') ?? '', a: [svg.left + x1, svg.top + y1], b: [svg.left + x2, svg.top + y2] };
      });
      const dist = (p: number[], a: number[], b: number[]) => {
        const dx = b[0] - a[0], dy = b[1] - a[1]; const len = dx * dx + dy * dy;
        const t = len ? Math.max(0, Math.min(1, ((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / len)) : 0;
        return Math.hypot(p[0] - (a[0] + t * dx), p[1] - (a[1] + t * dy));
      };
      const marks = [...mm.querySelectorAll('[data-marker]')].filter(shown);
      const boxes = marks.map((m) => m.getBoundingClientRect());
      marks.forEach((m, i) => {
        const r = boxes[i]; const c = [r.left + r.width / 2, r.top + r.height / 2];
        const own = `${m.getAttribute('data-line')}|${m.getAttribute('data-edge')}`;
        const mine = tracks.find((t) => t.track === own);
        if (!mine) out.push(`gateOnLine: the marker ${say(m)} has no track ${own}`);
        else if (dist(c, mine.a, mine.b) > 2) out.push(`gateOnLine: the marker ${say(m)} sits off its segment ${own}`);
        for (let j = i + 1; j < marks.length; j++) {
          const o = boxes[j];
          if (r.left < o.right - 1 && o.left < r.right - 1 && r.top < o.bottom - 1 && o.top < r.bottom - 1) out.push(`gateStacksDoNotOverlap: the markers ${say(m)} (${own}) and ${say(marks[j])} (${marks[j].getAttribute('data-line')}|${marks[j].getAttribute('data-edge')}) overlap`);
        }
      });
    }
    return [...new Set(out)];
  }, [OVERLAY, LAYOUT_COHESION_PENDING.noUidLabels] as const).catch((e: Error) => [`detectors: ${e.message}`]);
}

/** nothingOverTopbar: scrolled down, nothing of the page paints over the top bar. */
export async function topbarProblems(page: Page): Promise<string[]> {
  await page.evaluate(() => window.scrollTo(0, Math.min(700, document.documentElement.scrollHeight)));
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  const hits = await page.evaluate((overlay) => {
    const bar = document.querySelector('header.navbar');
    if (!bar || !(bar as HTMLElement).checkVisibility?.()) return [];
    const rb = bar.getBoundingClientRect();
    const out: string[] = [];
    for (let x = Math.max(8, rb.left + 8); x < Math.min(innerWidth, rb.right) - 8; x += 24) {
      for (const y of [rb.top + 4, rb.top + rb.height / 2, rb.bottom - 4]) {
        const el = document.elementFromPoint(x, y);
        if (!el || el === document.documentElement || el === document.body || bar.contains(el) || el.closest(overlay)) continue;
        out.push(`${el.tagName.toLowerCase()}.${String(el.className).split(' ')[0]}@${Math.round(x)},${Math.round(y)}`);
      }
    }
    return out.slice(0, 3);
  }, OVERLAY);
  await page.evaluate(() => window.scrollTo(0, 0));
  return hits.length ? [`nothingOverTopbar: scrolled, the page paints over the top bar at ${hits.join(' ')}`] : [];
}

// What the reader is looking at: open disclosures and overlays, zooms, drawers and
// drills, the selected item, the figures and the live regions.
const WATCHED = ':is([aria-expanded="true"], details[open], dialog[open], [role=dialog], [popover], [data-testid$="zoom"], [data-testid*="drawer"], [data-testid="drill"], main [aria-pressed="true"], main [aria-selected="true"], main [aria-current]:not([aria-current="page"]), figure[data-fig], [data-live], [data-testid="metro-map"], main canvas)';

/** One live tick: the app polls as the reader's Apply asks, and the page settles. */
async function liveTick(page: Page, change: boolean): Promise<void> {
  await page.evaluate((chg) => {
    type W = { __lt?: { inflight: number; seen: number; change: boolean; at: string }; fetch: typeof fetch };
    const w = window as unknown as W;
    if (!w.__lt) {
      const lt = { inflight: 0, seen: 0, change: false, at: new Date().toISOString() };
      w.__lt = lt;
      const real = window.fetch.bind(window);
      // Every answer counted; a changed tick moves every asOf and snapshot id, as a new
      // fleet snapshot does, and keeps the rest of the answer as it was.
      const bump = (o: unknown): void => {
        if (Array.isArray(o)) { o.forEach(bump); return; }
        if (!o || typeof o !== 'object') return;
        const r = o as Record<string, unknown>;
        for (const k of Object.keys(r)) {
          if (k === 'asOf' && typeof r[k] === 'string' && r[k]) r[k] = lt.at;
          else if (k === 'snapshotId' && typeof r[k] === 'string' && r[k]) r[k] = `${r[k]}-tick`;
          else bump(r[k]);
        }
      };
      window.fetch = async (...args: Parameters<typeof fetch>) => {
        lt.inflight++; lt.seen++;
        try {
          const res = await real(...args);
          if (!lt.change || !(res.headers.get('content-type') ?? '').includes('json')) return res;
          const doc = await res.clone().json().catch(() => undefined);
          if (doc === undefined) return res;
          bump(doc);
          return new Response(JSON.stringify(doc), { status: res.status, statusText: res.statusText, headers: res.headers });
        } finally { lt.inflight--; }
      };
    }
    w.__lt.change = w.__lt.change || chg;
    w.__lt.seen = 0;
    window.dispatchEvent(new CustomEvent('pacto:refresh', { detail: { apply: true } }));
  }, change);
  // Quiet: answers asked and none in flight for three samples in a row.
  let quiet = 0;
  for (let i = 0; i < 60 && quiet < 3; i++) {
    await page.waitForTimeout(150);
    const s = await page.evaluate(() => (window as unknown as { __lt: { inflight: number; seen: number } }).__lt);
    quiet = s.seen > 0 && s.inflight === 0 ? quiet + 1 : 0;
  }
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
}

/** liveTickProblems is noRemountOnLiveTick over the page as it is (`at` names the state). */
export async function liveTickProblems(page: Page, at = ''): Promise<string[]> {
  const out: string[] = [];
  for (const change of [false, true]) {
    // The page at rest first: a scroll the caller just made (topbarProblems scrolls back
    // to the top) re-fits sticky rails on the next frame, which is no live tick's doing.
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
    const watched = await page.evaluate(([sel, same]) => {
      const w = window as unknown as { __lw?: { els: Element[]; boxes: number[][]; focus: Element | null; y: number; flash: string[]; shift: string[]; raf: number } };
      const say = (el: Element) => `<${el.tagName.toLowerCase()}${el.getAttribute('data-testid') ? ` ${el.getAttribute('data-testid')}` : ''}${el.id ? ` #${el.id}` : ''}> "${(el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 32)}"`;
      const shown = (el: Element) => (el as HTMLElement).checkVisibility?.({ visibilityProperty: true, opacityProperty: true }) !== false && el.getClientRects().length > 0;
      const els = [...document.querySelectorAll(sel)].filter((x) => shown(x) && !x.closest('[role=tooltip]')).slice(0, 80);
      const a = document.activeElement;
      if (a && a !== document.body && !els.includes(a)) els.push(a);
      for (const el of els) (el as HTMLElement).dataset.lw = say(el);
      const lw = { els, boxes: els.map((x) => { const r = x.getBoundingClientRect(); return [r.left, r.top + scrollY, r.width, r.height]; }), focus: a && a !== document.body ? a : null, y: scrollY, flash: [] as string[], shift: [] as string[], raf: 0 };
      w.__lw = lw;
      // Flash: a watched element that goes invisible for any frame of the tick.
      const sample = () => {
        for (const el of lw.els) {
          if (!el.isConnected) continue;
          const cs = getComputedStyle(el);
          if ((cs.visibility === 'hidden' || Number(cs.opacity) < 0.05) && !lw.flash.includes(say(el))) lw.flash.push(say(el));
        }
        // With the same answers nothing may move even for a frame (a loading line that comes and goes).
        if (same) lw.els.forEach((el, i) => {
          if (!el.isConnected || lw.shift.includes(say(el))) return;
          const r = el.getBoundingClientRect();
          const [l, t, wd, h] = lw.boxes[i];
          if (Math.abs(r.left - l) > 1 || Math.abs(r.top + scrollY - t) > 1 || Math.abs(r.width - wd) > 1 || Math.abs(r.height - h) > 1) lw.shift.push(say(el));
        });
        lw.raf = requestAnimationFrame(sample);
      };
      sample();
      return els.length;
    }, [WATCHED, !change] as const);
    if (!watched) return out;
    await liveTick(page, change);
    const got = await page.evaluate((same) => {
      const w = window as unknown as { __lw: { els: Element[]; boxes: number[][]; focus: Element | null; y: number; flash: string[]; shift: string[]; raf: number } };
      const lw = w.__lw;
      cancelAnimationFrame(lw.raf);
      const p: string[] = [];
      const label = (el: Element) => (el as HTMLElement).dataset.lw ?? el.tagName;
      for (const [i, el] of lw.els.entries()) {
        // A re-created element is a new one: the watched one is no longer in the page.
        if (!el.isConnected) { p.push(`${label(el)} is detached or re-created`); continue; }
        if (!same) continue;
        const r = el.getBoundingClientRect();
        const [l, t, wd, h] = lw.boxes[i];
        if (Math.abs(r.left - l) > 1 || Math.abs(r.top + scrollY - t) > 1 || Math.abs(r.width - wd) > 1 || Math.abs(r.height - h) > 1)
          p.push(`${label(el)} moves from ${Math.round(l)},${Math.round(t)} ${Math.round(wd)}x${Math.round(h)} to ${Math.round(r.left)},${Math.round(r.top + scrollY)} ${Math.round(r.width)}x${Math.round(r.height)}`);
      }
      for (const f of lw.flash) p.push(`${f} flashes (opacity or visibility)`);
      for (const f of lw.shift) p.push(`${f} moves during the tick`);
      if (lw.focus && document.activeElement !== lw.focus) p.push(`focus leaves ${label(lw.focus)}`);
      if (Math.abs(scrollY - lw.y) > 1) p.push(`the page scrolls from ${Math.round(lw.y)} to ${Math.round(scrollY)}`);
      for (const el of document.querySelectorAll('[data-lw]')) delete (el as HTMLElement).dataset.lw;
      return p;
    }, !change);
    for (const g of got) out.push(`${at ? `${at} ` : ''}noRemountOnLiveTick (${change ? 'changed' : 'same'} answers): ${g}`);
  }
  return [...new Set(out)];
}

const TRIGGERS = 'main :is([aria-haspopup]:not([aria-haspopup="false"]), [aria-expanded="false"], summary):not([aria-disabled="true"]):not([disabled])';

/** openStateProblems opens each popover, listbox, menu, dialog and disclosure of the
 *  route in turn (at most cap of them), checks it open and closes it again. reopen loads
 *  the route afresh when a trigger navigated away. */
export async function openStateProblems(page: Page, reopen: () => Promise<void>, cap = 6): Promise<string[]> {
  const out: string[] = [];
  const keys = await page.locator(TRIGGERS).evaluateAll((L) => L.filter((x) => (x as HTMLElement).checkVisibility?.() && x.getBoundingClientRect().width > 0)
    .map((x) => `${x.tagName}|${(x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)}`));
  const seen = new Set<string>();
  let opened = 0;
  for (const [i, key] of keys.entries()) {
    if (opened >= cap || seen.has(key)) continue;
    seen.add(key);
    const label = key.split('|')[1];
    const t = page.locator(TRIGGERS).filter({ visible: true }).nth(i);
    if (!(await t.count()) || (await t.evaluate((x) => `${x.tagName}|${(x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)}`).catch(() => '')) !== key) continue;
    await t.scrollIntoViewIfNeeded().catch(() => {});
    const h0 = await page.evaluate(() => location.hash);
    // Hold the element itself: once it opens it leaves the [aria-expanded=false] set and nth moves on.
    const th = await t.elementHandle().catch(() => null);
    if (!th) continue;
    const tb0 = await th.boundingBox().catch(() => null);
    const isSummary = await t.evaluate((x) => x.tagName === 'SUMMARY').catch(() => false);
    // A popover, listbox or menu overlays the page; an inline disclosure moves it by design.
    const popup = await t.evaluate((x) => !!x.getAttribute('aria-haspopup') && x.getAttribute('aria-haspopup') !== 'false').catch(() => false);
    // The page outside any overlay, element by element, so an element that appears on opening shifts no index.
    await page.evaluate((overlay) => {
      const w = window as unknown as { __ls?: [Element, number, number][] };
      w.__ls = [...document.querySelectorAll('main *')]
        .filter((x) => (x as HTMLElement).checkVisibility?.() && !x.closest(overlay) && x.getBoundingClientRect().width > 0)
        .slice(0, 600).map((x) => { const r = x.getBoundingClientRect(); return [x, r.left, r.top]; });
    }, OVERLAY);
    const y0 = await page.evaluate(() => scrollY);
    try { await th.click({ timeout: 2000 }); } catch { continue; }
    opened++;
    await page.waitForTimeout(300);
    const at = `[open: ${label}]`;
    if ((await page.evaluate(() => location.hash)) !== h0) { await reopen(); continue; } // a link that navigates opens nothing here
    // noLayoutShiftOnOpen: the trigger keeps its size; a popover or menu moves nothing outside it.
    const tb1 = await th.boundingBox().catch(() => null);
    if (popup && tb0 && tb1 && (Math.abs(tb0.width - tb1.width) > 1 || Math.abs(tb0.height - tb1.height) > 1)) out.push(`${at} noLayoutShiftOnOpen: the trigger changes size (${Math.round(tb0.width)}x${Math.round(tb0.height)} to ${Math.round(tb1.width)}x${Math.round(tb1.height)})`);
    if (popup && Math.abs((await page.evaluate(() => scrollY)) - y0) < 1) {
      const moved = await page.evaluate((overlay) => {
        const w = window as unknown as { __ls?: [Element, number, number][] };
        for (const [x, l, t] of w.__ls ?? []) {
          if (!x.isConnected || x.closest(overlay) || !(x as HTMLElement).checkVisibility?.()) continue;
          const r = x.getBoundingClientRect();
          if (Math.abs(r.left - l) > 1 || Math.abs(r.top - t) > 1) return `${x.tagName.toLowerCase()}.${String(x.className).split(' ')[0]} "${(x.textContent ?? '').trim().slice(0, 24)}" from ${Math.round(l)},${Math.round(t)} to ${Math.round(r.left)},${Math.round(r.top)}`;
        }
        return '';
      }, OVERLAY);
      if (moved) out.push(`${at} noLayoutShiftOnOpen: the page moves when it opens (${moved})`);
    }
    // zoom-in-viewport: an opened dialog shows on screen under the top bar and holds focus.
    const dlg = await page.evaluate(() => {
      const d = [...document.querySelectorAll('dialog[open], [role=dialog]')].find((x) => (x as HTMLElement).checkVisibility?.());
      if (!d) return null;
      const bar = document.querySelector('header.navbar')?.getBoundingClientRect().bottom ?? 0;
      const h = d.querySelector('h1, h2, h3, [role=heading]') ?? d;
      const r = h.getBoundingClientRect();
      const modal = d.matches('dialog:modal, [aria-modal="true"]');
      return { inView: r.top >= (modal ? 0 : bar) - 1 && r.bottom <= innerHeight + 1, focusIn: d.contains(document.activeElement), modal };
    });
    if (dlg && !dlg.inView) out.push(`${at} zoom-in-viewport: the dialog opens off screen`);
    if (dlg?.modal && !dlg.focusIn) out.push(`${at} zoom-in-viewport: the dialog opens without taking focus`);
    // The open-state sweep: the static rules and axe while it is open.
    for (const p of await detectorProblems(page)) out.push(`${at} ${p}`);
    // target-size stays in the page's own pass: an open overlay covers the targets beneath it by design.
    const axe = await new AxeBuilder({ page }).withTags(AXE_TAGS).disableRules(['target-size']).analyze().catch(() => ({ violations: [] as { id: string; nodes: { target: unknown[] }[] }[] }));
    for (const v of axe.violations) out.push(`${at} axe ${v.id} on ${v.nodes.slice(0, 2).map((n) => n.target.join(' ')).join(', ')}`);
    // noRemountOnLiveTick: a live tick while it is open keeps it open, in place.
    out.push(...await liveTickProblems(page, at));
    // A modal keeps Tab inside it, and Escape closes it without losing focus to the body.
    if (dlg?.modal) {
      let left = 0;
      for (let i = 0; i < 10; i++) {
        await page.keyboard.press('Tab');
        if (!(await page.evaluate(() => { const d = document.querySelector('dialog:modal, [aria-modal="true"]'); return !d || d.contains(document.activeElement); }))) left++;
      }
      if (left) out.push(`${at} keyboard: Tab leaves the open dialog ${left} times in 10`);
      await page.keyboard.press('Escape');
      await page.waitForTimeout(250);
      const after = await page.evaluate(() => ({ open: !!document.querySelector('dialog:modal, [aria-modal="true"]'), body: !document.activeElement || document.activeElement === document.body }));
      if (after.open) out.push(`${at} keyboard: Escape does not close the dialog`);
      else if (after.body) out.push(`${at} keyboard: focus is lost to the page body after Escape`);
    } else {
      await page.keyboard.press('Escape');
      if (isSummary && (await th.evaluate((x) => (x.parentElement as HTMLDetailsElement | null)?.open ?? false).catch(() => false))) await th.click().catch(() => {});
    }
    await page.waitForTimeout(150);
    if ((await page.evaluate(() => location.hash)) !== h0) await reopen();
  }
  return out;
}

const BUTTONS = 'main :is(button, [role=button]):not([disabled]):not([aria-disabled="true"]):not([aria-pressed="true"]):not([aria-selected="true"]):not([aria-current]):not([aria-checked="true"]):not([tabindex="-1"])';

/** deadButtonProblems clicks each visible enabled button of the route (at most cap) and
 *  requires an observable effect within 400ms: the URL, the DOM, focus, scroll, a
 *  download or a toggled aria state. reopen loads the route afresh after a click that
 *  navigated or opened a modal. */
export async function deadButtonProblems(page: Page, reopen: () => Promise<void>, cap = 8): Promise<string[]> {
  const out: string[] = [];
  const name = (x: Element) => (x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40);
  const labels = await page.locator(BUTTONS).filter({ visible: true }).evaluateAll((L) => L.map((x) => (x.getAttribute('aria-label') || x.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)));
  const seen = new Set<string>();
  let clicked = 0;
  for (const [i, label] of labels.entries()) {
    if (clicked >= cap || !label || seen.has(label)) continue;
    seen.add(label);
    const target = page.locator(BUTTONS).filter({ visible: true }).nth(i);
    if (!(await target.count()) || (await target.evaluate(name).catch(() => '')) !== label) continue;
    clicked++;
    await page.evaluate(() => {
      const w = window as unknown as { __fx: number; __h0: [string, number, Element | null]; __mo?: MutationObserver };
      w.__fx = 0;
      w.__h0 = [location.hash, scrollY, document.activeElement];
      w.__mo?.disconnect();
      w.__mo = new MutationObserver((m) => { if (m.some((x) => !(x.target as Element).closest?.('[role=tooltip]'))) w.__fx++; });
      w.__mo.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true });
    });
    let download = false;
    page.once('download', () => { download = true; });
    const h0 = await page.evaluate(() => location.hash);
    try { await target.click({ timeout: 1500 }); } catch { continue; }
    await page.waitForTimeout(400);
    const ok = download || await page.evaluate(() => {
      const w = window as unknown as { __fx: number; __h0: [string, number, Element | null] };
      const [h0, y0, a0] = w.__h0;
      return w.__fx > 0 || location.hash !== h0 || Math.abs(scrollY - y0) > 2 || document.activeElement !== a0;
    }).catch(() => true);
    if (!ok) out.push(`noDeadButton: "${label}" does nothing observable`);
    const reset = await page.evaluate((h) => location.hash !== h || !!document.querySelector('dialog:modal, [aria-modal="true"]'), h0).catch(() => true);
    if (reset) await reopen();
    else await page.keyboard.press('Escape');
  }
  return out;
}
