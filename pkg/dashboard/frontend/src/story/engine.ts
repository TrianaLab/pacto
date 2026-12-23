// The demo story's state machine (plan #640, P1). Pure: no Svelte, no DOM, no
// dashboard imports. The chrome calls tick() on a timer; tick() polls each
// frame's detector, so every rule here runs under Vitest without a browser.
import type { Act, Frame } from './frames.types.ts';

export type StoryFrame = Pick<Frame, 'act' | 'pace' | 'done' | 'skip'> & { id: string };
type Phase = 'acting' | 'settling' | 'holding' | 'done';
// skipped: the frame the reader skipped whose action did not happen (the coach says so on the next frame)
export interface State { frame: string; phase: Phase; detected: boolean; skipped: string | null }
export interface StoryStorage { getItem(k: string): string | null; setItem(k: string, v: string): void; removeItem(k: string): void }

export const STORAGE_KEY = 'pacto-demo-story';
export const SETTLE_MS = 2000;

// ?story names one of the demos (none: the first, the long tour); ?frame a frame of it.
export function parseDeepLink(search: string): { story: string | null; frame: string | null } {
  const q = new URLSearchParams(search);
  return { story: q.get('story'), frame: q.get('frame') };
}

export function resume(storage: StoryStorage): { story?: string; frame: string } | null {
  try {
    const v = JSON.parse(storage.getItem(STORAGE_KEY) ?? 'null');
    if (typeof v?.frame !== 'string') return null;
    return typeof v.story === 'string' ? { story: v.story, frame: v.frame } : { frame: v.frame };
  } catch {
    return null;
  }
}

// The story's acts, in the order its frames take them (the opening and the ending are no act).
export const actsOf = (frames: StoryFrame[]): Act[] => [...new Set(frames.map((f) => f.act).filter((a) => a !== 'open' && a !== 'end'))];

// Dots by act: how many frames each act has, how many are behind the reader and
// whether the reader is in it. total counts every frame after the opening.
export function progress(s: State, frames: StoryFrame[]) {
  const at = frames.findIndex((f) => f.id === s.frame);
  return {
    total: frames.filter((f) => f.act !== 'open').length,
    acts: actsOf(frames).map((act) => {
      const idx = frames.flatMap((f, i) => (f.act === act ? [i] : []));
      return { act, total: idx.length, done: idx.filter((i) => i < at).length, current: idx.includes(at) };
    }),
  };
}

interface StoryOptions {
  // which demo this is, kept with the frame so a reload resumes it
  story?: string;
  frames: StoryFrame[];
  frame?: string | null;
  now?: () => number;
  storage?: StoryStorage;
  onChange?: (s: State) => void;
  // how long a Skip waits for its state to show after its action ran (a dialog that opens once Pacto planned it)
  skipWaitMs?: number;
}

export function createStory({ story, frames, frame = null, now = Date.now, storage, onChange, skipWaitMs = 3000 }: StoryOptions) {
  // An unknown id opens the opening.
  let index = Math.max(0, frames.findIndex((f) => f.id === frame));
  let detectedAt = 0;
  let quietFrom = 0;
  // the reader closed a layer with Escape over a held frame: what it opened was seen, the closing undoes nothing
  let kept = false;
  const state: State = { frame: frames[index].id, phase: 'acting', detected: false, skipped: null };

  const emit = () => {
    if (storage) state.phase === 'done' ? storage.removeItem(STORAGE_KEY) : storage.setItem(STORAGE_KEY, JSON.stringify(story ? { story, frame: state.frame } : { frame: state.frame }));
    onChange?.({ ...state });
  };
  const enter = (i: number, skipped: string | null = null) => {
    index = i;
    kept = false;
    Object.assign(state, { frame: frames[i].id, phase: 'acting', detected: false, skipped });
    emit();
  };
  const detect = () => {
    detectedAt = quietFrom = now();
    Object.assign(state, { detected: true, phase: frames[index].pace === 'settle' ? 'settling' : 'holding' });
    emit();
  };
  const canNext = () => state.phase !== 'done' && (frames[index].pace === 'button' || state.detected);
  const next = () => {
    if (!canNext()) return;
    if (index + 1 < frames.length) return enter(index + 1);
    leave();
  };
  const leave = () => {
    state.phase = 'done';
    emit();
  };

  emit();
  return {
    state,
    frames,
    canNext,
    next,
    leave,
    start: () => { const i = frames.findIndex((f) => f.act !== 'open'); if (i >= 0 && state.phase !== 'done') enter(i); },
    back: () => { if (state.phase !== 'done') enter(Math.max(0, index - 1)); },
    jumpToAct,
    // Any key, pointer or wheel input restarts the settle quiet.
    inputAt: (t = now()) => { quietFrom = Math.max(detectedAt, t); },
    // Escape closes only the topmost layer, never the story's detection under it
    layerEscaped: () => { if (state.detected) kept = true; },
    // Skip performs the frame's own action, then honours the frame's pace. Only a state really reached is detected:
    // an action that did not happen moves on, and the next frame says the step was skipped.
    async skip() {
      const f = frames[index], at = index;
      if (state.phase === 'done') return;
      if (f.pace === 'button') return next();
      await f.skip();
      for (let t = 0; t < skipWaitMs && index === at && !f.done(); t += 100) await new Promise((r) => setTimeout(r, 100));
      // the reader may have gone on while the action ran (it was detected, then Next): that frame is not detected by it
      if (index !== at || (state.phase as Phase) === 'done' || state.detected) return; // the await may have left it
      if (f.done()) detect();
      else if (index + 1 < frames.length) enter(index + 1, f.id);
      else leave();
    },
    tick() {
      const f = frames[index];
      if (state.phase === 'acting' && f.pace !== 'button' && f.done()) detect();
      else if (state.phase === 'settling' && now() - quietFrom >= SETTLE_MS) next();
      // a held frame whose state was undone (Back closed the editor) waits for its action again
      else if (state.phase === 'holding' && f.pace === 'hold' && !kept && !f.done()) { Object.assign(state, { detected: false, phase: 'acting' }); emit(); }
    },
  };

  function jumpToAct(act: Act) {
    const i = frames.findIndex((f) => f.act === act);
    if (i >= 0 && state.phase !== 'done') enter(i);
  }
}
