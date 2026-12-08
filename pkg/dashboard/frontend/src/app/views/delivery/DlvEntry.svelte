<script lang="ts">
  // The mockup's dlvEntry(): one line of History, how it ended when it did not verify (or that it has not ended yet: a change
  // still in flight never reads as shipped), who signed it and its record.
  import { G } from '../../kit/kit.ts';
  import { copyText } from '../../ui.svelte.ts';
  import type { HEntry } from '../../data/api/delivery.ts';
  let { h }: { h: HEntry } = $props();
  const tone = $derived(h.outcome === 'refused' ? 'err' : 'warn');
  const full = $derived(h.ref || h.digest);
</script>

<li class={h.cls}><span class="t1"><a href={h.href}>{h.text}</a>{#if h.outcome && h.outcome !== 'verified'}{' · '}<span class="stw"><span class="g g-{tone}" aria-hidden="true">{G[tone]}</span>{h.outcome === 'refused' ? 'refused' : 'not verified'}</span>{:else if !h.outcome && h.op}{' · '}<span class="stw"><span class="g g-wait" aria-hidden="true">⧗</span>not finished yet</span>{/if}</span><span class="s"><time datetime={h.at.replace(' ', 'T')}>{h.at.slice(5)}</time> · {h.auto ? 'automatic' : h.by || 'signer unknown'}</span>{#if full}<span class="s"><span class="cp"><span class="mono" title={full}>{h.digest ? h.digest.slice(0, 19) : full}</span><button type="button" class="cpb" data-copy={full} aria-label="Copy {full}" onclick={() => copyText(full, 'Copied')}>⧉</button></span></span>{/if}</li>
