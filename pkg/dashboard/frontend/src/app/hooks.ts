// The globals the mockup's detector suite (e2e-mockup/) calls, and nothing else: the only module that writes to window.
// The area overlays arrive with their areas (M4-M10); an area registers its own here.
import { flushSync } from 'svelte';
import { openSearch, openDialog, pathOf } from './ui.svelte.ts';
import { agtFor, pageSpec, promptOf } from './kit/prompts.ts';
import { toastAct } from './kit/acting.ts';
import { forceTick } from './data/live.svelte.ts';
import { titleTruncated, markScrollers } from './kit/post.ts';
import { lastModel } from './data/api/delivery.ts';
import { readMap } from './data/api/arrives.ts';

// What an area registers for the suite (the fleet map's bench); __mock reads it, so window stays written only here.
export const areaHooks: { bench?: (frames?: number) => unknown } = {};

// the mockup's openers draw at once: the suite queries the opened panel on the next line, so each hook flushes Svelte
const now = <A extends unknown[]>(f: (...a: A) => unknown) => (...a: A) => flushSync(() => void f(...a));

export function installHooks() {
  Object.assign(window, {
    openSearch: now(openSearch),
    showHelp: now(() => openDialog({ kind: 'help' })),
    openConnect: now(() => openDialog({ kind: 'connect' })),
    openAgents: now(() => openDialog({ kind: 'agents', tools: agtFor(pathOf().split('/').filter(Boolean)), page: promptOf(pageSpec()) })),
    // the page's Code view, when the page has one (its header's Code button)
    openCode: () => document.querySelector<HTMLElement>('.view.on .code-btn')?.click(),
    // the page's delete dialog for key (claim:<service>:<offering>, deprecate:<service>, ...); the suite writes the mockup's
    // names, so a key this page does not carry opens the first removal of the same kind
    delDialog: (key: string) => { const all = [...document.querySelectorAll<HTMLElement>('.view.on [data-del]')]; (all.find((e) => e.dataset.del === key) ?? all.find((e) => e.dataset.del!.split(':')[0] === key.split(':')[0]))?.click(); },
    toastAct: now((msg: string, id: string) => toastAct(msg, id)),
    // __liveTick(true) lands a changed snapshot, __liveTick(false) re-applies the same answer
    __liveTick: (changed: boolean) => forceTick(!!changed),
    // the mockup's __mock.bench(frames): draw times of the fleet map zooming from the fleet into its largest group
    __mock: { bench: (frames?: number) => areaHooks.bench?.(frames) ?? null },
    // the page post-processors the long-values pass re-runs after it swaps every name for a long one
    titleTruncated: () => titleTruncated(),
    markScrollers: () => markScrollers(),
    // Delivery's model as the map last drew it, in the mockup's shape: orgLadder() the environments and ladders, lmModel() with the changes
    orgLadder: () => { const m = lastModel(); return m && { kind: m.flat ? 'flat' : 'ladder', rungs: m.rungs, ladders: m.ladders, temp: m.temp }; },
    // the platform map Your platform and the create flow read (environments, ladders and their gates, availability)
    platformMap: () => readMap(),
    lmModel: () => { const m = lastModel(); return m && { M: m, L: { kind: m.flat ? 'flat' : 'ladder', rungs: m.rungs, ladders: m.ladders, temp: m.temp }, flat: m.flat, envs: m.rungs, toks: m.toks }; },
  });
}
