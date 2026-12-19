import { afterEach, describe, expect, it } from 'vitest';
import { storyKey } from './keys.ts';

const key = (k: string, mods: Partial<KeyboardEvent> = {}) => ({ key: k, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, ...mods });

afterEach(() => { document.body.innerHTML = ''; });

describe('story keys', () => {
  it('maps arrows and Escape, Next only when enabled', () => {
    expect(storyKey(key('ArrowRight'), document.body, true)).toBe('next');
    expect(storyKey(key('ArrowRight'), document.body, false)).toBeNull();
    expect(storyKey(key('ArrowLeft'), null, false)).toBe('back');
    expect(storyKey(key('Escape'), document.body, false)).toBe('leave');
    expect(storyKey(key('Enter'), document.body, true)).toBeNull();
    expect(storyKey(key('ArrowRight', { metaKey: true }), document.body, true)).toBeNull();
  });

  it('TestKeysIgnoredInInputsAndListboxes', () => {
    document.body.innerHTML = `
      <input id="i"><textarea id="t"></textarea><select id="s"></select>
      <div id="ce" contenteditable="true"><span id="inner">x</span></div>
      <ul role="listbox"><li id="opt" role="option" tabindex="0">a</li></ul>
      <div role="grid"><button id="cell">c</button></div>
      <div role="tree" id="tree"></div><div role="slider" id="slider"></div><div role="application" id="app"></div>
      <canvas id="c"></canvas><button id="b">ok</button>`;
    for (const id of ['i', 't', 's', 'ce', 'inner', 'opt', 'cell', 'tree', 'slider', 'app', 'c']) {
      const el = document.getElementById(id);
      expect(storyKey(key('ArrowLeft'), el, true), id).toBeNull();
      expect(storyKey(key('Escape'), el, true), id).toBeNull();
    }
    expect(storyKey(key('ArrowLeft'), document.getElementById('b'), true)).toBe('back');
  });

  it('TestEscapeIgnoredWhileModalOpen', () => {
    document.body.innerHTML = `<div role="dialog" aria-modal="true"><button id="b">x</button></div>`;
    expect(storyKey(key('Escape'), document.body, true)).toBeNull();
    expect(storyKey(key('ArrowRight'), document.body, true)).toBeNull();
  });

  it('TestKeysIgnoredWhileANativeDialogIsOpen', () => {
    // The confirmation and the problem drill are <dialog>s: Escape closes them, never the story.
    document.body.innerHTML = `<dialog open><button id="b">Approve</button></dialog>`;
    expect(storyKey(key('Escape'), document.getElementById('b'), true)).toBeNull();
    expect(storyKey(key('ArrowRight'), document.body, true)).toBeNull();
  });

  it('TestKeysIgnoredOnAnOpenMenu', () => {
    // The phone menu: its button says expanded and Escape closes it, never the story.
    document.body.innerHTML = `<button id="m" aria-expanded="true" aria-controls="d">Menu</button><div id="d"><a id="l" href="#">Home</a></div><button id="o">ok</button>`;
    expect(storyKey(key('Escape'), document.getElementById('m'), true)).toBeNull();
    expect(storyKey(key('Escape'), document.getElementById('l'), true)).toBeNull();
    expect(storyKey(key('Escape'), document.getElementById('o'), true)).toBe('leave');
  });

  it('TestKeysTheAppAlreadyHandledAreLeftAlone', () => {
    // A strip or a chart that moves on arrows prevents the default: the story stays put.
    expect(storyKey({ ...key('ArrowRight'), defaultPrevented: true }, document.body, true)).toBeNull();
  });
});
