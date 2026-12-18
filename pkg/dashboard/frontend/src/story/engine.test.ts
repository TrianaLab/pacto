import { describe, expect, it, vi } from 'vitest';
import { STORAGE_KEY, createStory, parseDeepLink, progress, resume, type StoryFrame, type StoryStorage } from './engine.ts';

// A frame table shaped like the real one (P6): the opening, eight story frames, all in one story.
function table(): StoryFrame[] & { flags: Record<string, boolean>; skipped: string[] } {
  const flags: Record<string, boolean> = {};
  const skipped: string[] = [];
  const f = (id: string, act: StoryFrame['act'], pace: StoryFrame['pace']): StoryFrame => ({
    id, act, pace,
    done: () => flags[id] === true,
    skip: async () => { skipped.push(id); flags[id] = true; },
  });
  const frames = [
    f('open', 'open', 'button'),
    f('proposal', 'fix', 'settle'),
    f('callers', 'fix', 'hold'),
    f('refused', 'prod', 'hold'),
    f('why', 'prod', 'hold'),
    f('published', 'prod', 'hold'),
    f('request', 'approve', 'hold'),
    f('approve', 'approve', 'hold'),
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

  it('a Skip that ends after the reader went on never detects the next frame', async () => {
    const frames = table();
    let finish = () => {};
    frames[2] = { ...frames[2], skip: () => new Promise<void>((r) => { finish = r; }) };
    const s = createStory({ frames, frame: 'callers' });
    const skipping = s.skip();
    frames.flags.callers = true;
    s.tick();
    s.next();
    expect(s.state.frame).toBe('refused');
    finish();
    await skipping;
    expect(s.state).toMatchObject({ frame: 'refused', detected: false });
  });

  it('a Skip whose action did not happen detects nothing: it moves on and says the step was skipped', async () => {
    const frames = table();
    frames[3] = { ...frames[3], skip: async () => {} }; // the control was not on the page: nothing happened
    const s = createStory({ frames, frame: 'refused', skipWaitMs: 0 });
    await s.skip();
    expect(s.state).toMatchObject({ frame: 'why', phase: 'acting', detected: false, skipped: 'refused' });
    frames.flags.why = true;
    s.tick();
    s.next();
    expect(s.state.skipped, 'the note goes with the next frame').toBeNull();
  });

  it('a held frame whose state is undone (Back closed the editor) is no longer detected', () => {
    const frames = table();
    const s = createStory({ frames, frame: 'callers' });
    frames.flags.callers = true;
    s.tick();
    expect(s.canNext()).toBe(true);
    frames.flags.callers = false;
    s.tick();
    expect(s.state).toMatchObject({ frame: 'callers', phase: 'acting', detected: false });
    expect(s.canNext()).toBe(false);
  });

  it('a layer closed with Escape over a held frame keeps its detection: Escape closes only the topmost layer', () => {
    const frames = table();
    const s = createStory({ frames, frame: 'callers' });
    s.layerEscaped(); // nothing detected yet: nothing to keep
    frames.flags.callers = true;
    s.tick();
    s.layerEscaped();
    frames.flags.callers = false; // the dialog the frame opened is gone
    s.tick();
    expect(s.state).toMatchObject({ frame: 'callers', phase: 'holding', detected: true });
    expect(s.canNext()).toBe(true);
    s.next();
    s.back();
    frames.flags.callers = true;
    s.tick();
    frames.flags.callers = false;
    s.tick();
    expect(s.state.detected, 'a new visit to the frame starts over').toBe(false);
  });

  it('TestOneStoryKeepsEveryFrame', () => {
    const s = createStory({ frames: table(), frame: 'published' });
    expect(s.frames.map((f) => f.id)).toContain('why');
    const p = progress(s.state, s.frames);
    expect(p.total).toBe(8);
    expect(p.acts.map((a) => [a.act, a.total, a.done, a.current])).toEqual([
      ['fix', 2, 2, false], ['prod', 3, 2, true], ['approve', 2, 0, false],
    ]);
    expect(createStory({ frames: table(), frame: 'why' }).state.frame).toBe('why');
  });

  it('TestJumpToActFirstFrame', () => {
    const s = createStory({ frames: table(), frame: 'approve' });
    s.jumpToAct('prod');
    expect(s.state).toMatchObject({ frame: 'refused', phase: 'acting' });
    s.start();
    expect(s.state.frame).toBe('proposal');
  });

  it('TestDeepLinkUnknownFrameOpensOpening', () => {
    // an old link's short=1 is ignored: there is one story
    expect(parseDeepLink('?frame=callers&short=1')).toEqual({ story: null, frame: 'callers' });
    expect(parseDeepLink('?story=delivery&frame=why')).toEqual({ story: 'delivery', frame: 'why' });
    expect(parseDeepLink('')).toEqual({ story: null, frame: null });
    expect(createStory({ frames: table(), frame: 'nope' }).state.frame).toBe('open');
    expect(createStory({ frames: table(), frame: null }).state.frame).toBe('open');
  });

  it('TestResumeRestoresFrame', () => {
    const storage = memStorage();
    const s = createStory({ frames: table(), storage, frame: 'request' });
    expect(resume(storage)).toEqual({ frame: 'request' });
    s.next();
    expect(resume(storage)).toEqual({ frame: 'request' }); // Next waits for the detection
    storage.setItem(STORAGE_KEY, JSON.stringify({ frame: 'approve', short: true }));
    expect(resume(storage)).toEqual({ frame: 'approve' });
    createStory({ story: 'delivery', frames: table(), storage, frame: 'why' });
    expect(resume(storage), 'a demo other than the first is kept with its frame').toEqual({ story: 'delivery', frame: 'why' });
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
