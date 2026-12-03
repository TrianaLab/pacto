<script lang="ts">
  // The mockup's envBody(): one environment in the zoom card, why it is there (what it promotes from, its ladders, where it
  // was read from), the gate into it, the changes in it, its targets and the Operations of the first service changing here
  // (the mockup's opsGroup: Restart, Scale, Restore, Break-glass... are requested from Delivery too). A quiet environment
  // names no service, so it shows no Operations rather than borrowing one.
  import GateBtn from './GateBtn.svelte';
  import TokChip from './TokChip.svelte';
  import EnvGrid from './EnvGrid.svelte';
  import OpsGroup from '../entity/OpsGroup.svelte';
  import { envSummary, gatesOf, mFHref, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import type { Gate, Rung, Tok } from '../../data/api/delivery.ts';
  let { X, r, ongate, ontok }: { X: MapX; r: Rung; ongate: (g: Gate, r: Rung, from: string) => void; ontok: (t: Tok) => void } = $props();
  const k = $derived(X.rungs.findIndex((x) => x.id === r.id));
  const items = $derived(X.toks.filter((t) => t.k === k));
  const nm = (u: string) => X.rungs.find((x) => x.id === u)?.name || u;
</script>

<details class="md lm-why"><summary>Why?</summary><dl class="kvg"><dt>Promotes from</dt><dd>{r.ups.length ? r.ups.map(nm).join(', ') : X.flat ? 'no order declared' : 'nothing: first'}</dd>{#if X.ladders.length}<dt>On ladders</dt><dd>{#each X.ladders.filter((l) => l.path.includes(r.id)) as l, i (l.id)}{#if i}{', '}{/if}<a href={mFHref('ladder:' + l.id)}>{l.name}</a>{:else}none{/each}</dd>{/if}<dt>Source</dt><dd>{r.source}</dd><dt>Provenance</dt><dd>{r.prov}</dd><dt>Edited in</dt><dd><a href="#/build/environments">Build › Environments</a></dd></dl></details>
<h4 class="h4">Gate</h4><p class="lm-gs">{#each gatesOf(X, r) as g (g.type)}<GateBtn {g} {r} onopen={ongate} />{:else}<span class="more">none</span>{/each}</p>
<h4 class="h4">Changes here <span class="more">{items.length}</span></h4>{#if items.length}<div class="lm-tks">{#each items as t (t.id)}<TokChip {t} onopen={ontok} />{/each}</div>{:else}<p class="more">Quiet.</p>{/if}
<h4 class="h4">{plural(r.envs.length, 'target')} <span class="more">{envSummary(r.envs)}</span></h4><EnvGrid id={r.id} envs={r.envs} env={{ name: r.name, prov: r.prov }} />{#if items[0]}<OpsGroup svc={items[0].svc} env={r.name} />{/if}
