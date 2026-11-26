/**
 * In-context glossary (D9): the first Term of a word on a page opens its definition;
 * later ones stay plain. The glossary holds the comprehension-audit words and the five
 * status parts, never the word "rung".
 */
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import { GLOSSARY } from '../lib/glossary';

import Term from './Term.svelte';

const mounted: ReturnType<typeof mount>[] = [];
afterEach(() => {
  mounted.splice(0).forEach((c) => unmount(c));
  document.body.innerHTML = '';
  window.dispatchEvent(new HashChangeEvent('hashchange'));
});
function render(id: string) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  mounted.push(mount(Term, { target, props: { id, children: createRawSnippet(() => ({ render: () => '<span>Stages</span>' })) } }));
  flushSync();
  return target;
}

describe('Term', () => {
  it('explains the first use on a page and leaves the next plain', () => {
    const first = render('stage');
    const btn = first.querySelector('dfn button') as HTMLButtonElement;
    expect(btn.textContent).toBe('Stages');
    const pop = document.getElementById(btn.getAttribute('popovertarget')!)!;
    expect(pop.textContent).toContain('One environment of one service');
    expect(pop.querySelector('a')?.getAttribute('href')).toBe('#/glossary?term=stage');
    const second = render('stage');
    expect(second.querySelector('button')).toBeNull();
    expect(second.querySelector('dfn')?.getAttribute('title')).toContain('One environment of one service');
  });

  it('explains it again on the next page', () => {
    render('stage');
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    expect(render('stage').querySelector('dfn button')).not.toBeNull();
  });
});

describe('GLOSSARY', () => {
  it('holds the audit words and the five status parts, one sentence each, unique and linked', () => {
    expect(GLOSSARY.length).toBeGreaterThanOrEqual(26);
    expect(new Set(GLOSSARY.map((t) => t.id)).size).toBe(GLOSSARY.length);
    for (const id of ['contract-valid', 'runtime-conforms', 'dependencies-fit', 'health', 'ready-for-production']) {
      expect(GLOSSARY.some((t) => t.id === id), id).toBe(true);
    }
    for (const t of GLOSSARY) {
      expect(t.meaning, t.id).toMatch(/^[A-Z][^.]*\.$/);
      expect(t.docs, t.id).toMatch(/^https:\/\/pacto\.run\/latest\//);
      expect(`${t.term} ${t.meaning}`, t.id).not.toMatch(/\b(rungs?|impossible|proves)\b/i);
    }
  });
});
