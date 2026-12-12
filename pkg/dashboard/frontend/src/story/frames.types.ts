// The frame contract of the demo story (plan #640, Decision 3). The table itself
// lives in frames.ts; the engine only needs the DOM-free subset (StoryFrame).
// One act per chapter (#600 M16 phase 12): fix, publish, reach prod, approve and the Audit log.
export type Act = 'open' | 'fix' | 'publish' | 'prod' | 'approve' | 'audit' | 'end';
type Pace = 'settle' | 'hold' | 'button';

export interface Frame {
  id: 'open' | 'fix' | 'publish' | 'prod' | 'approve' | 'audit' | 'explore';
  act: Act;
  // What the world must hold before the frame opens: 1 nothing, 2 the reader's Fix published, 3 also its promote
  // waiting at prod (a frame opened from its own link performs what the reader would have done).
  world: 1 | 2 | 3;
  route(world: number): string;
  narration: string;
  action: string;
  // What the coach line confirms once done() holds: "Detected: <detected> ✓".
  detected: string;
  target(): Element | null;
  done(): boolean;
  pace: Pace;
  // On a phone the frame's one action takes the thumb bar under this name (storyboard
  // phone frame 7); Skip performs it.
  thumb?: string;
  result(): Element | null;
  skip(): Promise<void>;
}

// What the ending card reads: the reader's records in the Audit log and the overview.
export interface StoryChanges {
  changed: { action: string; what: string }[];
  services: number;
  domains: number;
}
