import { expect, type Page } from '@playwright/test';

/*
 * Readiness waits and touch checks the browser specs share. `page.ts`, not `*.spec.ts`, so Playwright does not collect
 * it as a test file. Every wait is on something the app itself reports, never on a guess at how long it takes.
 */

/**
 * appReady opens `path` and returns once the dashboard can answer: the wasm engine has resolved `window.__pactoReady`
 * (boot.js sets it, and every API call queues behind it) and the page has drawn its heading.
 */
export async function appReady(page: Page, path = '/'): Promise<void> {
  await page.goto(path);
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await loaded(page);
}

/**
 * settle waits for the page to stop moving, so an audit samples it at rest: a fade's
 * mid-flight opacity transiently dips muted text below the AA ratio and reports a
 * contrast failure against a colour the reader never sees.
 *
 * Two consecutive quiet samples rather than one: a test gates on a heading, the list
 * under it arrives later, and an entrance that begins between the samples resets the
 * count. Every product animation is finite by design (an alarm pulses a few times, never
 * an infinite loop, precisely so this can be a real wait), so the
 * deadline is a backstop against a bug, not the normal path.
 */
export async function settle(page: Page): Promise<void> {
  const deadline = Date.now() + 6_000;
  const moving = () => page.evaluate(() => (document.getAnimations?.() ?? []).some((a) => a.playState === 'running'));
  let quiet = 0;
  while (quiet < 2 && Date.now() < deadline) {
    quiet = (await moving()) ? 0 : quiet + 1;
    await page.waitForTimeout(200); // the sampling interval, not a guess at an end
  }
}

/** The route has drawn its answer: a heading, and nothing still loading. It checks
 *  every 25 ms: expect.poll's default steps (100, 250, 500, 1000 ms) rounded a
 *  route change up to the next step, so one route timed anywhere from 90 to 850 ms. */
export async function loaded(page: Page) {
  await expect(page.locator('h1').first()).toBeVisible({ timeout: 30_000 });
  await expect.poll(() => page.evaluate(() =>
    !document.querySelector('[aria-busy="true"]') &&
    ![...document.querySelectorAll('main *')].some((el) => /^Loading\b/.test((el.textContent ?? '').trim()) && (el as HTMLElement).offsetParent !== null && el.children.length === 0)),
  { timeout: 30_000, intervals: [25] }).toBe(true);
}

/**
 * touchProblems is the SPEC 23 touch rule: on a coarse pointer every visible control and
 * every link outside running text is at least 44x44px. A link inside a sentence keeps its
 * line (WCAG 2.5.8 exempts inline targets). It reports nothing on a fine pointer. min lowers the size for the
 * dashboard, which draws 32px controls: there it is WCAG 2.5.8's 24px. scope narrows it to one part of the page (the
 * demo story's chrome).
 */
