import { describe, expect, it, vi } from 'vitest';
import { ACTS, STORAGE_KEY, createStory, parseDeepLink, progress, resume, type StoryFrame, type StoryStorage } from './engine.ts';

// A frame table shaped like the real one (P6): the opening, eight story frames, frame 4 optional.
function table(): StoryFrame[] & { flags: Record<string, boolean>; skipped: string[] } {
  const flags: Record<string, boolean> = {};
  const skipped: string[] = [];
  const f = (id: string, act: StoryFrame['act'], pace: StoryFrame['pace'], optional = false): StoryFrame => ({
    id, act, pace, optional,
    done: () => flags[id] === true,
    skip: async () => { skipped.push(id); flags[id] = true; },
  });
  const frames = [
    f('open', 'open', 'button'),
    f('proposal', 'see', 'settle'),
    f('callers', 'see', 'hold'),
    f('refused', 'gate', 'hold'),
    f('why', 'gate', 'hold', true),
    f('published', 'gate', 'hold'),
    f('request', 'deliver', 'hold'),
    f('approve', 'deliver', 'hold'),
    f('explore', 'end', 'button'),
  ];
  return Object.assign(frames, { flags, skipped });
}

function memStorage(): StoryStorage & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v), removeItem: (k) => void data.delete(k) };
}

function clock(start = 1_000_000) {
  let t = start;
  return { now: () => t, advance: (ms: number) => { t += ms; } };
}

