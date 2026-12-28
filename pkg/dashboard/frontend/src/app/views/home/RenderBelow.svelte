<script lang="ts">
  import { W } from '../../kit/words.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { fact } from '../../data/fact.svelte.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { homeScope } from '../../data/shell/home.ts';
  import { lensHref } from '../../kit/scope.ts';
  // renderBelow(): what the contracts give you, in three pillars under Home when it shows the whole fleet:
  // context (who declares what), impact (what the gate holds) and delivery (what waits for a decision). Every count is
  // the server's; one it does not answer says unknown.
  import { builderHref } from '../../kit/doors.ts';
  import Act from '../../kit/Act.svelte';
  import { ownWant, objRef, PLATFORM_REF } from '../../kit/acting.ts';
  import { fmt, plural } from '../../kit/kit.ts';
  import type { FleetMapAnswer, ProductAttentionList } from '../../data/shell/types.ts';
  import type { HomeExtra } from '../../data/shell/home.ts';
  let { map, attention, extra }: { map: FleetMapAnswer; attention: ProductAttentionList; extra: HomeExtra } = $props();
  // every figure here is a served fact over Home's Showing (pkg/facts): nothing counts the attention list or subtracts totals
  const sc = $derived(homeScope());
  const FDe = $derived(fact('services.declared', sc)), FIn = $derived(fact('services.inferred', sc)), FHe = $derived(fact('findings.health', sc));
  const FUn = $derived(fact('findings.unowned', sc)), FOr = $derived(fact('findings.outOfRange', sc));
  // what waits at a gate, what waits for you and what moves: the served To do and Delivery facts, never the in-flight read's counts
  const FDc = $derived(fact('decisions.waiting', sc)), FMy = $derived(fact('todo.own.decide')), FMv = $derived(fact('delivery.moving', sc));
  const inf = $derived(extra.inflight);
  const decs = $derived((inf?.decisions ?? []).filter((d) => d.mayDecide));
  // the "contract <name> · Compare revisions" and "<external> · Impact of a change": the first service with a
  // dependency out of range and the external most services call, when the server names them
  const oor = $derived(attention.items?.find((it) => it.category === 'out-of-range')?.service ?? '');
  const ext = $derived(extra.externals?.rows[0]);
  const cl = $derived(extra.clusters);
  // the member clusters, as the server counts them (pkg/facts clusters.members)
  const CM = $derived(fact('clusters.members'));
  // the name of a member cluster that waits for approval ('' with none): a name, no state
  const pendingCluster = $derived(cl?.pending ?? '');
</script>

<div id="below" class="below-sections">
  <section class="sec" aria-labelledby="pillars-h">
    <h2 id="pillars-h" class="visually-hidden">What the contracts give you</h2>
    <div class="grid pillars">
      <article class="card pillar"><h3>Organizational and operational context</h3><p class="big"><b><FactFig f={FDe} /></b> with a contract.</p>
        <ul class="rows"><li><span class="t1"><FactFig f={FIn} /> Pacto inferred</span><span class="r"><a href={lensHref('inferred')}>Declare them</a></span></li><li><span class="t1"><FactFig f={FUn} /> of no owner</span><span class="r"><a href={lensHref('unowned', { group: 'team' })}>{W.takeOwnership}</a></span></li></ul></article>
      <article class="card pillar"><h3>Breaking-change impact</h3>{#if FDc.state !== 'known' && FDc.state !== 'loading'}<p class="big">Pacto reads no delivery engine here, so what waits at the gate is unknown.</p>{:else}<p class="big"><b><FactFig f={FDc} /></b> wait at a gate.</p>{/if}
        <ul class="rows"><li><span class="t1"><FactFig f={FOr} /> out of range</span><span class="r"><a href={lensHref('problems')}>See them</a></span></li><li><span class="t1">A change you plan</span><span class="r"><Act action={ownWant('request', 'a change')} href={builderHref()} title="Plan the change in the builder: its review says who it breaks">Who breaks</Act></span></li>{#if oor}<li><span class="t1">contract {oor}</span><span class="r"><a href="#/services/{encodeURIComponent(oor)}/changes">Compare revisions</a></span></li>{/if}{#if ext}<li><span class="t1">{ext.label}</span><span class="r"><a href={ext.href + '/changes'}>Impact of a change</a></span></li>{/if}</ul></article>
      <article class="card pillar"><h3>Delivery and platform</h3>{#if FMy.state !== 'known' && FMy.state !== 'loading'}<p class="big">The decisions are unknown.</p>{:else}<p class="big"><b><FactFig f={FMy} /></b> for you · <b><FactFig f={FMv} /></b> moving</p>{/if}
        <ul class="rows">{#if decs[0]}<li><span class="t1">{decs[0].title}</span><span class="r"><Act action={{ ref: objRef('service', decs[0].service), verb: 'decide', what: decs[0].title }} href="#/delivery">Decide in Delivery</Act></span></li>{/if}<li><span class="t1">Offerings Pacto found running, not accepted yet</span><span class="r"><Act action={{ ref: PLATFORM_REF, verb: 'publish', what: 'the offerings Pacto found running' }} href="#/build/catalog?open=bring-in">Review</Act></span></li>{#if pendingCluster}<li><span class="t1">Member cluster {pendingCluster} is pending</span><span class="r"><Act action={{ ref: objRef('cluster', pendingCluster), verb: 'decide', what: `the join of ${pendingCluster}` }} href="#/sources/add-cluster?cl={encodeURIComponent(pendingCluster)}">Approve</Act></span></li>{/if}</ul></article>
    </div>
  </section>
  <details class="md"><summary>More details</summary>
    <div class="grid">
      <div class="card"><h3>Where</h3><p {...figAttrs('clusters.members')} data-fig-value={CM.state === 'known' ? CM.total : undefined} class="more">{#if cl}{cl.hub ? `Hub ${cl.hub}` : 'No hub'}{#if CM.state === 'known' && CM.total}{' '}and <FactFig f={CM} bare /> member {CM.total === 1 ? 'cluster' : 'clusters'}{/if}.{:else}Pacto reads no cluster list here, so where it runs is unknown.{/if}</p></div>
      <div class="card"><h3>Domains</h3><p class="more"><a href="#/?group=domain">See every domain on Home</a></p></div>
      <div class="card"><h3>Operational health</h3><p {...figAttrs('findings.health')} class="more"><FactFig f={FHe} />.</p></div>
      <div class="card"><h3>Ownership and readiness</h3><p class="more"><a href="#/?group=team">Browse teams on Home</a></p></div>
    </div>
  </details>
</div>
