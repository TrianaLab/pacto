// H6 (R4-39, RC63): each action and instruction renders once per page from one place. Ask an agent is a control only in
// the page header (AgentPrompt, with agentEntry keeping one per screen) and in ApAll under the same rule; no fold, button or
// summary of any other component says it, so a page never shows it twice (the bottom fold read 'Ask an agent' too).
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
const all = files(SRC).map((f) => [relative(SRC, f), readFileSync(f, 'utf8')] as const);

describe('one agent entry per page (H6, RC63)', () => {
  it('no control but AgentPrompt and ApAll is labelled Ask an agent', () => {
    const bad = all.filter(([f]) => !/\/(AgentPrompt|ApAll)\.svelte$/.test(f)).flatMap(([f, s]) => [...s.matchAll(/<(summary|button|a)\b[^>]*>\s*Ask an agent/g)].map((m) => `${f}: <${m[1]}>`));
    expect(bad).toEqual([]);
  });
  it('the shell draws no agent entry of its own below the page (RenderView, Frame)', () => {
    for (const f of ['app/RenderView.svelte', 'app/Frame.svelte', 'app/Root.svelte']) expect(all.find(([x]) => x === f)?.[1] ?? '', f).not.toMatch(/<AgentPrompt\b/);
  });
  it('the terminal fold names what it holds, never the header control', () => {
    expect(all.find(([x]) => x === 'app/kit/Cli.svelte')![1]).toMatch(/>Run it from a terminal</);
  });
});

// H11 (R4-32, RC26): each level has one home other places link to: the producers are drawn only on Build > The catalog
it('the producers have one home', () => {
  const hosts = all.filter(([, s]) => /Producers\.svelte/.test(s)).map(([f]) => f);
  expect(hosts).toEqual(['app/views/arrives/BuildCatalog.svelte']);
});

// R4-40: a separator is never part of a link, so no underline runs under a dot ('· back to your team')
it('no link text starts or ends with a separator', () => {
  const bad = all.flatMap(([f, s]) => [...s.matchAll(/<a\b[^>]*>\s*[·|]|[·|]\s*<\/a>/g)].map((m) => `${f}: ${m[0].slice(-30)}`));
  expect(bad).toEqual([]);
});
