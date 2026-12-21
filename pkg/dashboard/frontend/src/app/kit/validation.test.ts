import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount } from 'svelte';
import { validation, nameWhy, shellArg, NAME_RULE } from './validation.ts';
import Copyable from './Copyable.svelte';

// U05 (RC05): one validation result drives the message, every dependent action and the Review
describe('validation', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  it('keeps the first failing rule per field and the first of all as why', () => {
    const v = validation([['name', true, 'a'], ['name', true, 'b'], ['host', false, 'c'], ['days', true, 'd']]);
    expect(v).toMatchObject({ ok: false, why: 'a', reasons: [{ field: 'name', why: 'a' }, { field: 'days', why: 'd' }] });
    expect(v.of('host')).toBe('');
    expect(validation([]).ok).toBe(true);
  });
  it('says every name rule in one wording, with the length when it is too long', () => {
    expect(nameWhy('Payments EU 2')).toBe(`${NAME_RULE}.`);
    expect(nameWhy('a'.repeat(90))).toBe(`${NAME_RULE}: this one has 90.`);
    expect(nameWhy('payments-eu-2')).toBe('');
    expect(nameWhy('  ', 'a cluster name')).toBe('Give it a cluster name.');
  });
  it('quotes a shell word that a shell would split', () => {
    expect(shellArg('payments-eu-2')).toBe('payments-eu-2');
    expect(shellArg('Payments EU 2')).toBe(`'Payments EU 2'`);
    expect(shellArg(`it's`)).toBe(`'it'\\''s'`);
  });
  it('Copy is disabled with its reason beside it while the input does not hold', () => {
    app = mount(Copyable, { target: document.body, props: { full: 'helm install x', why: nameWhy('Payments EU 2') } });
    const b = document.querySelector<HTMLButtonElement>('[data-copy]')!;
    expect(b.disabled).toBe(true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toBe(`${NAME_RULE}.`);
  });
});
