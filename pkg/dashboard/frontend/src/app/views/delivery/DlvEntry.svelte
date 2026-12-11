<script lang="ts">
  // dlvEntry(): one line of History, how it ended when it did not verify (or that it has not ended yet: a change
  // still in flight never reads as shipped), who signed it and its record.
  import { G } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import { outcomeTone, type HEntry } from '../../data/api/delivery.ts';
  import { actorWord } from '../../../lib/format.ts';
  let { h }: { h: HEntry } = $props();
  const tone = $derived(outcomeTone(h.outcome));
  const full = $derived(h.ref || h.digest);
</script>

<li class={h.cls}><span class="t1"><a href={h.href}>{h.text}</a>{#if h.outcome && h.outcome !== 'verified'}{' · '}<span class="stw"><span class="g g-{tone}" aria-hidden="true">{G[tone]}</span>{h.outcome === 'unverified' ? 'not verified' : h.outcome}</span>{:else if !h.outcome && h.op}{' · '}<span class="stw"><span class="g g-wait" aria-hidden="true">⧗</span>not finished yet</span>{/if}</span><span class="s"><time datetime={h.at.replace(' ', 'T')}>{h.at.slice(5)}</time> · {h.auto ? 'automatic' : actorWord(h.by) || 'signer unknown'}</span>{#if full}<span class="s"><button type="button" class="btn sm" data-copy={full} title={full} aria-label="Copy {full}" onclick={() => copyText(full, 'Copied')}>Copy digest</button></span>{/if}</li>
