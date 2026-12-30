// The ported dashboard (#600): the stylesheet and frame, the page for the address and the data layer
// that feeds them from the generated SDK and the real poll.
import './styles.css';
import { mount } from 'svelte';
import Root from './Root.svelte';
import { installActing } from './kit/acting.ts';
import { installZoom } from './kit/zoom.ts';
import { nav, toast } from './ui.svelte.ts';
import { installChunkLoad } from './kit/chunkLoad.ts';
import { UPDATED_TEXT, DROPPED_TEXT } from './data/errors.ts';
import { loadFrame } from './data/frame.svelte.ts';
import { loading } from './data/core.ts';
import { RETRY_EVENT } from './data/errors.ts';
import { startLive } from './data/live.svelte.ts';
import { takeSignInLink } from '../lib/signInLink.ts';
import { trackParams } from './data/urlParams.ts';
// every read of an address parameter is recorded from the first one on, so a page can say which it ignored (U26)
trackParams();

// a sign-in link from the chart's NOTES (#token=) leaves the address before the router reads it
takeSignInLink();
// a bare address is Home; replaceState fires no hashchange, so the address state the router reads is told too
if (!location.hash) { history.replaceState(null, '', '#/'); nav.hash = location.hash; }
// a chunk a redeploy replaced reloads the page once, then says Pacto was updated (never the browser's raw text); a
// dropped connection says so and keeps the page
installChunkLoad(() => toast(UPDATED_TEXT, { act: ['Reload', () => location.reload()] }), () => toast(DROPPED_TEXT, 6000));
// the frame's figures first: the session's teams decide what a scoped page shows (scopeReady)
void loadFrame();
// R6-08 (RC60): Try again on a failed read (kit/LoadError, kit/Waiting) reads the frame again too: who is signed in, their
// teams (the scope) and the badge, so a read that failed while the engine restarted never leaves the tab signed out
addEventListener(RETRY_EVENT, () => void loadFrame());
mount(Root, { target: document.body });
// the glossary tooltip lives at the end of the page, appended at boot
// the glossary tip, the selection keys and the overlay manager load beside the first load: each acts on a page a reader
// already sees, so none is needed to draw it (the first load's budget, TestFirstLoadBudget)
void loading(import('./kit/GlossTip.svelte').then((m) => { mount(m.default, { target: document.body }); }));
// hover, focus and shift-click on any data-ent mark: the linked selection
void loading(import('./kit/selection.ts').then((m) => m.installSelection()));
// data-act buttons confirm with the server's plan; the page post-processors run after every change of the page
installActing();
// every data-act handler once, at boot: a button works the same on every page, whichever chunk drew it. Accept range
// and the palette's fleet search come with Home's data layer, loaded on its own so the first load stays in budget
// (Accept puts itself in front of the other planners whenever it lands)
const homeData = loading(import('./data/api/home.ts'));
void homeData.then((h) => h.installAccept());
// the drafts' publish and withdraw planners load with the write path they drive, beside the first load like Accept (its
// buttons are drawn only by a page that loads the same module, so it has landed before one is pressed)
void loading(import('./data/api/drafts.ts').then((d) => d.installDrafts()));
// the page post-processors (themed selects, titles, scroller fades, problem marks) load beside the first load: they
// work on what a page drew, and run over the whole page once they land (installPost runs them at once)
void loading(import('./kit/post.ts').then((m) => m.installPost()));
void loading(import('./kit/ovm.ts').then((m) => m.installOvm()));
// the detector suite's globals load on their own: they draw nothing, so they stay out of the first load's budget
void loading(import('./hooks.ts').then((m) => m.installHooks()));
// a zoom opens on screen and closing it brings the reader back to the item that opened it
installZoom();
// the palette searches the fleet as you type
void homeData.then((h) => h.installPalette());
startLive();
// a tab or link the page redraws after you follow it keeps the focus (the new page draws the same link again)
// and closing a panel the address opened (a drawer, ?do=) hands focus back to the link that opens it
let refocus: string[] = [];
let refocusT = 0;
addEventListener('hashchange', (e) => {
  const a = document.activeElement;
  const was = new URL(e.oldURL).hash, path = (h: string) => h.split('?')[0];
  refocus = [a instanceof HTMLAnchorElement && a.closest('#app') ? a.getAttribute('href') ?? '' : '', path(was) === path(location.hash) ? was : ''].filter(Boolean);
  clearTimeout(refocusT); refocusT = window.setTimeout(() => (refocus = []), 10000); // ponytail: the page has drawn by then
});
addEventListener('pointerdown', () => (refocus = []));
new MutationObserver(() => {
  if (!refocus.length || (document.activeElement && document.activeElement !== document.body)) return;
  const as = [...document.querySelectorAll<HTMLAnchorElement>('#app a[href], .view.on a[href]')];
  const l = refocus.map((h) => as.find((x) => x.getAttribute('href') === h)).find(Boolean);
  if (l) { l.focus({ preventScroll: true }); refocus = []; }
}).observe(document.body, { childList: true, subtree: true });
// a link to a part of the page (#c-validation) opens and scrolls to that part; the address keeps naming the page
document.addEventListener('click', (e) => {
  const a = (e.target as Element | null)?.closest?.('a[href^="#"]:not([href^="#/"])');
  if (!a || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const el = document.getElementById(decodeURIComponent(a.getAttribute('href')!.slice(1)));
  if (!el) return;
  e.preventDefault();
  if (el instanceof HTMLDetailsElement) el.open = true;
  el.scrollIntoView({ block: 'start' });
  (el instanceof HTMLDetailsElement ? el.querySelector<HTMLElement>(':scope > summary') : el)?.focus({ preventScroll: true });
});
