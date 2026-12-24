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
    expect(nameWhy('a'.repeat(90))).toBe('Use at most 63 characters: this one has 90.');
    expect(nameWhy('a'.repeat(64)), 'R10-15: 64 characters reads the length rule').toBe('Use at most 63 characters: this one has 64.');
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

// Round 2 V04: exact names, real dates, messages at the right moment, a suggestion that typing never appends to
import { taken, takenWhy, dateWhy, shown, valueOr } from './validation.ts';
import { it as it2, expect as ex2 } from 'vitest';
it2('V04: the shared rules match exactly, read real dates and wait for the person to finish typing', () => {
  ex2(taken('staging2', ['staging', 'prod'])).toBe(false);
  ex2(takenWhy('Staging', ['staging'], 'environment name')).toBe('Staging is taken: choose another environment name.');
  ex2(dateWhy('next week')).toContain('YYYY-MM-DD');
  ex2(dateWhy('2027-02-30')).toContain('no date');
  ex2(dateWhy('2026-01-01', { future: true, today: '2026-12-22' })).toBe('Choose a date after today.');
  ex2(dateWhy('2027-01-31', { future: true, today: '2026-12-22' })).toBe('');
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

import { stillFailing } from './validation.ts';
describe('stillFailing (R11-30, RC05)', () => {
  it('keeps only the messages the live input still fails, plus the kept keys', () => {
    expect(stillFailing({ reason: 'Say why.', undoes: 'Nothing to undo.' }, { stage: 'Pick a Stage.' }, ['undoes'])).toEqual({ undoes: 'Nothing to undo.' });
    expect(stillFailing({ reason: 'Say why.' }, { reason: 'Say why in a few words.' })).toEqual({ reason: 'Say why in a few words.' });
    expect(stillFailing({}, { reason: 'Say why.' }), 'nothing tried yet shows nothing').toEqual({});
  });
});
