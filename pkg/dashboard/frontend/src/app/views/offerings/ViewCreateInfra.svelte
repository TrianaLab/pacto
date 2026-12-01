<script lang="ts">
  // The mockup's viewCreateInfra() as it ships (its later "one consumer path" form): use an offering in a service, step
  // by step. Picking the offering and its closed parameters come from the catalog: the service field suggests the
  // services a person may request for, and every parameter is a control within its schema field, checked as the server
  // checks it (the refusal code shows inline). Review the change previews the contract change from the server's snippet
  // with those values; the impact, publishing the request and what follows arrive with the platform builder's plan
  // (510-S10), so those steps say so and nothing is written. The Code view holds the snippet the server writes.
  import { untrack } from 'svelte';
  import Fig from '../../kit/Fig.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import OffPicker from './OffPicker.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import { withQ, pathOf, detailHref, GLOSS } from '../../kit/kit.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import { lockedWhy, planPreview, refusalOf, serviceChoices, type Off, type SvcChoice, type Tune } from '../../data/api/offerings.ts';
  import type { Route } from '../../router.ts';

  let { off, offerings, name, route }: { off: Off | null; offerings: Off[]; name: string; route: Route } = $props();
  const CI2 = ['What', 'Choices', 'Review the change', 'Review the impact', 'Publish the request', 'Applied', 'Evidence'];
  const NEXT = [null, 'See the contract change', 'Preview the impact', 'Review the request', null, 'See evidence', null];
  const s = $derived(Math.min(6, Math.max(0, +(route.query.get('step') ?? '') || 0)));
  const svc = $derived(route.query.get('svc') || '');
  const code = $derived<CodeSpec | null>(off?.snippet ? { title: off.n, ref: off.snippet.ref, digest: off.snippet.digest, cmd: 'pacto fleet offerings --consumable', mcp: 'pacto_fleet_entities', files: [{ name: 'pacto.yaml', kind: 'what a service adds to its contract', text: off.snippet.yaml }] } : null);
  // a step's address from the route, so its link carries what the address holds now (svc, p.<path>), not what it held
  // when the link first rendered
  const stepHref = (i: number) => { const q = new URLSearchParams(route.query); q.set('step', String(i)); return `#${route.path}?${q}`; };
  const setSvc = (e: Event) => (location.hash = withQ(pathOf(), { svc: (e.target as HTMLInputElement).value.trim() }));

  // The service field's suggestions, read again as the person types; a late answer for an older prefix is dropped. When
  // the answer lands on a focused field, the popup opens again on it (enhanceDatalists reads the datalist on focus).
  let svcs = $state<SvcChoice[]>([]);
  let svcIn = $state<HTMLInputElement>();
  let sseq = 0;
  async function suggest(text: string) {
    const my = ++sseq;
    const l = await serviceChoices(text).catch(() => null);
    if (my !== sseq || !l) return;
    svcs = l;
    if (svcIn && document.activeElement === svcIn) queueMicrotask(() => svcIn?.dispatchEvent(new FocusEvent('focus')));
  }
  $effect(() => { if (s === 1) untrack(() => suggest(svc)); });

  // The values, one per parameter: from the address (p.<path>), the schema's default or, for a required range with none,
  // its minimum; an optional field with no default stays empty, so the request leaves it out. A value the schema accepts goes
  // into the address on change, so Review the change and a shared link carry it; a refused one stays here with its code.
  const qk = (t: Tune) => 'p.' + t.k;
  const start = (t: Tune, v: string | null) => v ?? t.def ?? (t.p?.required && t.range ? String(t.range[0]) : '');
  let vals = $state<Record<string, string>>(untrack(() => Object.fromEntries((off?.tune ?? []).map((t) => [t.k, start(t, route.query.get(qk(t)))]))));
  // an address that changes a value while the page stays mounted (a shared link, Back) sets it; a value only typed here
  // and refused stays until the address itself changes that parameter
  let seen: Record<string, string | null> = untrack(() => Object.fromEntries((off?.tune ?? []).map((t) => [t.k, route.query.get(qk(t))])));
  $effect(() => {
    for (const t of off?.tune ?? []) { const v = route.query.get(qk(t)); if (v !== seen[t.k]) { seen[t.k] = v; untrack(() => (vals[t.k] = start(t, v))); } }
  });
  const errs = $derived(Object.fromEntries((off?.tune ?? []).map((t) => [t.k, lockedWhy(t) ? null : refusalOf(t, vals[t.k] ?? '')])));
  const setVal = (t: Tune, v: string) => { vals[t.k] = v; if (!refusalOf(t, v)) location.hash = withQ(pathOf(), { [qk(t)]: v.trim() }); };
  const eid = (t: Tune) => 'ci-e-' + t.k.replace(/\W+/g, '-');
  const plan = $derived(off ? planPreview(off, vals) : '');
  const refused = $derived(Object.values(errs).filter((e) => e).length);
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
    <ol class="pipe" aria-label="Steps">{#each CI2 as l, i (i)}<li class={i < s ? 'done' : i === s ? 'cur' : ''} aria-current={i === s ? 'step' : undefined}>{#if i <= s}<a href={stepHref(i)}><span class="pn">{i < s ? '✓' : i + 1}</span><span>{l}</span></a>{:else}<span class="locked" aria-disabled="true"><span class="pn">{i + 1}</span><span>{l}</span></span>{/if}</li>{/each}</ol>
    <div class="ci-body">
      {#if s === 0}<OffPicker {offerings} {svc} />
      {:else if s === 1 && off}
        <form class="form" data-ciform="1" onsubmit={(e) => e.preventDefault()}><label class="fld"><span>For service</span><input name="svc" list="ci-svcs" value={svc} autocomplete="off" bind:this={svcIn} oninput={(e) => suggest((e.target as HTMLInputElement).value)} onchange={setSvc}><small>Your services first; any service you may change is accepted</small><datalist id="ci-svcs">{#each svcs as c (c.n)}<option value={c.n}>{c.team}</option>{/each}</datalist></label><p class="more">Environments arrive with the platform map: the values below apply wherever the service runs.</p><fieldset class="fld ci-envv"><legend>Values</legend>{#each off.tune as t (t.k)}{@const why = lockedWhy(t)}{@const er = errs[t.k]}{@const tier = t.p?.tier === 'contract' ? 'set once, the same in every environment' : ''}
          {#if why}<label class="fld"><span>🔒︎ {t.k}</span><input name={qk(t)} value="" placeholder="set by the platform" disabled aria-describedby={eid(t)}><small id={eid(t)}>Locked: {why}</small></label>
          {:else if t.kind === 'enum'}<label class="fld"><span>{t.k}</span><select name={qk(t)} value={vals[t.k]} aria-invalid={er ? 'true' : undefined} aria-describedby={eid(t)} onchange={(e) => setVal(t, (e.target as HTMLSelectElement).value)}>{#each t.vals ?? [] as x (x)}<option value={x}>{x}</option>{/each}</select><small id={eid(t)}>{tier}</small></label>
          {:else}<label class="fld"><span>{t.k}</span><input name={qk(t)} type={t.kind === 'range' || t.p?.type === 'integer' || t.p?.type === 'number' ? 'number' : 'text'} min={t.range?.[0] ?? t.p?.minimum} max={t.range?.[1] ?? t.p?.maximum} step={t.p?.type === 'integer' ? 1 : undefined} value={vals[t.k]} placeholder={t.kind === 'any' ? t.type : undefined} autocomplete="off" spellcheck="false" aria-invalid={er ? 'true' : undefined} aria-describedby={eid(t)} oninput={(e) => (vals[t.k] = (e.target as HTMLInputElement).value)} onchange={(e) => setVal(t, (e.target as HTMLInputElement).value)}><small id={eid(t)}>{#if t.range}{t.range[0]} to {t.range[1]}{tier ? '; ' : ''}{/if}{tier}</small></label>{/if}
          {#if er}<p class="ferr" role="alert" data-err={t.k}><b>{er.code}</b> {er.msg}</p>{/if}{/each}</fieldset></form><p class="more">Only the offering's parameters can be set; Pacto checks each value against the offering's schema, and anything else is refused.</p>
      {:else if s === 2 && off}
        {#if refused}<div class="callout warn" role="alert"><b>Fix {refused === 1 ? 'one value' : `${refused} values`} first.</b> <a href={stepHref(1)}>Back to the choices</a></div>
        {:else}<p class="lede">The request is a change to {svc || "the service"}'s own contract. Nothing exists until it passes the gate.</p>{#if plan}<pre class="code" data-plan="1">{`# pacto.yaml of ${svc || 'the service'}\n${plan}`}</pre>{:else}<p class="more">The provider of {off.n} writes no snippet, so Pacto cannot preview the change.</p>{/if}<p class="more">A preview, built from the snippet the server writes for {off.n}: this page writes nothing. Checking and publishing the request arrive with the platform builder's plan (510-S10).</p>{/if}
      {:else}
        <div class="empty" data-arrives="510-S10"><b>{CI2[s]} arrives with the platform builder's plan</b><span>You cannot plan, check or publish a request from this page yet. Add the snippet in Code to the service's contract: the change goes through the gate like any other contract change.</span></div>
      {/if}
    </div>
  </Fig>
  <div class="actions">{#if s > 0}<a class="btn" href={stepHref(s - 1)}>Back</a>{/if}{#if NEXT[s]}<a class="btn primary big" href={stepHref(s + 1)} data-cinext="1">{NEXT[s]}</a>{/if}</div>
  <Cli s="pacto fleet offerings --consumable" mcp="pacto_fleet_entities" />
{/if}
