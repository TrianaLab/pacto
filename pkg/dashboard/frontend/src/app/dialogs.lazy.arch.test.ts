// The first load carries what the first paint draws: the frame, the router and the data layer the frame reads
// (pkg/dashboard TestFirstLoadBudget). Everything else loads beside it through a dynamic import (kit/Chunk for a part
// that draws): every dialog, every view (views/), the attention model and the page post-processors. PromptDialog
// stood imported by Frame and pushed the first load over its budget, with W2-W9 still to land.
// The rule: the shell (main.ts, Root.svelte, Frame.svelte) imports statically no dialog of its own (the one host
// Dialog.svelte aside), no view, no wizard or flow, and none of the modules listed in LAZY_ONLY below. Those reach the
// page only through import().
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const SHELL = ['main.ts', 'Root.svelte', 'Frame.svelte'];
// the modules the first paint does not need, which the shell loads beside the first load
const LAZY_ONLY = ['kit/post.ts', 'kit/selection.ts', 'kit/ovm.ts', 'kit/GlossTip.svelte', 'data/attention.svelte.ts', 'hooks.ts', 'data/api/home.ts', 'data/api/drafts.ts'];
const bad = (p: string) => (/\/\w+(Dialog|Wizard|Flow)\.svelte$/.test(p) && !/\/Dialog\.svelte$/.test(p)) || /(^|\/)views\//.test(p) || LAZY_ONLY.some((l) => p.endsWith('/' + l));
export const staticHeavy = (src: string) => [...src.matchAll(/^\s*import\s+(?!type\b)[^;'"]*?from\s+'([^']+)'/gm), ...src.matchAll(/^\s*import\s+'([^']+)'/gm)].map((m) => m[1]).filter(bad);

it('the shell imports no dialog, view, wizard or lazy-only module statically: each loads through import()', () => {
  expect(SHELL.flatMap((f) => staticHeavy(readFileSync(join(__dirname, f), 'utf8')).map((p) => `${f}: ${p}`))).toEqual([]);
});

it('the scan finds each kind of static import and passes the host, a type import and a dynamic one', () => {
  const src = [
    "  import PromptDialog from './PromptDialog.svelte';", "  import Dialog from './Dialog.svelte';", "  import type X from './CodeDialog.svelte';",
    "  const L = () => import('./HelpDialog.svelte');", "import { installPost } from './kit/post.ts';", "  import { badge } from './data/attention.svelte.ts';",
    "  import Home from './views/home/Home.svelte';", "  import NewWizard from './kit/NewWizard.svelte';", "import { nav } from './ui.svelte.ts';",
  ].join('\n');
  expect(staticHeavy(src)).toEqual(['./PromptDialog.svelte', './kit/post.ts', './data/attention.svelte.ts', './views/home/Home.svelte', './kit/NewWizard.svelte']);
});
