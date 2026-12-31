import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount } from 'svelte';
import { validation, shellArg } from './validation.ts';
import Identifier from './Identifier.svelte';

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
  it('quotes a shell word that a shell would split', () => {
    expect(shellArg('payments-eu-2')).toBe('payments-eu-2');
    expect(shellArg('Payments EU 2')).toBe(`'Payments EU 2'`);
    expect(shellArg(`it's`)).toBe(`'it'\\''s'`);
  });
  it('Copy is disabled with its reason beside it while the input does not hold', () => {
    app = mount(Identifier, { target: document.body, props: { full: 'helm install x', why: 'give the cluster a name' } });
    const b = document.querySelector<HTMLButtonElement>('[data-copy]')!;
    expect(b.disabled).toBe(true);
    expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toBe('give the cluster a name');
  });
});

// Round 2 V04: exact names, real dates, messages at the right moment, a suggestion that typing never appends to
import { shown, valueOr } from './validation.ts';
import { it as it2, expect as ex2 } from 'vitest';
it2('V04: messages wait for the person to finish typing, and a suggestion is never appended to', () => {
  ex2(shown('No team is called bil.', {})).toBe('');
  ex2(shown('No team is called bil.', { touched: true })).toBe('No team is called bil.');
  ex2(valueOr('', 'eu-staging')).toBe('eu-staging');
  ex2(valueOr('payments-asia-1', 'eu-staging')).toBe('payments-asia-1');
});

// R10-15 (RC05): a field's message sits under its field across the form's row: a grid form never gives the message a column
// of its own that halves the field (the Freeze Reason shrank from 526 to 257 px on error)
import { readFileSync as readCss } from 'node:fs';
import { join as joinCss } from 'node:path';
it('a form field message spans its row, so the field keeps its width on error', () => {
  expect(readCss(joinCss(__dirname, '../styles/kit.css'), 'utf8')).toMatch(/\.form > \.ferr \{ grid-column: 1 \/ -1; \}/);
});
