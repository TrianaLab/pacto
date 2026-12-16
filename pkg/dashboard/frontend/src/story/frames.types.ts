// The frame contract of the demo story (plan #640, Decision 3). The table itself
// lives in frames.ts; the engine only needs the DOM-free subset (StoryFrame).
// One act per chapter, named by its story (#600 M16 phase 12b): 'open' and 'end' are the bookends every story shares.
export type Act = string;
type Pace = 'settle' | 'hold' | 'button';

export interface Frame {
  id: string;
  act: Act;
  // What the world must hold before the frame opens: 1 nothing, 2 the reader's Fix published, 3 also its promote
  // waiting at prod, 4 also its approval written (a frame opened from its own link performs what the reader would have
  // done). The short demos number their own worlds (demos.ts).
  world: 1 | 2 | 3 | 4;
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

// One demo per user story (#600 M16 phase 12b), each picked from "Show me how": the opening and the ending every story
// shares around its 3 to 6 steps, walked by the same engine and the same guiding motion.
export interface Story {
  id: string;
  // what the menu and the ending call it ("Ship a change through Delivery") and its one line on the menu
  title: string;
  line: string;
  // the demo bar's name of each act
  acts: Record<Act, string>;
  // the ending's recap: each act and what it left
  recap: [string, string][];
  frames: Frame[];
  // brings the engine to what frame k needs (Frame.world); idempotent
  world(k: number): Promise<unknown>;
}
