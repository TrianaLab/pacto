// The no-remount self-check fixture (#600 M13b4): the pre-fix behaviour, put back into the page under test. Before the fix,
// a live tick re-rendered Delivery's zoomed environment, so the zoom card was detached and re-created; this init script
// does the same after every window.__liveTick, so no-remount-on-live-tick.mjs is proven to catch it on the build it runs
// against (the approved HTML, the oracle or the real build) with no saved copy of an older page.
(() => {
  let real;
  const remount = () => { for (const w of document.querySelectorAll('.mt-wrap.zoomed')) w.replaceWith(w.cloneNode(true)); };
  Object.defineProperty(window, '__liveTick', {
    configurable: true,
    get() { return real && ((changed) => Promise.resolve(real(changed)).then((r) => { remount(); return r; })); },
    set(v) { real = v; },
  });
})();
