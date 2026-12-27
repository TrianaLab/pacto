// The unit run's served To do (pkg/facts todo.decide, todo.fix and todo.review): a test that hands the attention model
// what the reads answered also hands it the rows the server would serve, every item it reads allowed (RC02: the served
// rows are the model's only source). It is test code only; a test of what the server leaves out sets served itself.
import { findingOf } from './app/data/verdict.ts';
import { asRows } from './app/data/facts.testkit.ts';
import type { AttInput } from './app/data/attention.svelte.ts';

export type AttRead = Omit<AttInput, 'served'> & Partial<Pick<AttInput, 'served'>>;
export function servedAll<T extends AttRead>(i: T): T & Pick<AttInput, 'served'> {
  if (i.served) return i as T & Pick<AttInput, 'served'>;
  const decide = i.decisions.map((d) => `${d.key} ${d.svc} ${d.ver || '?'} ${d.env}`);
  const fix = [...i.findings.map((it) => findingOf(it, { ownerOf: i.ownerOf, waits: i.waits }).pk), ...i.waits.map((w) => `wait:${w.svc}:${w.env}`)];
  const review = [...i.drafts.map((d) => d.key.replace(/^draft:/, '')), ...(i.extra ?? []).map((x) => x.key), ...(i.review?.state === 'known' ? i.review.previews : []).map((x) => x.key), ...(i.ciGap?.n ? ['review:ci'] : [])];
  return { ...i, served: { decide: asRows(...decide), fix: asRows(...fix), review: asRows(...review) } };
}
