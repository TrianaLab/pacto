// Home's preview to-do (#452 Lane M item 12): a ready preview asks its requester to try it, then publish or discard it;
// under an hour left it reminds them it ends; it opens the canvas in Preview.
import { asRows } from './facts.testkit.ts';
import { describe, it, expect } from 'vitest';
import { attentionOf as attentionOfServed, canvasHref, newTodoNote, keepKnown } from './attention.svelte.ts';
import { servedAll, type AttRead } from '../../test-served.ts';
// the model is handed the rows the server serves for what it read (src/test-served.ts)
const attentionOf = (i: AttRead) => attentionOfServed(servedAll(i));
import { previewItem, previewRow } from './previewTodo.ts';
// the rows the To do lists and counts (the served todo.* facts count the same rows on the server: pkg/facts todoAll)
const total = (A: { viewOnly?: boolean; known: { decide: boolean; fix: boolean }; items: { newer?: string }[] } | null | undefined): number | null => (!A ? null : A.viewOnly ? 0 : A.known.decide && A.known.fix ? A.items.filter((x) => !x.newer).length : null);

const base = { agent: false, label: 'the payments team', findings: [], waits: [], decisions: [], drafts: [], ciGap: null };

describe('preview to-do', () => {
  it('says what a new preview to-do is when it joins the count, once, and never on the first read (cold test 2, M13)', () => {
    const it0 = previewItem({ name: 'preview-ab12', service: 'payments', from: 'staging', ready: true, ttlLeft: 7200 })!;
    expect(newTodoNote(null, [it0]), 'the first read announces nothing').toBe('');
    expect(newTodoNote([], [it0])).toBe('New to-do on Home: Your temporary environment is ready: try it, then publish or discard');
    expect(newTodoNote([it0], [it0]), 'once').toBe('');
    // cold test 5, C7: a read that missed it once makes it look new on the next; one already seen in this browser (on an
    // earlier page load) is never announced again
    expect(newTodoNote([], [it0], new Set([it0.key])), 'seen before: never again').toBe('');
  });
  it('keeps the preview to-dos when the Review read misses, so the count never flips (cold test 5, C7)', () => {
    const it0 = previewItem({ name: 'preview-ab12', service: 'payments', from: 'staging', ready: true, ttlLeft: 7200 })!;
    const prev = servedAll({ ...base, review: { state: 'known' as const, previews: [it0] } });
    // the read that missed served no Review rows either (null), so the last poll's stay with its previews
    const missed = servedAll({ ...base, review: { state: 'unknown' } });
    expect(total(attentionOf(keepKnown(prev, { ...missed, served: { ...missed.served, review: null } })))).toBe(1);
    expect(total(attentionOf(keepKnown(prev, servedAll({ ...base, review: { state: 'known', previews: [] } })))), 'an answered read moves it').toBe(0);
  });
  it('a Review Pacto cannot tell is unknown, never no preview', () => {
    const A = attentionOf(servedAll({ ...base, review: { state: 'unknown' } }));
    expect(A?.known.review).toBe(false);
    expect(A?.review).toEqual([]);
  });
  it('asks the requester of a ready preview to try it, with the way back to the service builder', () => {
    const it0 = previewItem({ name: 'preview-ab12', service: 'payments', from: 'staging', ready: true, ttlLeft: 7200 });
    expect(it0).toMatchObject({ key: 'preview:preview-ab12', group: 'review', title: 'Your temporary environment is ready: try it, then publish or discard', href: '#/services/payments?edit=1&env=staging&preview=preview-ab12' });
    const A = attentionOf({ ...base, review: { state: 'known', previews: [it0!] } });
    expect(A?.review.map((x) => x.key)).toEqual(['preview:preview-ab12']);
  });
  it('reminds them once less than an hour is left, and words every served row, its seconds left unknown included', () => {
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: false, ttlLeft: 1500 })).toMatchObject({ title: 'Your temporary environment preview-ab12 ends soon', why: expect.stringContaining('25 minutes'), href: '#/build/service?preview=preview-ab12' });
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: true, ttlLeft: 20 })?.why).toContain('1 minute');
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: true, ttlLeft: 20 })?.why).not.toMatch(/promoter/i);
    // which previews ask is the server's (pkg/facts previewRows): a served row is never dropped, and seconds left the row
    // does not write are never a time (RC60: unknown read as 0 said expired now)
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: false, ttlLeft: undefined })).toMatchObject({ title: 'Your temporary environment preview-ab12 ends soon', why: 'It ends soon: publish or discard it before Pacto removes it' });
    expect(previewRow(asRows('preview:preview-ab12 false ? payments prod')[0])?.why, 'a row with no seconds left').not.toMatch(/\d/);
    expect(canvasHref('preview-a b')).toBe('#/build/service?preview=preview-a+b');
    // the link names the service, so reopening it lands on that service even after the preview ended (r5 B3)
    expect(canvasHref('preview-ab12', 'pay ments', 'prod')).toBe('#/services/pay%20ments?edit=1&env=prod&preview=preview-ab12');
  });
  it('words each preview row of the served Review (pkg/facts todo.review), and nothing else', () => {
    expect(previewRow(asRows('preview:preview-ab12 true 900 payments prod')[0])).toMatchObject({ key: 'preview:preview-ab12', title: 'Your temporary environment is ready: try it, then publish or discard', href: '#/services/payments?edit=1&env=prod&preview=preview-ab12' });
    expect(previewRow(asRows('preview:preview-ab12 false 1500  ')[0])).toMatchObject({ title: 'Your temporary environment preview-ab12 ends soon', href: '#/build/service?preview=preview-ab12' });
    expect(previewRow(asRows('ladder:sha256:a')[0])).toBeNull();
    expect(previewRow(asRows('review:ci')[0])).toBeNull();
  });
});
