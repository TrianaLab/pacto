// The words for codes (cold test 3, C9): its own module, so the first load carries none of it.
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
