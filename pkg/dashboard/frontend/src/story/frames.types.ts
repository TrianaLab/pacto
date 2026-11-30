// The frame contract of the demo story (plan #640, Decision 3). The table itself
// lives in frames.ts; the engine only needs the DOM-free subset (StoryFrame).
export type Act = 'open' | 'see' | 'gate' | 'deliver' | 'end';
export type Pace = 'settle' | 'hold' | 'button';

export interface Frame {
  id: 'open' | 'proposal' | 'callers' | 'refused' | 'why' | 'published' | 'request' | 'approve' | 'explore';
  act: Act;
  optional?: boolean;
  // The agent request the world must have run before the frame opens.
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

// What the ending card reads: the Audit log since the story started and the overview.
export interface StoryChanges {
  changed: { action: string; what: string }[];
  services: number;
  domains: number;
}
