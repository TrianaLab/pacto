// The demo story's state machine (plan #640, P1). Pure: no Svelte, no DOM, no
// dashboard imports. The chrome calls tick() on a timer; tick() polls each
// frame's detector, so every rule here runs under Vitest without a browser.
import type { Act, Frame } from './frames.types.ts';

export type StoryFrame = Pick<Frame, 'act' | 'pace' | 'done' | 'skip'> & { id: string; optional?: boolean };
export type Phase = 'acting' | 'settling' | 'holding' | 'done';
export interface State { frame: string; phase: Phase; detected: boolean; short: boolean }
export interface StoryStorage { getItem(k: string): string | null; setItem(k: string, v: string): void; removeItem(k: string): void }

export const ACTS = ['see', 'gate', 'deliver'] as const satisfies readonly Act[];
export const STORAGE_KEY = 'pacto-demo-story';
export const SETTLE_MS = 2000;

export function parseDeepLink(search: string): { frame: string | null; short: boolean } {
  const q = new URLSearchParams(search);
  return { frame: q.get('frame'), short: q.get('short') === '1' };
}

export function persist(storage: StoryStorage, s: State): void {
  storage.setItem(STORAGE_KEY, JSON.stringify({ frame: s.frame, short: s.short }));
}

export function resume(storage: StoryStorage): { frame: string; short: boolean } | null {
  try {
    const v = JSON.parse(storage.getItem(STORAGE_KEY) ?? 'null');
    return typeof v?.frame === 'string' ? { frame: v.frame, short: v.short === true } : null;
  } catch {
    return null;
  }
}

// Dots by act: how many frames each act has, how many are behind the reader and
// whether the reader is in it. total counts every frame after the opening.
export function progress(s: State, frames: StoryFrame[]) {
  const at = frames.findIndex((f) => f.id === s.frame);
  return {
    total: frames.filter((f) => f.act !== 'open').length,
    acts: ACTS.map((act) => {
      const idx = frames.flatMap((f, i) => (f.act === act ? [i] : []));
      return { act, total: idx.length, done: idx.filter((i) => i < at).length, current: idx.includes(at) };
    }),
  };
}

export interface StoryOptions {
  frames: StoryFrame[];
  short?: boolean;
  frame?: string | null;
  now?: () => number;
  storage?: StoryStorage;
  onChange?: (s: State) => void;
}

export function createStory({ frames: all, short = false, frame = null, now = Date.now, storage, onChange }: StoryOptions) {
  const frames = short ? all.filter((f) => !f.optional) : all;
  // A frame the short story drops opens the next frame it keeps; an unknown id opens the opening.
  const wanted = all.findIndex((f) => f.id === frame);
  let index = wanted < 0 ? 0 : Math.max(0, frames.findIndex((f) => all.indexOf(f) >= wanted));
  let detectedAt = 0;
  let quietFrom = 0;
  const state: State = { frame: frames[index].id, phase: 'acting', detected: false, short };

  const emit = () => {
    if (storage) state.phase === 'done' ? storage.removeItem(STORAGE_KEY) : persist(storage, state);
    onChange?.({ ...state });
  };
  const enter = (i: number) => {
    index = i;
    Object.assign(state, { frame: frames[i].id, phase: 'acting', detected: false });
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
    start: () => jumpToAct('see'),
    back: () => { if (state.phase !== 'done') enter(Math.max(0, index - 1)); },
    jumpToAct,
    // Any key, pointer or wheel input restarts the settle quiet.
    inputAt: (t = now()) => { quietFrom = Math.max(detectedAt, t); },
    // Skip performs the frame's own action, then honours the frame's pace.
    async skip() {
      const f = frames[index];
      if (state.phase === 'done') return;
      if (f.pace === 'button') return next();
      await f.skip();
      if (!state.detected) detect();
    },
    tick() {
      const f = frames[index];
      if (state.phase === 'acting' && f.pace !== 'button' && f.done()) detect();
      else if (state.phase === 'settling' && now() - quietFrom >= SETTLE_MS) next();
    },
  };

  function jumpToAct(act: Act) {
    const i = frames.findIndex((f) => f.act === act);
    if (i >= 0 && state.phase !== 'done') enter(i);
  }
}
