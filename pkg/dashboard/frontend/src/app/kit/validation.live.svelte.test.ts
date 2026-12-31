// P5 (R4-13, RC05): one validation result per form, read from the live input. For every form that says its result through
// kit/validation.ts (use:form): its text fields feed the result as they are typed (bind:value or oninput, never a change
// event alone), the message shows once, at its field, the enabled state follows the typed value with no blur, and a click
// that lands while an action is busy for a moment still acts (first click acts).
import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import { form, validation, CHECKING } from './validation.ts';
import Act from './Act.svelte';
import { openTags } from '../arch.testkit.ts';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? files(p) : n.endsWith('.svelte') ? [p] : []; });
afterEach(() => { document.body.innerHTML = ''; });

describe('P5: every validated form reads the live input', () => {
  const forms = files(APP).filter((f) => /use:form=/.test(readFileSync(f, 'utf8')));
  it('finds the validated forms', () => expect(forms.length).toBeGreaterThan(3));
  it.each(forms.map((f) => relative(APP, f)))('%s: no text field feeds the result through a change event alone', (rel) => {
    const src = readFileSync(join(APP, rel), 'utf8');
    // every text-like <input>/<textarea> inside the file: bound, read as typed, or explicitly not part of the result
    const bad = openTags(src, 'input|textarea')
      .filter((t) => !/type="(checkbox|radio|hidden|file|submit|button)"/.test(t))
      // a data-f field is read by its form's container on every input event (ViewConnect: oninput on the form)
      .filter((t) => !/bind:value|oninput|\bdisabled\b|readonly/.test(t) && !(/data-f=/.test(t) && /oninput=\{\(e\) => \{ const el = e\.target/.test(src)));
    expect(bad, 'read the field as it is typed (bind:value or oninput)').toEqual([]);
  });

  it('integrity: a field whose handler holds => before its bind:value is read whole', () => {
    const t = openTags(`<textarea data-field="reason" onblur={() => afterPress(() => (left = true))} bind:value={why}></textarea><input value="a>b" oninput={(e) => { x = e.currentTarget.value; }} />`, 'input|textarea');
    expect(t).toHaveLength(2);
    expect(t[0]).toMatch(/bind:value=\{why\}>$/);
    expect(t[1]).toMatch(/oninput/);
  });

  it('a message shows once, at its field: the action points at it instead of repeating it', () => {
    document.body.innerHTML = '<div id="f"><input data-field="name"><p class="ferr" id="name-e">Give it a name.</p><button type="submit">Go</button></div>';
    const node = document.getElementById('f')!;
    const a = form(node, validation([['name', true, 'Give it a name.']]));
    expect(node.textContent!.match(/Give it a name\./g)).toHaveLength(1);
    expect(node.querySelector('button')!.getAttribute('aria-describedby')).toBe('name-e');
    expect(node.querySelector('button')!.disabled).toBe(true);
    a.update(validation([['name', false, '']]));
    expect(node.querySelector('button')!.disabled, 'enabled as the typed value holds, with no blur').toBe(false);
    a.destroy();
  });

  it('a form whose field check is still running says its controls are busy, and stops saying it once the check answers', () => {
    document.body.innerHTML = '<div id="f"><input data-field="name"><button type="submit">Go</button></div>';
    const node = document.getElementById('f')!, b = node.querySelector('button')!;
    const a = form(node, validation([['', true, CHECKING]]));
    expect(b.getAttribute('aria-busy'), 'a check on its way is a busy control, never only a refused one').toBe('true');
    a.update(validation([['name', true, 'Give it a name.']]));
    expect(b.hasAttribute('aria-busy'), 'a refusal is no wait').toBe(false);
    a.destroy();
  });

  it('a click that lands while the action is busy for a moment acts once it is free', async () => {
    let n = 0;
    const t = document.body.appendChild(document.createElement('div'));
    const props = $state({ action: 'local' as const, busy: true, onclick: () => n++, children: createRawSnippet(() => ({ render: () => '<span>Review</span>' })) });
    const c = mount(Act, { target: t, props });
    flushSync();
    t.querySelector('button')!.click();
    expect(n, 'nothing runs while busy').toBe(0);
    // the kept click runs a task after the flush that freed it (9d9e6fe709, Act.kept.svelte.test.ts)
    const task = () => new Promise((r) => setTimeout(r, 0));
    props.busy = false; flushSync(); await task();
    expect(n, 'the kept click runs once').toBe(1);
    props.busy = true; flushSync(); props.busy = false; flushSync(); await task();
    expect(n, 'and only once').toBe(1);
    unmount(c);
  });
});
