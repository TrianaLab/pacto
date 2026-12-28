import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Fig from './Fig.svelte';
import { glossaryEntry } from './kit.ts';

// W29 RC42: a figure's answer states the figure, never a bare "Yes."; one glossary record names each setting and action
describe('W29: figures and glossary', () => {
  it('drops a leading Yes or No from an answer', () => {
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(Fig, { target: t, props: { question: 'Does it fit?', answer: 'Yes. 3 services fit.', key: false } });
    flushSync();
    expect(t.querySelector('.fa')?.textContent).toBe('3 services fit.');
    unmount(c); t.remove();
  });
  // R7-36: a bare "Yes." draws no answer, and a separator an empty part left is cut wherever the figure draws text
  it.each([['Yes.', null], ['consumers unknown · ', 'consumers unknown'], [' · 3 services', '3 services'], ['a ·  · b', 'a · b']])('%j reads %j', (answer, want) => {
    const t = document.body.appendChild(document.createElement('div'));
    const c = mount(Fig, { target: t, props: { question: 'Q', answer, foot: answer, key: false } });
    flushSync();
    expect(t.querySelector('.fa')?.textContent ?? null).toBe(want);
    if (want) expect(t.querySelector('.ffoot')?.textContent).toBe(want);
    unmount(c); t.remove();
  });
  it.each([['break glass', 'Emergency access'], ['detach', 'Remove connection'], ['apiserver', 'Cluster API'], ['autonomous', 'Who approves']])('%s reads %s', (w, t) => expect(glossaryEntry(w)?.t).toBe(t));
});
