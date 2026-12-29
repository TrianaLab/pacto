// checksIdle: a test's wait for a form's checks (a field check, a change's plan as it is typed) to answer, by their own
// count (data/checks.ts checksBusy), never a guessed CHECK_MS: a fixed 260 ms raced the check's own 250 ms debounce
// under a loaded runner (CfView.adapter.test.ts). fieldCheck.settle.arch.test.ts holds every field-check test to it.
import { flushSync, tick } from 'svelte';
import { checksBusy } from '../data/checks.ts';

const turn = async () => { await new Promise((r) => setTimeout(r, 0)); await tick(); flushSync(); };
export async function checksIdle(capMs = 4_000) {
  const t0 = Date.now();
  do await turn(); while (checksBusy() && Date.now() - t0 < capMs);
  // what an answer sets draws over a few turns (a refusal at its field, a step that opens)
  for (let i = 0; i < 4; i++) await turn();
}
