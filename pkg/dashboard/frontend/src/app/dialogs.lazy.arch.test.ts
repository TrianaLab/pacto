// The dialogs load when they open, each through kit/Chunk (Frame's LAZY): the shell's first load (pkg/dashboard
// TestFirstLoadBudget) carries the one dialog host (Dialog.svelte) and no dialog's own code. PromptDialog stood imported by
// Frame and pushed the first load over its budget.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const SHELL = ['Frame.svelte', 'Root.svelte', 'main.ts'];
export const staticDialogs = (src: string) => [...src.matchAll(/^\s*import\s+(?!type\b)[^;]*?from\s+'([^']*\/\w+Dialog\.svelte)'/gm)].map((m) => m[1]).filter((p) => !/\/Dialog\.svelte$/.test(p));

it('the shell imports no dialog of its own statically: each loads through kit/Chunk when it opens', () => {
  expect(SHELL.flatMap((f) => staticDialogs(readFileSync(join(__dirname, f), 'utf8')).map((p) => `${f}: ${p}`))).toEqual([]);
});

it('the scan finds a static dialog import and passes the host, a type import and a lazy one', () => {
  const src = `  import PromptDialog from './PromptDialog.svelte';\n  import Dialog from './Dialog.svelte';\n  import type X from './CodeDialog.svelte';\n  const L = () => import('./HelpDialog.svelte');`;
  expect(staticDialogs(src)).toEqual(['./PromptDialog.svelte']);
});
