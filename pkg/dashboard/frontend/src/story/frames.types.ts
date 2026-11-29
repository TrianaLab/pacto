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
  target(): Element | null;
  done(): boolean;
  pace: Pace;
  result(): Element | null;
  skip(): Promise<void>;
}
