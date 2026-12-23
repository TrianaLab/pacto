import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { resetPending } from './write.ts';
import { api } from '../../lib/api.ts';
import { createBlockFlow } from './blockFlow.svelte.ts';
import { freshSignIn, publishSigned } from './freshSignIn.ts';

type W = { __pactoSignIn?: unknown };
// the demo's host sign-in: every pacto:signin a publish raises is answered with ok
function host(ok: boolean) {
  (window as W).__pactoSignIn = () => {};
  const asked: unknown[] = [];
  const f = (e: Event) => { const d = (e as CustomEvent<{ fresh: boolean; done: (ok: boolean) => void }>).detail; asked.push(d.fresh); d.done(ok); };
  window.addEventListener('pacto:signin', f);
  return { asked, off: () => window.removeEventListener('pacto:signin', f) };
}

describe('every publish asks for a fresh sign-in (M10)', () => {
  beforeEach(() => { localStorage.removeItem('pacto.pending'); resetPending(); sessionStorage.clear(); delete (window as W).__pactoSignIn; });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('a block publish sends nothing until the person signs in again, and nothing at all when they cancel', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', name: 'db', intentDigest: 'sha256:a' } as never);
    const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'db:1', draft: true } as never);
    const f = createBlockFlow(() => [{ kind: 'offering', name: 'db' }] as never);
    await f.preview();
    let h = host(false);
    expect(await f.publish()).toBe(false);
    expect(h.asked).toEqual([true]);
    expect(pub, 'a cancelled sign-in publishes nothing').not.toHaveBeenCalled();
    expect(f.busy || !f.ready, 'Publish stays offered').toBe(false);
    h.off(); h = host(true);
    expect(await f.publish()).toBe(true);
    expect(pub).toHaveBeenCalledTimes(1);
    h.off();
  });

  it('the sign-in says why it is asked: a removal signs this removal, any other publish this revision (cold test 5 C10)', async () => {
    (window as W).__pactoSignIn = () => {};
    const why: string[] = [];
    const f0 = (e: Event) => { const d = (e as CustomEvent<{ why: string; done: (ok: boolean) => void }>).detail; why.push(d.why); d.done(false); };
    window.addEventListener('pacto:signin', f0);
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', name: 'db', intentDigest: 'sha256:a' } as never);
    const del = createBlockFlow(() => [{ kind: 'offering', name: 'db', action: 'delete' }] as never);
    await del.preview(); await del.publish();
    const add = createBlockFlow(() => [{ kind: 'offering', name: 'db' }] as never);
    await add.preview(); await add.publish();
    await freshSignIn([]);
    expect(why).toEqual(['this removal', 'this revision', 'this change']);
    window.removeEventListener('pacto:signin', f0);
  });

  it('the step a deletion publishes right after it asks nothing again', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', name: 'db', intentDigest: 'sha256:a' } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'db:1', draft: true } as never);
    const f = createBlockFlow(() => [{ kind: 'offering', name: 'db' }] as never);
    await f.preview();
    const h = host(false);
    expect(await f.publish(true)).toBe(true);
    expect(h.asked).toEqual([]);
    h.off();
  });

  it('a host with a signing login leaves for each plan not signed yet, then publishes on the way back', async () => {
    const assign = vi.fn();
    vi.stubGlobal('location', { assign, hash: '#/build', pathname: '/' });
    const plans = [{ intentDigest: 'sha256:a', signTicket: 't1' }, { intentDigest: 'sha256:b', signTicket: 't2' }];
    const run = vi.fn(async () => 'done');
    expect(await publishSigned(plans, run)).toBeNull();
    expect(assign).toHaveBeenLastCalledWith('/auth/sign?ticket=t1&return=%2F%23%2Fbuild');
    expect(await publishSigned(plans, run)).toBeNull();
    expect(assign).toHaveBeenLastCalledWith('/auth/sign?ticket=t2&return=%2F%23%2Fbuild');
    expect(run).not.toHaveBeenCalled();
    expect(await publishSigned(plans, run)).toBe('done');
    expect(sessionStorage.length, 'each signing login is used once').toBe(0);
  });

  it('a dashboard with no sign-in of its own (a local one) publishes at once', async () => {
    expect(await freshSignIn([{ intentDigest: 'sha256:a' }])).toBe(true);
  });

  // one place for the rule: every file that calls a publish endpoint asks through freshSignIn.ts (or signedWrite.ts,
  // which leaves for it and resumes); the exceptions publish the second half of an action that already asked
  it('every publish call site routes through the fresh sign-in', () => {
    const files = import.meta.glob('../../**/*.{ts,svelte}', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
    // every write goes through data/write.ts (M1): a call site names the operation to write() or send()
    const CALL = /(?:api\.|(?:write|send)\(')(blockPublish|blockPublishSet|blockDraftPublish|fleetAcceptExecute|fleetCreateServiceAccept)\b|mode: 'sign'/;
    const AFTER_ASKED: Record<string, string> = {
      './blockSet.ts': 'only blockFlow.publish loads it, after it asked',
      '../views/arrives/MapReview.svelte': 'the placements a Review and publish removes right after it published',
      '../../story/frames.ts': 'the story brings the engine to a frame, as the reader would have published it',
    };
    const bare = Object.entries(files).filter(([p, src]) => !/\.test\.ts$|lib\/(api|generated)/.test(p) && CALL.test(src) && !/freshSignIn|signedWrite/.test(src) && !AFTER_ASKED[p]);
    expect(bare.map(([p]) => p)).toEqual([]);
    expect(Object.keys(AFTER_ASKED).filter((p) => !CALL.test(files[p] ?? '')), 'every exception still publishes').toEqual([]);
  });
});
