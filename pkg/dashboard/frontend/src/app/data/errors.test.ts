import { describe, it, expect } from 'vitest';
import { ApiError } from '../../lib/api.ts';
import { refusalOf, whyText, personLine, failureOf, PAGE_TEXT, PAGE_CODE } from './errors.ts';

describe('refusalOf and whyText (frontend-16)', () => {
  it('reads an API refusal by its code, else its status', () => {
    expect(refusalOf(new ApiError(422, 'not allowed', 'NotAllowed'))).toEqual({ code: 'NotAllowed', message: 'not allowed' });
    expect(refusalOf(new ApiError(500, 'boom'))).toEqual({ code: '500', message: 'boom' });
    // a refused plan's UseNotAllowed keeps its next call, which the builder's Ask for access stores as a draft
    const e = Object.assign(new ApiError(422, 'obs-platform does not allow payments/web', 'UseNotAllowed'), { next: { draft: 'service/obs-platform', set: 'lgtm.ingest.allow+=payments/web' } });
    expect(refusalOf(e).next).toEqual({ draft: 'service/obs-platform', set: 'lgtm.ingest.allow+=payments/web' });
  });
  it('reads an unserved block route as the refusal the server answers, never words of its own (R15-fields)', () => {
    const served = 'this dashboard was started without a registry, so it plans and publishes no blocks: --registry <host/path>';
    expect(refusalOf(new ApiError(404, served, 'NoRegistry'))).toEqual({ code: 'NoRegistry', message: served });
    expect(refusalOf(new ApiError(404, 'no service payments-reconciler', 'NotFound')).code).toBe('NotFound');
  });
  it('reads a refusal object as it is, and anything else with no code, since none was served (R15-fields)', () => {
    expect(refusalOf({ code: 'PlanStale', message: 'replan' })).toEqual({ code: 'PlanStale', message: 'replan' });
    expect(refusalOf(new Error('network down'))).toEqual({ code: '', message: 'network down' });
    expect(refusalOf(undefined)).toEqual({ code: '', message: 'Pacto did not answer' });
    expect(refusalOf('x')).toEqual({ code: '', message: 'x' });
  });
  it('whyText is the message alone, a 404 included', () => {
    expect(whyText(new ApiError(404, 'no such draft'))).toBe('no such draft');
    expect(whyText(new Error(''))).toBe('Pacto did not answer');
    expect(whyText(null)).toBe('Pacto did not answer');
  });
});

describe('personLine (cold test 5, C13)', () => {
  it('words what only a person clears from the catalog, never by its code', () => {
    expect(personLine({ needsPerson: ['DestructiveNeedsPerson'], needsPersonWhy: 'it deletes a stateful offering, which only a person decides' })).toBe('Only a person approves this: it deletes a stateful offering, which only a person decides.');
    expect(personLine({ needsPerson: ['DestructiveNeedsPerson'] })).toBe('Only a person approves this.');
    expect(personLine({ needsPerson: [] })).toBe('');
    expect(personLine(null)).toBe('');
  });
});

// R9-06 (RC75): a browser's own error never reaches a refusal or a failed load: it reads as the one human sentence
describe('R9-06: a browser fault is never the refusal (RC75)', () => {
  const faults: unknown[] = [
    new DOMException("Failed to execute 'structuredClone' on 'Window': #<Object> could not be cloned.", 'DataCloneError'),
    (() => { try { structuredClone(new Proxy({}, {})); } catch (e) { return e; } return null; })(),
    new TypeError("Cannot read properties of undefined (reading 'name')"),
    new RangeError('Maximum call stack size exceeded'),
  ];
  it.each(faults.map((f, i) => [i, f]))('fault %i reads as the human sentence on every surface', (_i, f) => {
    expect(refusalOf(f)).toEqual({ code: PAGE_CODE, message: PAGE_TEXT });
    expect(whyText(f)).toBe(PAGE_TEXT);
    expect(failureOf(f)).toEqual({ kind: 'failed', text: PAGE_TEXT, act: 'Reload' });
    for (const s of [refusalOf(f).message, whyText(f), failureOf(f).text]) expect(s).not.toMatch(/structuredClone|could not be cloned|Cannot read|call stack/);
  });
  it('a dropped connection and a refused call keep their own words', () => {
    expect(refusalOf(new TypeError('Failed to fetch')).code).not.toBe(PAGE_CODE);
    expect(refusalOf(new ApiError(409, 'taken', 'Conflict')).message).toBe('taken');
  });
});
