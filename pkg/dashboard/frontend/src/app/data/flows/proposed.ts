// The proposal overlay (R10-33, RC03): a change sent to another team, as the one pending store keeps it across reloads
// (data/write.ts pendingBody), laid over the published state by the page that reads it.
import { pendingBody } from '../write.ts';
import { unsent } from '../draftStore.ts';
import { getPath } from '../api/settings.ts';
import type { Values } from '../../../lib/settings.ts';

// proposedSettings: the settings a person sent to team platform, so the page lists them after a reload (default approvers'
// bob@example.com stays listed, marked waiting)
export const proposedSettings = (): Values | null => ((pendingBody('settings:settings') as { values?: Values } | null)?.values ?? null);
// proposedEdits: those settings as the page's edits, one per field whose proposed value differs from the version in force
export const proposedEdits = (keys: readonly string[], current: Values, proposed: Values | null): Values =>
  !proposed ? {} : Object.fromEntries(keys.map((k) => [k, getPath(proposed, k)] as const).filter(([k, v]) => v !== undefined && JSON.stringify(v) !== JSON.stringify(getPath(current, k)))) as Values;
// unsentEdits (R16-07, RC46): the changes a page holds that the proposal already sent does not hold, by the one rule
// (draftStore.unsent) every list of drafts "not sent yet" reads: a value the proposal holds is sent, so a reload that lays
// the proposal over the page again offers nothing to send ("1. Edit", "Review and publish (1)") until a new edit
export const unsentEdits = (pending: readonly [string, unknown, unknown][], asked: Values): [string, unknown, unknown][] =>
  pending.filter(([k, , now]) => unsent({ asked: k in asked ? asked[k] : null, value: now }));
