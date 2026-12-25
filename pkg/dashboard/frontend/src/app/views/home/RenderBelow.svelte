<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import { lensHref } from '../../kit/scope.ts';
  // renderBelow(): what the contracts give you, in three pillars under Home when it shows the whole fleet:
  // context (who declares what), impact (what the gate holds) and delivery (what waits for a decision). Every count is
  // the server's; one it does not answer says unknown.
  import { builderHref } from '../../kit/doors.ts';
  import Act from '../../kit/Act.svelte';
  import { ownWant } from '../../kit/acting.ts';
  import { fmt, plural } from '../../kit/kit.ts';
  import type { FleetMapAnswer, ProductAttentionList } from '../../data/shell/types.ts';
  import type { HomeExtra } from '../../data/shell/home.ts';
  let { map, attention, extra }: { map: FleetMapAnswer; attention: ProductAttentionList; extra: HomeExtra } = $props();
  const T = $derived(map.totals);
  const cat = (c: string) => attention.categories?.find((x) => x.category === c)?.count ?? 0;
  const inf = $derived(extra.inflight);
  const decs = $derived((inf?.decisions ?? []).filter((d) => d.mayDecide));
  // the "contract <name> · Compare revisions" and "<external> · Impact of a change": the first service with a
  // dependency out of range and the external most services call, when the server names them
  const oor = $derived(attention.items?.find((it) => it.category === 'out-of-range')?.service ?? '');
  const ext = $derived(extra.externals?.rows[0]);
  const cl = $derived(extra.clusters);
  // the name of a member cluster that waits for approval ('' with none): a name, no state
  const pendingCluster = $derived(cl?.pending ?? '');
</script>

<div id="below" class="below-sections">
  <section class="sec" aria-labelledby="pillars-h">
    <h2 id="pillars-h" class="visually-hidden">What the contracts give you</h2>
    <div class="grid pillars">
      <article class="card pillar"><h3>Organizational and operational context</h3><p class="big"><b>{fmt((T?.services ?? 0) - (T?.inferred ?? 0))}</b> services with a contract.</p>
        <ul class="rows"><li><span class="t1">{plural(T?.inferred ?? 0, 'inferred service')}</span><span class="r"><a href={lensHref('inferred')}>Declare them</a></span></li><li><span class="t1">{plural(cat('unowned'), 'finding')} of no owner</span><span class="r"><a href={lensHref('unowned', { group: 'team' })}>Claim them</a></span></li></ul></article>
      <article class="card pillar"><h3>Breaking-change impact</h3>{#if inf}<p class="big"><b>{fmt(inf.atGate)}</b> {inf.atGate === 1 ? "change waits" : "changes wait"} at a gate.</p>{:else}<p class="big">Pacto reads no delivery engine here, so what waits at the gate is unknown.</p>{/if}
        <ul class="rows"><li><span class="t1">{plural(cat('out-of-range'), 'dependency', 'dependencies')} out of range</span><span class="r"><a href={lensHref('problems')}>See them</a></span></li><li><span class="t1">A change you plan</span><span class="r"><Act action={ownWant('request', 'a change')} href={builderHref()} title="Plan the change in the builder: its review says who it breaks">Who breaks</Act></span></li>{#if oor}<li><span class="t1">contract {oor}</span><span class="r"><a href="#/services/{encodeURIComponent(oor)}/changes">Compare revisions</a></span></li>{/if}{#if ext}<li><span class="t1">{ext.label}</span><span class="r"><a href="#/externals/{encodeURIComponent(ext.label)}/changes">Impact of a change</a></span></li>{/if}</ul></article>
      <article class="card pillar"><h3>Delivery and platform</h3>{#if inf}<p class="big"><b>{fmt(inf.needYou)}</b> decisions · <b>{fmt(inf.moving)}</b> moving</p>{:else}<p class="big">The decisions are unknown.</p>{/if}
        <ul class="rows">{#if decs[0]}<li><span class="t1">{decs[0].title}</span><span class="r"><a href="#/delivery">Decide in Delivery</a></span></li>{/if}<li><span class="t1">Offerings Pacto found running, not accepted yet</span><span class="r"><a href="#/build/catalog?open=bring-in">Review</a></span></li>{#if pendingCluster}<li><span class="t1">Member cluster {pendingCluster} is pending</span><span class="r"><a href="#/sources/add-cluster?cl={encodeURIComponent(pendingCluster)}">Approve</a></span></li>{/if}</ul></article>
    </div>
  </section>
  <details class="md"><summary>More details</summary>
    <div class="grid">
      <div class="card"><h3>Where</h3><p {...figAttrs('clusters.fleet')} class="more">{#if cl}{cl.hub ? `Hub ${cl.hub}` : 'No hub'}{cl.members ? ` and ${plural(cl.members, 'member cluster')}` : ''}.{:else}Pacto reads no cluster list here, so where it runs is unknown.{/if}</p></div>
      <div class="card"><h3>Domains</h3><p class="more"><a href="#/?group=domain">See every domain on Home</a></p></div>
      <div class="card"><h3>Operational health</h3><p {...figAttrs('findings.health')} class="more">{plural(cat('health'), 'health finding')}.</p></div>
      <div class="card"><h3>Ownership and readiness</h3><p class="more"><a href="#/?group=team">Browse teams on Home</a></p></div>
    </div>
  </details>
</div>
