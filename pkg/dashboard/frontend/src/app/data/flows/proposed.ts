// The proposal overlay (R10-33, RC03): a change sent to another team, as the one pending store keeps it across reloads
// (data/write.ts pendingBody), laid over the published state by the page that reads it.
import { pendingBody } from '../write.ts';
import { getPath } from '../api/settings.ts';
import type { Values } from '../../../lib/settings.ts';

// proposedSettings: the settings a person sent to team platform, so the page lists them after a reload (default approvers'
// bob@example.com stays listed, marked waiting)
export const proposedSettings = (): Values | null => ((pendingBody('settings:settings') as { values?: Values } | null)?.values ?? null);
// proposedEdits: those settings as the page's edits, one per field whose proposed value differs from the version in force
export const proposedEdits = (keys: readonly string[], current: Values, proposed: Values | null): Values =>
  !proposed ? {} : Object.fromEntries(keys.map((k) => [k, getPath(proposed, k)] as const).filter(([k, v]) => v !== undefined && JSON.stringify(v) !== JSON.stringify(getPath(current, k)))) as Values;
