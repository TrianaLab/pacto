// DOOR_LINE: each Build door's one line, the task registry's (pkg/tasks Doors, mirrored in door-lines.json by
// TestTasksMirror, #706 B4). Only Build and its Create menu draw it, so it stays out of the first load.
import LINES from '../../lib/generated/door-lines.json' with { type: 'json' };
export const DOOR_LINE: Record<'service' | 'platform' | 'catalog', string> = LINES;
