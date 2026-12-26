// Home's preview to-do (#452 Lane M item 12): a ready preview asks its requester to try it, then publish or discard it;
// under an hour left it reminds them it ends; it opens the canvas in Preview.
import { describe, it, expect, vi } from 'vitest';
import { attentionOf, canvasHref, newTodoNote, keepKnown } from './attention.svelte.ts';
import { previewItem, previewsOf, previewTodos } from './previewTodo.ts';
import { api } from '../../lib/api.ts';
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
  it('keeps the preview to-dos when the delivery read misses, so the count never flips (cold test 5, C7)', () => {
    const it0 = previewItem({ name: 'preview-ab12', service: 'payments', from: 'staging', ready: true, ttlLeft: 7200 })!;
    const prev = { ...base, previews: [it0], known: { decide: true, fix: true } };
    expect(total(attentionOf(keepKnown(prev, { ...base, previews: [], known: { decide: false, fix: true } })))).toBe(1);
    expect(total(attentionOf(keepKnown(prev, { ...base, previews: [], known: { decide: true, fix: true } }))), 'an answered read moves it').toBe(0);
  });
  it('asks the requester of a ready preview to try it, with the way back to the service builder', () => {
    const it0 = previewItem({ name: 'preview-ab12', service: 'payments', from: 'staging', ready: true, ttlLeft: 7200 });
    expect(it0).toMatchObject({ key: 'preview:preview-ab12', group: 'review', title: 'Your temporary environment is ready: try it, then publish or discard', href: '#/services/payments?edit=1&env=staging&preview=preview-ab12' });
    const A = attentionOf({ ...base, previews: [it0!] });
    expect(A?.review.map((x) => x.key)).toEqual(['preview:preview-ab12']);
  });
  it('reminds them once less than an hour is left, and asks nothing of a preview still starting', () => {
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: false, ttlLeft: 1500 })).toMatchObject({ title: 'Your temporary environment preview-ab12 ends soon', why: expect.stringContaining('25 minutes'), href: '#/build/service?preview=preview-ab12' });
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: true, ttlLeft: 20 })?.why).toContain('1 minute');
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: true, ttlLeft: 20 })?.why).not.toMatch(/promoter/i);
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: false, ttlLeft: 7200 })).toBeNull();
    expect(previewItem({ name: 'preview-ab12', service: '', from: '', ready: false, ttlLeft: 0 })).toBeNull();
    expect(canvasHref('preview-a b')).toBe('#/build/service?preview=preview-a+b');
    // the link names the service, so reopening it lands on that service even after the preview ended (r5 B3)
    expect(canvasHref('preview-ab12', 'pay ments', 'prod')).toBe('#/services/pay%20ments?edit=1&env=prod&preview=preview-ab12');
  });
  it('reads the state of the previews the person owns only, once each', async () => {
    const spy = vi.spyOn(api, 'blockPreviewState').mockImplementation(async (env: string) => {
      if (env === 'preview-gone') throw new Error('404');
      return { environment: env, owner: 'alice', ready: true, ttlLeft: 900, boxes: [{ kind: 'service', service: 'payments' }], connections: [], from: 'prod' } as never;
    });
    const got = await previewsOf([{ name: 'preview-ab12', owner: 'alice' }, { name: 'preview-ab12', owner: 'alice' }, { name: 'preview-cd', owner: 'bob' }, { name: 'pr-9', owner: 'alice' }, { name: 'preview-gone', owner: 'alice', from: 'x' }], 'alice');
    expect(got).toEqual([{ name: 'preview-ab12', service: 'payments', from: 'prod', ready: true, ttlLeft: 900 }]);
    expect(spy).toHaveBeenCalledTimes(2);
    expect(await previewsOf([{ name: 'preview-ab12', owner: '' }], '')).toEqual([]);
    expect((await previewTodos([{ name: 'preview-ab12', owner: 'alice' }], 'alice')).map((x) => x.title)).toEqual(['Your temporary environment is ready: try it, then publish or discard']);
    spy.mockRestore();
  });
});
