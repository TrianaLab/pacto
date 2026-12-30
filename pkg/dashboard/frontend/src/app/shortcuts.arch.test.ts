// #706: a single-letter shortcut never fires while the person types. Every comparison of a key event's key to a
// one-character literal (Space aside, the activation key of a focused control) sits in a function that asks the one rule
// (lib/live.svelte.ts shortcutAllowed) first, or in a condition that requires Cmd or Ctrl held (Cmd+K, Cmd+Z): a key with
// a modifier is never typed text. The rule itself is driven below: a key typed in a field, or within 1.5 s of one, and a
// key with a modifier held are no shortcut.
import { it, expect, afterEach } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { codeOf } from './ast.testkit.ts';
import { shortcutAllowed } from '../lib/live.svelte.ts';

const SRC = resolve(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const files = walk(SRC).filter((f) => /\.(ts|svelte)$/.test(f) && !/\.test\.|\.d\.ts$|\/generated\//.test(f));

const isFn = (n: ts.Node) => ts.isFunctionLike(n);
const modifierHeld = (n: ts.Node) => /\(\s*\w+\.metaKey\s*\|\|\s*\w+\.ctrlKey\s*\)/.test(n.getText());

it('every single-letter shortcut asks shortcutAllowed first', () => {
  const bad: string[] = [];
  for (const f of files) {
    const src = readFileSync(f, 'utf8');
    if (!/\.key\s*===?\s*'[^' ]'/.test(src)) continue;
    const sf = ts.createSourceFile(f, codeOf(f, src), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    const visit = (n: ts.Node): void => {
      if (ts.isBinaryExpression(n) && /^===?$/.test(n.operatorToken.getText()) && ts.isPropertyAccessExpression(n.left) && n.left.name.text === 'key'
        && ts.isStringLiteral(n.right) && n.right.text.length === 1 && n.right.text !== ' ') {
        let fn: ts.Node | undefined = n.parent, guarded = false;
        for (let p: ts.Node | undefined = n.parent; p && !isFn(p); p = p.parent) if ((ts.isIfStatement(p) || ts.isBinaryExpression(p)) && modifierHeld(ts.isIfStatement(p) ? p.expression : p)) guarded = true;
        while (fn && !isFn(fn)) fn = fn.parent;
        if (!guarded && !(fn && /\bshortcutAllowed\(/.test(fn.getText()))) bad.push(`${relative(SRC, f)}: ${n.getText()}`);
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  expect(bad).toEqual([]);
});

afterEach(() => { document.body.innerHTML = ''; });
const key = (k: string, init: KeyboardEventInit = {}, at: Element = document.body) => { const e = new KeyboardEvent('keydown', { key: k, bubbles: true, ...init }); at.dispatchEvent(e); return e; };

it('a key typed in a field, or right after, or with a modifier held, is no shortcut', async () => {
  const input = document.createElement('input'); document.body.append(input);
  input.focus();
  expect(shortcutAllowed(key('a', {}, input)), 'typed in a field').toBe(false);
  input.blur();
  expect(shortcutAllowed(key('a')), 'typed right after the field lost focus').toBe(false);
  const was = performance.now;
  performance.now = () => was.call(performance) + 2000;
  try {
    expect(shortcutAllowed(key('a')), 'long after the field').toBe(true);
    expect(shortcutAllowed(key('a', { metaKey: true })), 'with Cmd held').toBe(false);
    const d = document.createElement('div'); d.setAttribute('aria-modal', 'true'); document.body.append(d);
    expect(shortcutAllowed(key('a')), 'while a dialog is open').toBe(false);
  } finally { performance.now = was; }
});
