// The words a person reads for a refusal (R15-fields): served by GET /api/refusal-words (pkg/refusal Persons, the same
// words MCP serves in pacto://refusals), read once and kept, never a table kept here. A refusal whose code has no words of
// its own, or one read before the answer lands, reads by its own message; a failed read is asked again on the next call.
import { api, type RefusalWords } from '../../lib/api.ts';

export type RefusalWord = NonNullable<RefusalWords['codes']>[number];
let words = $state<Map<string, RefusalWord> | null>(null);
let asked: Promise<void> | null = null;
const keep = (r: RefusalWords) => { words = new Map((r.codes ?? []).map((w) => [w.code, w])); };
// refusalWord: the served words of code, undefined until they land or when the code has none of its own
export const refusalWord = (code: string): RefusalWord | undefined => {
  if (!asked) { const p: Promise<void> = Promise.resolve().then(() => api.refusalWords()).then((r) => { if (asked === p) keep(r); }, () => { if (asked === p) asked = null; }); asked = p; }
  return words?.get(code);
};
// seedRefusalWords: the served answer, as the unit run reads it once (src/test-setup.ts). The words never change with a
// snapshot, so a test starting over (resetCore) keeps them
export const seedRefusalWords = (r: RefusalWords) => { asked = Promise.resolve(); keep(r); };
