<script lang="ts">
  // The mockup's lmCard(): the zoomed environment or ladder, unscaled over the map. An environment carries its Audit log
  // section folded, so the card keeps its size until the reader opens it.
  import EnvBody from './EnvBody.svelte';
  import TokChip from './TokChip.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import { mFHref, mUp, ladRule, edgeGate, type MapX, type MFocus } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import type { Gate, Rung, Tok } from '../../data/api/delivery.ts';
  let { X, F, ongate, ontok }: { X: MapX; F: NonNullable<MFocus>; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void } = $props();
  const r = $derived(F.env ? X.rungs.find((x) => x.id === F.env) : undefined);
  const l = $derived(F.ladder ? X.ladders.find((x) => x.id === F.ladder) : undefined);
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;
  const rung = (id: string) => X.rungs.find((x) => x.id === id);
</script>

{#snippet ch(h: string, sub: string)}<a class="btn sm mt-close" href={mFHref(mUp(F))} data-mup="1" aria-label="Back to the map">← Map</a><h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{h} <span class="more">{sub}</span></h3>{/snippet}
{#if r}<section class="mt-card" aria-labelledby="mtc-h">{@render ch(r.name, plural(r.envs.length, 'target'))}<EnvBody {X} {r} {ongate} {ontok} /><div class="actions"><a class="btn" href="#/build/environments">Edit</a></div><AuditSection read objs={[]} ref="environment/{r.name}" label={r.name} env={r.name} fold /></section>
{:else if l}<section class="mt-card" aria-labelledby="mtc-h">{@render ch(l.name, `ladder · ${ladRule(l)}`)}<ol class="mt-steps">{#each l.path as id, i (id)}{@const tk = X.toks.filter((t) => t.lad === l.id && t.pi === i)}{@const gs = i && rung(id) ? edgeGate(X, rung(id)!, l.path[i - 1], l) : []}<li><span class="t1">{nm(id)}{#if gs.length}{' '}<span class="tag warn">{gs.length > 1 ? 'gates' : 'gate'}: {gs.map((g) => g.label).join(', ')}</span>{/if}</span><span class="lm-tks">{#each tk as t (t.id)}<TokChip {t} onopen={ontok} />{:else}<span class="more">quiet</span>{/each}</span></li>{/each}</ol><div class="actions"><a class="btn" href="#/build?focus=ladder:{encodeURIComponent(l.id)}">Edit in Build</a></div></section>{/if}
