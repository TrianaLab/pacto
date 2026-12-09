<script lang="ts">
  // The mockup's envDialog(): one environment, why it is there (what it promotes from, its ladders, where it was read
  // from), the gate into it, the changes in it and its targets. The temporary environments open as one list by expiry.
  import GateBtn from './GateBtn.svelte';
  import DlvItem from './DlvItem.svelte';
  import EnvGrid from './EnvGrid.svelte';
  import { envSummary, gatesOf, ladderHref, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import type { Gate, Rung, Target, Temp } from '../../data/api/delivery.ts';
  let { X, id, why, temp, ongate }: { X: MapX; id: string; why: boolean; temp: Temp[]; ongate: (g: Gate, r: Rung, from: string) => void } = $props();
  const now = Date.now();
  const T = $derived(temp.map((e): Target => ({ name: e.name, st: e.expired ? 'held' : 'current', why: e.expires ? `${e.expired ? 'expired' : 'expires'} ${e.expires.slice(0, 16).replace('T', ' ')}` : 'no expiry read', group: e.expired ? 'expired' : e.expires && Date.parse(e.expires) - now <= 864e5 ? 'expire soon' : 'later' })));
  const k = $derived(X.rungs.findIndex((x) => x.id === id));
  const r = $derived(X.rungs[k]);
  const items = $derived(X.toks.filter((t) => t.k === k));
  const nm = (u: string) => X.rungs.find((x) => x.id === u)?.name || u;
</script>

{#if id === 'temporary'}<h2 tabindex="-1">Temporary environments <span class="more">{T.length}</span></h2><details class="md lm-why" open={why}><summary>Why?</summary><p class="more">Each has an owner, a lifetime and an expiry (environments[].lifetime: temporary). They sit beside the order and are removed when they expire.</p></details><h3 class="h4">By expiry</h3><EnvGrid id="temporary" envs={T} own /><div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
{:else if r}<h2 tabindex="-1">{r.name}</h2><details class="md lm-why" open={why}><summary>Why?</summary><dl class="kvg"><dt>Promotes from</dt><dd>{r.ups.length ? r.ups.map(nm).join(', ') : X.flat ? 'no order declared' : 'nothing: first'}</dd>{#if X.ladders.length}<dt>On ladders</dt><dd>{#each X.ladders.filter((l) => l.path.includes(r.id)) as l, i (l.id)}{#if i}{', '}{/if}<a href={ladderHref(l.id)}>{l.name}</a>{:else}none{/each}</dd>{/if}<dt>Source</dt><dd>{r.source}</dd><dt>Provenance</dt><dd>{r.prov}</dd><dt>Declared in</dt><dd>{r.ladders.length ? 'the ladders' : 'the Stages that run in it'}</dd><dt>Edited in</dt><dd><a href="#/build/environments">Build › Environments</a></dd></dl></details>
<h3 class="h4">Gate</h3><p class="lm-gs">{#each gatesOf(X, r) as g (g.type)}<GateBtn {g} {r} onopen={ongate} />{:else}<span class="more">none</span>{/each}</p>
<h3 class="h4">Changes here <span class="more">{items.length}</span></h3>{#if items.length}<ul class="dl">{#each items as i (i.id)}<DlvItem {i} />{/each}</ul>{:else}<p class="more">Quiet.</p>{/if}
{#if r.svcs?.length}<h3 class="h4">Stages here <span class="more">{r.svcs.length}</span></h3><div class="chips env-stages">{#each r.svcs.slice(0, 12) as sv (sv)}<a class="chipl" href="#/stages/{encodeURIComponent(sv)}/{encodeURIComponent(r.id)}" title="Open the Stage {sv} → {r.name}">{sv}</a>{/each}{#if r.svcs.length > 12}<a class="chipl" href="#/delivery/history?env={encodeURIComponent(r.id)}">{r.svcs.length - 12} more in the history of {r.name}</a>{/if}</div>{/if}
<h3 class="h4">{plural(r.envs.length, 'target')} <span class="more">{envSummary(r.envs)}</span></h3><EnvGrid id={r.id} envs={r.envs} env={{ name: r.name, prov: r.prov }} />
<div class="actions"><a class="btn" href="#/build/environments">Edit</a><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}
