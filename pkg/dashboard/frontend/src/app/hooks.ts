// The globals the mockup's detector suite (e2e-mockup/) calls, and nothing else: the only module that writes to window.
// openCode, delDialog and the area overlays arrive with their areas (M4-M10); an area registers its own here.
import { openSearch, openDialog, pathOf } from './ui.svelte.ts';
import { agtFor, pageSpec, promptOf } from './kit/prompts.ts';
import { toastAct } from './kit/acting.ts';
import { forceTick } from './data/live.svelte.ts';

export function installHooks() {
  Object.assign(window, {
    openSearch,
    showHelp: () => openDialog({ kind: 'help' }),
    openConnect: () => openDialog({ kind: 'connect' }),
    openAgents: () => openDialog({ kind: 'agents', tools: agtFor(pathOf().split('/').filter(Boolean)), page: promptOf(pageSpec()) }),
    // the page's Code view, when the page has one (its header's Code button)
    openCode: () => document.querySelector<HTMLElement>('.view.on .code-btn')?.click(),
    toastAct: (msg: string, id: string) => toastAct(msg, id),
    // __liveTick(true) lands a changed snapshot, __liveTick(false) re-applies the same answer
    __liveTick: (changed: boolean) => forceTick(!!changed),
  });
}
