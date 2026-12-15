// How a page words a failed call (frontend-16): one refusal shape for every write path, and one sentence for a read.
import { ApiError } from '../../lib/api.ts';

// cli: the next command a refusal names, when it names one
export type Refusal = { code: string; message: string; cli?: string };
const NO_ANSWER = 'Pacto did not answer';
const messageOf = (e: unknown) => (e instanceof Error ? e.message : e == null ? '' : String(e)) || NO_ANSWER;

// whyText is the sentence a failed call reads as.
export const whyText = (e: unknown) => messageOf(e);

// refusalOf is a refused plan or publish as the page shows it: the code and message the route answers. A dashboard with
// no registry to publish to serves no block routes: it says so, never a bare 404. A 404 that carries a refusal code (a
// subject the kernel does not find) is that refusal, as any other
export const refusalOf = (e: unknown): Refusal => e instanceof ApiError
  ? e.status === 404 && !e.code ? { code: 'NoRegistry', message: 'This dashboard serves no block routes: start it with a registry to plan and publish blocks.' } : { code: e.code || String(e.status), message: messageOf(e), ...(e.cli ? { cli: e.cli } : {}) }
  : e && typeof e === 'object' && 'code' in e && 'message' in e ? { code: String(e.code), message: String(e.message) } : { code: 'Unknown', message: messageOf(e) };

// One plain sentence and one fix for every code a person reads (cold test 3, C9): the one map a code becomes words in, for
// findings and refusals alike, so no panel shows a raw code or a provider's own words as the next step. A key is the code,
// or the code and the finding's summary where one code covers more than one case. {svc} is the service it is about; to is
// where the fix is done.
export type CodeWords = { say: string; fix: string; to?: string };
const CODE_WORDS: Record<string, CodeWords> = {
  'PROVISIONING_NONCONFORMANT|Workload does not read its connection Secret': { say: 'The resource is ready, and no workload of {svc} reads its connection Secret yet: the version that runs does not use it.', fix: 'Deliver the version of {svc} that uses the resource, or map the keys of its Secret in the service builder.', to: '#/services/{svc}?edit=1' },
  'PROVISIONING_NONCONFORMANT|Resource differs from its request': { say: 'The resource differs from what {svc} asked for.', fix: 'Change the request in the service builder to what runs, or ask the platform team to bring the resource back to it.', to: '#/services/{svc}?edit=1' },
};
export function codeWords(code: string, summary: string, svc: string): CodeWords | null {
  const w = CODE_WORDS[`${code}|${summary}`] ?? CODE_WORDS[code];
  if (!w) return null;
  const f = (s: string) => s.replaceAll('{svc}', svc);
  return { say: f(w.say), fix: f(w.fix), ...(w.to ? { to: f(w.to.replace('{svc}', encodeURIComponent(svc))) } : {}) };
}