describe('story engine', () => {
  it('TestSettleAdvancesAfterQuiet', () => {
    const frames = table();
    const c = clock();
    const s = createStory({ frames, now: c.now, frame: 'proposal' });
    s.tick();
    expect(s.state.phase).toBe('acting');
    frames.flags.proposal = true;
    s.tick();
    expect(s.state).toMatchObject({ frame: 'proposal', phase: 'settling', detected: true });
    c.advance(1999);
    s.tick();
    expect(s.state.frame).toBe('proposal');
    c.advance(1);
    s.tick();
    expect(s.state).toMatchObject({ frame: 'callers', phase: 'acting', detected: false });
  });

  it('TestTypingDelaysSettle', () => {
    const frames = table();
    const c = clock();
    const s = createStory({ frames, now: c.now, frame: 'proposal' });
    frames.flags.proposal = true;
    s.tick();
    c.advance(1500);
    s.inputAt();
    c.advance(1500);
    s.tick();
    expect(s.state.frame).toBe('proposal');
    c.advance(500);
    s.tick();
    expect(s.state.frame).toBe('callers');
  });

  it('TestHoldNeverAutoAdvances', () => {
    const frames = table();
    const c = clock();
    const s = createStory({ frames, now: c.now, frame: 'callers' });
    frames.flags.callers = true;
    s.tick();
    expect(s.state).toMatchObject({ frame: 'callers', phase: 'holding', detected: true });
    for (let i = 0; i < 100; i++) { c.advance(60_000); s.tick(); }
    expect(s.state).toMatchObject({ frame: 'callers', phase: 'holding' });
    s.next();
    expect(s.state.frame).toBe('refused');
  });

  it('TestSkipPerformsThenHonoursPace', async () => {
    const frames = table();
    const c = clock();
    const s = createStory({ frames, now: c.now, frame: 'refused' });
    await s.skip();
    expect(frames.skipped).toEqual(['refused']);
    expect(s.state).toMatchObject({ frame: 'refused', phase: 'holding', detected: true });
    c.advance(10_000);
    s.tick();
    expect(s.state.frame).toBe('refused');

    const t = createStory({ frames, now: c.now, frame: 'proposal' });
    await t.skip();
    expect(t.state).toMatchObject({ frame: 'proposal', phase: 'settling' });
    c.advance(2000);
    t.tick();
    expect(t.state.frame).toBe('callers');

    const u = createStory({ frames, now: c.now, frame: 'open' });
    await u.skip();
    expect(u.state.frame).toBe('proposal');
    expect(frames.skipped).not.toContain('open');
  });

  it('TestNextDisabledUntilDetectedOnHold', () => {
    const frames = table();
    const s = createStory({ frames, frame: 'callers' });
    expect(s.canNext()).toBe(false);
    s.next();
    expect(s.state.frame).toBe('callers');
    frames.flags.callers = true;
    s.tick();
    expect(s.canNext()).toBe(true);
    expect(createStory({ frames, frame: 'open' }).canNext()).toBe(true);
  });

  it('TestBackReturnsToFrameStart', () => {
    const frames = table();
    const s = createStory({ frames, frame: 'callers' });
    frames.flags.callers = true;
    s.tick();
    s.next();
    s.back();
    expect(s.state).toMatchObject({ frame: 'callers', phase: 'acting', detected: false });
    const o = createStory({ frames, frame: 'open' });
    o.back();
    expect(o.state.frame).toBe('open');
  });

  it('TestShortDropsOptional', () => {
    const full = createStory({ frames: table() });
    expect(progress(full.state, full.frames).total).toBe(8);
    const s = createStory({ frames: table(), short: true, frame: 'published' });
    expect(s.frames.map((f) => f.id)).not.toContain('why');
    const p = progress(s.state, s.frames);
    expect(p.total).toBe(7);
    expect(p.acts.map((a) => [a.act, a.total, a.done, a.current])).toEqual([
      ['see', 2, 2, false], ['gate', 2, 1, true], ['deliver', 2, 0, false],
    ]);
    expect(ACTS).toEqual(['see', 'gate', 'deliver']);
    // a deep link to the dropped frame lands on the next frame the short story keeps
    expect(createStory({ frames: table(), short: true, frame: 'why' }).state.frame).toBe('published');
  });

  it('TestJumpToActFirstFrame', () => {
    const s = createStory({ frames: table(), frame: 'approve' });
    s.jumpToAct('gate');
    expect(s.state).toMatchObject({ frame: 'refused', phase: 'acting' });
    s.start();
    expect(s.state.frame).toBe('proposal');
  });

  it('TestDeepLinkUnknownFrameOpensOpening', () => {
    expect(parseDeepLink('?frame=callers&short=1')).toEqual({ frame: 'callers', short: true });
    expect(parseDeepLink('')).toEqual({ frame: null, short: false });
    expect(createStory({ frames: table(), frame: 'nope' }).state.frame).toBe('open');
    expect(createStory({ frames: table(), frame: null }).state.frame).toBe('open');
  });

  it('TestResumeRestoresFrameAndShort', () => {
    const storage = memStorage();
    const s = createStory({ frames: table(), short: true, storage, frame: 'request' });
    expect(resume(storage)).toEqual({ frame: 'request', short: true });
    s.next();
    expect(resume(storage)).toEqual({ frame: 'request', short: true }); // Next waits for the detection
    storage.setItem(STORAGE_KEY, JSON.stringify({ frame: 'approve', short: true }));
    expect(resume(storage)).toEqual({ frame: 'approve', short: true });
    storage.setItem(STORAGE_KEY, '{broken');
    expect(resume(storage)).toBeNull();
    storage.setItem(STORAGE_KEY, JSON.stringify({ frame: 3 }));
    expect(resume(storage)).toBeNull();
    expect(resume(memStorage())).toBeNull();
  });

  it('TestLeaveClearsStorage', () => {
    const storage = memStorage();
    const onChange = vi.fn();
    const s = createStory({ frames: table(), storage, frame: 'callers', onChange });
    expect(storage.data.has(STORAGE_KEY)).toBe(true);
    s.leave();
    expect(storage.data.has(STORAGE_KEY)).toBe(false);
    expect(s.state.phase).toBe('done');
    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ phase: 'done' }));
    s.tick();
    s.next();
    expect(s.state.phase).toBe('done');
  });

  it('next on the last frame ends the story', () => {
    const storage = memStorage();
    const s = createStory({ frames: table(), storage, frame: 'explore' });
    s.next();
    expect(s.state.phase).toBe('done');
    expect(storage.data.has(STORAGE_KEY)).toBe(false);
  });
});