export async function touchProblems(page: Page, min = 44, scope = 'body'): Promise<string[]> {
  return page.evaluate(([min, scope]) => {
    if (!matchMedia('(pointer: coarse)').matches) return [];
    const out: string[] = [];
    const hidden = (el: Element) => {
      // Behind an open modal dialog (the problem drill) the page is inert and covered: the reader sees only the dialog.
      const modal = document.querySelector('dialog:modal');
      if (modal && !modal.contains(el)) return true;
      for (let p: Element | null = el; p && p !== document.body; p = p.parentElement) {
        const cs = getComputedStyle(p);
        if (cs.display === 'none' || cs.visibility === 'hidden') return true;
        if (cs.position === 'absolute' && (cs.clip === 'rect(0px, 0px, 0px, 0px)' || cs.clipPath === 'inset(50%)')) return true;
        if (p.tagName === 'DETAILS' && !(p as HTMLDetailsElement).open && !el.closest('summary')) return true;
      }
      return false;
    };
    // In a sentence: an inline link whose nearest block also holds words of its own, or
    // a link in running text (a paragraph that is not a .go row of links, a caption).
    const inSentence = (a: Element) => {
      if (a.closest('p:not(.go), figcaption, .t-meta, .lead, .dist-scope')) return true;
      if (!/^inline$/.test(getComputedStyle(a).display)) return false;
      let blk = a.parentElement;
      while (blk && /^inline/.test(getComputedStyle(blk).display)) blk = blk.parentElement;
      return !!blk && (blk.textContent ?? '').replace(/\s+/g, '').length > (a.textContent ?? '').replace(/\s+/g, '').length;
    };
    const sel = 'a[href], button, select, input:not([type=hidden]):not([type=checkbox]):not([type=radio]), summary, [role=button]';
    for (const el of document.querySelectorAll(`${scope} :is(${sel})`)) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || hidden(el) || el.closest('[popover]:not(:popover-open), dialog:not([open])')) continue;
      if (el.tagName === 'A' && inSentence(el)) continue;
      if (r.width < min - 0.5 || r.height < min - 0.5) {
        const t = (el.textContent || el.getAttribute('aria-label') || '').trim().replace(/\s+/g, ' ').slice(0, 32);
        out.push(`a ${Math.round(r.width)}x${Math.round(r.height)}px touch target, under ${min}x${min}: <${el.tagName.toLowerCase()}> "${t}"`);
      }
    }
    return [...new Set(out)];
  }, [min, scope] as const);
}

/** storyAtRest waits until the demo story stops scrolling the window to keep what it points at in view. */
export async function storyAtRest(page: Page): Promise<void> {
  let y = -1;
  for (let still = 0, i = 0; still < 3 && i < 20; i++) {
    const now = await page.evaluate(() => scrollY);
    still = now === y ? still + 1 : 0;
    y = now;
    await page.waitForTimeout(200); // the sampling interval, not a guess at an end
  }
}

/**
 * storyProblems is the demo story's rule that its chrome never covers what it points at: the coach line and the phone
 * thumb bar stay clear of the spotlit control, then of its result. An element taller than the room left above the
 * chrome needs only its top edge in that room. The story brings the element into view on each frame, detection and
 * window size, so the rule gives it a moment before it reports.
 */
export async function storyProblems(page: Page): Promise<string[]> {
  const read = () => page.evaluate(() => {
    const spot = document.querySelector('[data-testid="story-spotlight"]');
    if (!spot) return [];
    const PAD = 6; // Spotlight.svelte draws its outline 6px outside the element
    const s = spot.getBoundingClientRect();
    const el = { top: s.top + PAD, bottom: s.bottom - PAD, left: s.left + PAD, right: s.right - PAD };
    const chrome = [...document.querySelectorAll('[data-testid="story-coach"], [data-testid="story-thumb"]')]
      .filter((c) => getComputedStyle(c).display !== 'none' && c.getClientRects().length > 0);
    const fixed = chrome.filter((c) => getComputedStyle(c.closest('.dock') ?? c).position === 'fixed').map((c) => c.getBoundingClientRect().top);
    const room = Math.min(innerHeight, ...fixed);
    const out: string[] = [];
    if (el.bottom - el.top > room) {
      if (el.top < 0 || el.top >= room) out.push(`the spotlit element starts at ${Math.round(el.top)}px, outside the ${Math.round(room)}px above the story chrome`);
      return out;
    }
    for (const c of chrome) {
      const r = c.getBoundingClientRect();
      if (r.left < el.right && r.right > el.left && r.top < el.bottom && r.bottom > el.top) {
        out.push(`<${c.getAttribute('data-testid')}> (${Math.round(r.top)} to ${Math.round(r.bottom)}px) covers the spotlit element (${Math.round(el.top)} to ${Math.round(el.bottom)}px)`);
      }
    }
    return out;
  });
  if (!(await page.getByTestId('story-spotlight').count())) return [];
  await storyAtRest(page);
  let out = await read();
  for (let i = 0; i < 10 && out.length; i++) {
    await page.waitForTimeout(200);
    out = await read();
  }
  return out;
}
