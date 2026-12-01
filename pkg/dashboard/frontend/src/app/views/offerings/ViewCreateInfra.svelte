<script lang="ts">
  // The mockup's viewCreateInfra() as it ships (its later "one consumer path" form): use an offering in a service, step
  // by step. Picking the offering and reading its closed parameters come from the catalog; the contract change, its
  // impact, publishing the request and what follows arrive with the platform builder's plan (510-S10), so those steps
  // say so and nothing is pretended. The Code view holds the snippet the server writes for a service's contract.
  import Fig from '../../kit/Fig.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import OffPicker from './OffPicker.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import { withQ, pathOf, detailHref, GLOSS } from '../../kit/kit.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import type { Off } from '../../data/api/offerings.ts';
  import type { Route } from '../../router.ts';

  let { off, offerings, name, route }: { off: Off | null; offerings: Off[]; name: string; route: Route } = $props();
  const CI2 = ['What', 'Choices', 'Review the change', 'Review the impact', 'Publish the request', 'Applied', 'Evidence'];
  const NEXT = [null, 'See the contract change', 'Preview the impact', 'Review the request', null, 'See evidence', null];
  const s = $derived(Math.min(6, Math.max(0, +(route.query.get('step') ?? '') || 0)));
  const svc = $derived(route.query.get('svc') || '');
  const code = $derived<CodeSpec | null>(off?.snippet ? { title: off.n, ref: off.snippet.ref, digest: off.snippet.digest, cmd: 'pacto fleet offerings --consumable', mcp: 'pacto_fleet_entities', files: [{ name: 'pacto.yaml', kind: 'what a service adds to its contract', text: off.snippet.yaml }] } : null);
  const setSvc = (e: Event) => (location.hash = withQ(pathOf(), { svc: (e.target as HTMLInputElement).value.trim() }));
</script>

{#if !off && s > 0}
  <Crumb parts={[['Offerings', '#/offerings'], [name]]} />
  <div class="empty"><b>No offering named {name}</b><span>It is not in the catalog, or you cannot see it.</span><a class="btn" href="#/offerings">Back to Offerings</a></div>
{:else}
  {#if s === 0}<Crumb parts={svc ? [['Services', '#/services'], [svc, detailHref('svc', svc)], ['Use an offering']] : [['Services', '#/services'], ['Use an offering']]} />{:else if off}<Crumb parts={[['Offerings', '#/offerings'], [off.n, '#/offerings/' + encodeURIComponent(off.n)], ['Use in a service']]} />{/if}
  <PageHeader title={s === 0 || !off ? `Use an offering in ${svc || 'a service'}` : `Use ${off.n} in a service`} code={s === 0 ? null : code} />
  <BuiltBy />
  <p class="purpose">A <Term k="claim" text="claim" /> adds the offering to the service's contract, pinned by <span title={GLOSS.digest[1]}>digest</span>, and goes through the same lifecycle.</p>
  <Fig question="Where is this request on its way to a running resource?" answer="Step {s + 1} of {CI2.length}: {CI2[s]}. Later steps open once this one passes." key={false}>
    <ol class="pipe" aria-label="Steps">{#each CI2 as l, i (i)}<li class={i < s ? 'done' : i === s ? 'cur' : ''} aria-current={i === s ? 'step' : undefined}>{#if i <= s}<a href={withQ(pathOf(), { step: i })}><span class="pn">{i < s ? '✓' : i + 1}</span><span>{l}</span></a>{:else}<span class="locked" aria-disabled="true"><span class="pn">{i + 1}</span><span>{l}</span></span>{/if}</li>{/each}</ol>
    <div class="ci-body">
      {#if s === 0}<OffPicker {offerings} {svc} />
      {:else if s === 1 && off}
        <form class="form" data-ciform="1" onsubmit={(e) => e.preventDefault()}><label class="fld"><span>For service</span><input name="svc" value={svc} autocomplete="off" onchange={setSvc}><small>Any service you may change is accepted</small></label><p class="more">Environments arrive with the platform map: the values below apply wherever the service runs.</p><fieldset class="fld ci-envv"><legend>Values</legend>{#each off.tune as t (t.k)}{#if t.kind === 'enum'}<label class="fld"><span>{t.k}</span><select disabled>{#each t.vals ?? [] as x (x)}<option selected={x === t.def}>{x}</option>{/each}</select></label>{:else if t.kind === 'range' && t.range}<label class="fld"><span>{t.k}</span><input type="number" min={t.range[0]} max={t.range[1]} value={t.def ?? t.range[0]} disabled><small>{t.range[0]} to {t.range[1]}</small></label>{:else}<label class="fld"><span>{t.k}</span><input value={t.def ?? ''} placeholder={t.type} disabled></label>{/if}{/each}</fieldset></form><p class="more">Only the offering's parameters can be set. Setting them here arrives with the platform builder's plan; until then, add the snippet in Code to the service's contract.</p>
      {:else}
        <div class="empty" data-arrives="510-S10"><b>{CI2[s]} arrives with the platform builder's plan</b><span>You cannot plan, check or publish a request from this page yet. Add the snippet in Code to the service's contract: the change goes through the gate like any other contract change.</span></div>
      {/if}
    </div>
  </Fig>
  <div class="actions">{#if s > 0}<a class="btn" href={withQ(pathOf(), { step: s - 1 })}>Back</a>{/if}{#if NEXT[s]}<a class="btn primary big" href={withQ(pathOf(), { step: s + 1 })} data-cinext="1">{NEXT[s]}</a>{/if}</div>
  <Cli s="pacto fleet offerings --consumable" mcp="pacto_fleet_entities" />
{/if}
