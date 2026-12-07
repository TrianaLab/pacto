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
 * ported dashboard, whose approved mockup draws 32px controls: there it is WCAG 2.5.8's 24px.
 */
export async function touchProblems(page: Page, min = 44): Promise<string[]> {
  return page.evaluate((min) => {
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
    for (const el of document.querySelectorAll(`body :is(${sel})`)) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || hidden(el) || el.closest('[popover]:not(:popover-open), dialog:not([open])')) continue;
      if (el.tagName === 'A' && inSentence(el)) continue;
      if (r.width < min - 0.5 || r.height < min - 0.5) {
        const t = (el.textContent || el.getAttribute('aria-label') || '').trim().replace(/\s+/g, ' ').slice(0, 32);
        out.push(`a ${Math.round(r.width)}x${Math.round(r.height)}px touch target, under ${min}x${min}: <${el.tagName.toLowerCase()}> "${t}"`);
      }
    }
    return [...new Set(out)];
  }, min);
}
