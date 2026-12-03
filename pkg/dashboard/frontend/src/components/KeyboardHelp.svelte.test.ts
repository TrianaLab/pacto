/**
 * The keyboard shortcuts dialog ("?"): modal, named by its heading, focus on Close when
 * it opens and back on the opener when it closes.
 */
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

import KeyboardHelp from './KeyboardHelp.svelte';

let target: HTMLElement;
let component: ReturnType<typeof mount> | null = null;
afterEach(() => {
  if (component) unmount(component);
  component = null;
  document.body.innerHTML = '';
});

describe('KeyboardHelp', () => {
  it('lists the shortcuts, takes focus and gives it back', () => {
    const opener = document.createElement('button');
    document.body.appendChild(opener);
    opener.focus();
    target = document.createElement('div');
    document.body.appendChild(target);
    const props = $state({ open: false, onClose: () => { props.open = false; } });
    component = mount(KeyboardHelp, { target, props });
    flushSync();
    const dialog = target.querySelector('dialog') as HTMLDialogElement;
    expect(dialog.open).toBe(false);
    props.open = true; flushSync();
    expect(dialog.open).toBe(true);
    expect(document.getElementById(dialog.getAttribute('aria-labelledby')!)?.textContent).toBe('Keyboard shortcuts');
    const keys = Array.from(dialog.querySelectorAll('dt')).map((d) => d.textContent);
    expect(keys).toEqual(expect.arrayContaining(['?', 'g then m', 'g then o', '[', 'Esc']));
    expect(keys.some((k) => /K, or \//.test(k ?? ''))).toBe(true);
    expect(document.activeElement?.textContent).toBe('Close');
    (document.activeElement as HTMLButtonElement).click(); flushSync();
    expect(dialog.open).toBe(false);
    expect(document.activeElement).toBe(opener);
  });

  it('links the glossary', () => {
    target = document.createElement('div');
    document.body.appendChild(target);
    component = mount(KeyboardHelp, { target, props: { open: true } });
    flushSync();
    expect(target.querySelector('a[href="#/glossary"]')).not.toBeNull();
  });
});
