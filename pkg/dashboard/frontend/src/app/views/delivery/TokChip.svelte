<script lang="ts">
  // tokChip(): one change on the map, its state glyph, service, version, the short reason it is held and how
  // far its verify gates got. Selecting it opens the change. A filter on another ladder dims it.
  import Gico from './Gico.svelte';
  import { shortWhy, tokMark } from './delivery.ts';
  import type { Tok } from '../../data/api/delivery.ts';
  import { fact } from '../../data/facts.registry.ts';
  import { asksPersonOfRow, stepFoundOfRow as found } from '../../data/factRows.ts';
  let { t, ladder = '', from = false, onopen }: { t: Tok; ladder?: string; from?: boolean; onopen?: (t: Tok) => void } = $props();
  const g = $derived(t.st === 'held' && t.g === 'err' ? ['err', '✕'] : tokMark(t.st));
  const dim = $derived(!!ladder && !!t.lad && t.lad !== ladder);
  // R17-03: on its own past its step, or asks a person there: the served step evaluation's person gate for the step it goes
  // into (pkg/dashboard evaluateStep, the one record the Stage page and the decision read), never a level guessed here
  const ev = $derived(t.next ? fact('step.evaluation', { object: `${t.svc}/${t.next}` }) : null);
  const asks = $derived(ev?.state === 'known' && ev.rows[0] && found(ev.rows[0]) ? asksPersonOfRow(ev.rows[0]) : null);
  const auto = $derived(t.st !== 'held' && asks === false);
  const pct = $derived(t.prog ? Math.round((100 * t.prog.done) / Math.max(1, t.prog.total)) : 0);
</script>

<button type="button" data-from={from ? t.from || '' : undefined} class="tk tk-{t.st}{dim ? ' dim' : ''}{t.you ? ' you' : ''}" data-tok={t.id} data-step-of={t.next ? `${t.svc}/${t.next}` : undefined} data-auto={auto ? '1' : undefined} data-k={t.k} onclick={() => onopen?.(t)}><span class="g g-{g[0]}" aria-hidden="true">{g[1]}</span><b title={t.svc}>{t.svc}</b>{#if t.ver}<span class="v">{t.ver}</span>{/if}{#if auto}<span class="tk-a"><Gico k="auto" /></span>{/if}{#if t.st === 'held'}<span class="tk-r">{shortWhy(t)}</span>{/if}<span class="visually-hidden">{t.why}</span>{#if t.prog}<span class="tk-p" aria-hidden="true"><i style="inline-size:{pct}%"></i></span>{/if}</button>
