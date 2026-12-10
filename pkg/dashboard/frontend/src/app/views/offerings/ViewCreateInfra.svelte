<script lang="ts">
  import { latest } from '../../kit/resource.svelte.ts';
  // The mockup's viewCreateInfra() as it ships (its later "one consumer path" form): use an offering in a service, step
  // by step. Picking the offering and its closed parameters come from the catalog: the service field suggests the
  // services a person may request for, and every parameter is a control within its schema field, checked as the server
  // checks it (the refusal code shows inline). Review the change previews the contract change from the server's snippet
  // with those values. The request is a change to the service's own contract, so its owners publish it as they publish
  // any contract change (the gate checks it): Review the impact says what the change touches, Publish the request hands
  // over the exact change, and Applied and Evidence read the fleet for the service using the offering and its state,
  // unknown until Pacto reads it. The values are SchemaForm over the offering's input_schema: POST /api/block/check judges
  // them, never this page (M10b).
  import { untrack } from 'svelte';
  import Fig from '../../kit/Fig.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Term from '../../kit/Term.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import OffPicker from './OffPicker.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import SchemaForm, { valuesOf } from '../../kit/SchemaForm.svelte';
  import Lbx from '../../kit/Lbx.svelte';
  import { withQ, pathOf, detailHref, GLOSS, lbxSummary, fmt } from '../../kit/kit.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import Sw from '../../kit/Sw.svelte';
  import { checkValues, configsOf, offeringCode, inputSchemaOf, planPreview, serviceChoices, serviceEnvs, usersOf, type Off, type PickPage, type SvcChoice, type SvcEnv, type Tune } from '../../data/api/offerings.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { copyText, openDialog, closeDialog } from '../../ui.svelte.ts';
  import type { Route } from '../../router.ts';

  let { off, picker, name, route }: { off: Off | null; picker: PickPage | null; name: string; route: Route } = $props();
  const CI2 = ['What', 'Choices', 'Review the change', 'Review the impact', 'Publish the request', 'Applied', 'Evidence'];
  const NEXT = [null, 'See the contract change', 'Preview the impact', 'Review the request', null, 'See evidence', null];
  // the service the request is for: the address's, else the first choice (yours first), as the mockup starts on one
  let mineFirst = $state('');
  $effect(() => { if (!route.query.get('svc')) untrack(() => serviceChoices('').then((l) => (mineFirst = l[0]?.n ?? ''), () => {})); });
  const svc = $derived(route.query.get('svc') || mineFirst);
  // the step the address asks for, held at Choices until a service is named and the offering is one you may consume, so
  // the stepper never ticks a step that did not pass
  const s = $derived.by(() => { const want = Math.min(6, Math.max(0, +(route.query.get('step') ?? '') || 0)); return want > 1 && (!svc || !off?.requestable) ? 1 : want; });
  const code = $derived<CodeSpec | null>(off?.snippet ? offeringCode(off, off.decl, 'pacto fleet offerings --consumable', 'pacto_fleet_entities') : null);
  // a step's address from the route, so its link carries what the address holds now (svc, p.<path>), not what it held
  // when the link first rendered
  const stepHref = (i: number) => { const q = new URLSearchParams(route.query); q.set('step', String(i)); if (svc && i > 0) q.set('svc', svc); return `#${route.path}?${q}`; };
  const setSvc = (e: Event) => (location.hash = withQ(pathOf(), { svc: (e.target as HTMLInputElement).value.trim() }));

  // The service field's suggestions, read again as the person types; a late answer for an older prefix is dropped. When
  // the answer lands on a focused field, the popup opens again on it (enhanceDatalists reads the datalist on focus).
  let svcs = $state<SvcChoice[] & { total?: number }>([]);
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

  // The values, one per parameter, from the address (p.<path>); the form starts an empty one at its schema default. A value
  // goes into the address on change, so Review the change and a shared link carry it, and the check judges it there too.
  const qk = (t: Tune) => 'p.' + t.k;
  // A required value the address does not set starts at the one the server's snippet proposes (a value its schema
  // accepts), so the request can pass without the person typing what the offering already suggests.
  const proposed = (k: string) => { for (const c of off?.snippet?.entries?.configurations ?? []) { const v = k.split('.').reduce<unknown>((o, x) => (o && typeof o === 'object' ? (o as Record<string, unknown>)[x] : undefined), c.values); if (v != null && typeof v !== 'object') return String(v); } return undefined; };
  let vals = $state<Record<string, string>>(untrack(() => Object.fromEntries((off?.tune ?? []).flatMap((t) => { const v = route.query.get(qk(t)) ?? proposed(t.k); return v == null ? [] : [[t.k, v]]; }))));
  // an address that changes a value while the page stays mounted (a shared link, Back) sets it
  let seen: Record<string, string | null> = untrack(() => Object.fromEntries((off?.tune ?? []).map((t) => [t.k, route.query.get(qk(t))])));
  $effect(() => {
    for (const t of off?.tune ?? []) { const v = route.query.get(qk(t)); if (v !== seen[t.k]) { seen[t.k] = v; if (v != null) untrack(() => (vals[t.k] = v)); } }
  });
  const setVal = (k: string, v: string) => (location.hash = withQ(pathOf(), { ['p.' + k]: v.trim() }));
  const cfgs = $derived(off ? configsOf(off).map((c) => ({ ...c, schema: inputSchemaOf(c.tune) })) : []);
  const checker = (ref: string) => (ref ? (values: Record<string, unknown>) => checkValues(ref, values) : null);
  // The mockup's Environments picker: the environments the service is declared or placed in, staging first picked as the
  // mockup's is (else the first). The values above are set once for all of them; each one picked gets its own form
  // ("Values in <env>"), whose tunable values go to the values file its environments[] entry names (e.<env>.<path> in the
  // address). A service in no environment keeps one set of values for wherever it runs.
  const envQ = $derived(route.query.get('env') || '');
  const envsRead = latest<SvcEnv[] | null>(() => (svc ? serviceEnvs(svc) : null), () => svc);
  const envs = $derived(envsRead.value);
  const picked = $derived.by(() => {
    if (!envs?.length) return [];
    const want = envQ === 'all' ? envs : envs.filter((e) => envQ.split(',').includes(e.name));
    return want.length ? want : [envs.find((e) => e.name === 'staging') ?? envs[0]];
  });
  const ek = (e: string, k: string) => `e.${e}.${k}`;
  // an environment's form starts from the values set once, then what the address sets for it
  let ev = $state<Record<string, Record<string, string>>>({});
  $effect(() => {
    for (const e of picked) if (!ev[e.name]) untrack(() => { ev[e.name] = { ...vals, ...Object.fromEntries((off?.tune ?? []).flatMap((t) => { const v = route.query.get(ek(e.name, t.k)); return v == null ? [] : [[t.k, v]]; })) }; });
  });
  const setEnvVal = (e: string, k: string, v: string) => (location.hash = withQ(pathOf(), { [ek(e, k)]: v.trim() }));
  // what one environment sets for a configuration: its tunable values that differ from the value set once (a
  // contract-tier value is set once, and one left alone is the one set once)
  const envValues = (c: (typeof cfgs)[number], e: string) => valuesOf(c.schema, Object.fromEntries(c.tune.flatMap((t) => { const v = ev[e]?.[t.k]; return v == null || v === (vals[t.k] ?? t.def ?? '') || (t.p && t.p.tier !== 'tunable') || t.p?.sensitive ? [] : [[t.k, v]]; })));
  const onceOf = (c: (typeof cfgs)[number], held: Record<string, string>) => valuesOf(c.schema, { ...Object.fromEntries(c.tune.flatMap((t) => (t.def == null ? [] : [[t.k, t.def]]))), ...held });
  const envChecker = (c: (typeof cfgs)[number], e: string) => (c.ref ? () => checkValues(c.ref, onceOf(c, vals), { [e]: envValues(c, e) }) : null);
  const plan = $derived(off ? planPreview(off, vals, picked.map((e) => ({ name: e.name, file: e.file, added: e.added, values: Object.fromEntries(cfgs.filter((c) => c.name).map((c) => [c.name, envValues(c, e.name)]).filter(([, v]) => Object.keys(v).length)) }))) : '');
  // Review the change asks the check once for the values the address holds: refused counts what it answered, null when no
  // check ran (the values are then not checked, never fine)
  // the check runs again only when the step, the environments picked or the configurations' references change: a read
  // that lands later rebuilds those lists with the same contents, and restarting the check then left a slow page checking
  const checkKey = $derived(`${s}|${picked.map((e) => e.name).join(',')}|${cfgs.map((c) => c.ref).join(',')}`);
  const refusedR = latest(() => {
    void checkKey;
    return untrack(() => {
      if (s !== 2 && s !== 3) return null;
      const held = vals, at = picked;
      const runs = cfgs.map((c) => (c.ref ? checkValues(c.ref, onceOf(c, held), at.length ? Object.fromEntries(at.map((e) => [e.name, envValues(c, e.name)])) : undefined) : Promise.reject(new Error('no pinned reference'))));
      return Promise.all(runs).then((r) => r.flat().length);
    });
  }, () => checkKey);
  const refused = $derived<number | null | undefined>(refusedR.error !== undefined ? null : refusedR.value);
  // Applied and Evidence: the offering's users read again from the fleet, the service among them in its state; Check
  // again reads once more
  let again = $state(0);
  const usersR = latest(() => ((s === 5 || s === 6) && off ? usersOf(off.key).then((u) => u ?? null) : null), () => `${off?.key ?? ''}#${again}`);
  const users = $derived(usersR.value);
  const readUsers = () => again++;
  const mine = $derived(users?.find((u) => u.n === svc));
  const already = $derived(!!off?.cs?.some((u) => u.n === svc));
  const team = $derived(svcs.find((c) => c.n === svc)?.team || '');
  // forward is refused until the request can pass: a service named, no value refused, an offering you may consume
  const blocked = $derived(s >= 1 && (!off?.requestable || (s <= 3 && (!svc || !!refused))));
  // Publish the request: the change and an agent path to prepare it. A service's contract change is published from its
  // folder by its owners (block.LifecycleFromFolder), so the page hands it over instead of publishing it
  const envWord = $derived(picked.length ? picked.map((e) => e.name).join(' and ') : 'every environment');
  const params = (h: Record<string, string>) => (off?.tune ?? []).flatMap((t) => { const v = h[t.k] ?? t.def; return v == null || v === '' || t.p?.sensitive ? [] : [`${t.k}: ${v}`]; }).join(', ') || 'the defaults';
  const reqAp = $derived(off ? promptOf({ kind: 'request', name: `${off.n} for ${svc || 'the service'}`, goal: `Apply ${off.n} for ${svc || 'the service'} in ${envWord}`, cmd: 'pacto publish', mcp: 'pacto_edit', ev: [`values: ${params(vals)}`, `environments: ${envWord}`, plan ? `the change:\n${plan}` : null], steps: [`Add the change to ${svc || 'the service'}'s pacto.yaml (pacto_edit).`, 'Run pacto check and fix what it refuses.', 'Stop before publishing: a person publishes the change.'], person: true, personAct: `publish ${svc || 'the service'} with ${off.n}` }) : null);
  // the agent path of the step's next action: what the step checks, for an agent that prepares it and stops before publishing
  const nextAp = $derived(off && (s === 2 || s === 3) ? promptOf({ kind: 'offerings', name: off.n, goal: `${NEXT[s]} for offerings ${off.n}`, cmd: `pacto block plan service/${svc || '<service>'}`, mcp: 'pacto_block_plan {kind: service}', ev: [`service: ${svc || 'not named yet'}`, `values: ${params(vals)}`, `environments: ${envWord}`], steps: s === 2 ? ['Plan the change to the service contract (pacto_block_plan) and read what it touches.', 'Report every consumer the change affects.', 'Stop before publishing: a person publishes the change.'] : ['Read the change and the check of every value.', 'Name who may publish it (the service owners).', 'Stop before publishing: a person publishes the change.'] }) : null);
  // the labels Pacto writes on what the request creates (block.Labels and block.Annotations)
  const lblYaml = (e: string) => `labels:\n  app.kubernetes.io/managed-by: pacto\n  pacto.trianalab.io/block: ${off?.n ?? ''}\n  pacto.trianalab.io/block-version: ${off?.v ?? ''}\n  pacto.trianalab.io/service: ${svc || '<service>'}\n  pacto.trianalab.io/environment: ${e || '<environment>'}\nannotations:\n  pacto.trianalab.io/source: ${off?.snippet?.ref ?? '<reference>'}@${off?.snippet?.digest ?? '<digest>'}`;
  // Request: the exact change, copied for the owners who publish it; Apply copies it and moves on to Applied
  const request = () => { copyText(plan, `Copied the change for ${svc}'s owners to publish`); closeDialog(); location.hash = stepHref(5); };
  const STW: Record<string, string> = { ok: 'compliant', err: 'not compliant', warn: 'warning', unknown: 'Unknown', reference: 'not evaluated' };
</script>

{#snippet reqDlg()}<h2 tabindex="-1">Apply: {off?.n} for {svc} in {envWord}</h2><h3 class="h4">What will happen</h3><p class="more">The change to {svc}'s contract, as its owners publish it. Pacto copies it for them; nothing is published from this page.</p>{#if plan}<pre class="code" data-plan="1">{`# pacto.yaml of ${svc}\n${plan}`}</pre>{/if}<div class="actions"><button type="button" class="btn primary" data-ci-apply="1" onclick={request}>Apply</button><button type="button" class="btn" data-dclose="1">Cancel</button></div>{/snippet}

{#if !off && s > 0}
  <Crumb parts={[['Offerings', '#/offerings'], [name]]} />
  <div class="empty"><b>No offering named {name}</b><span>It is not in the catalog, or you cannot see it.</span> <a class="btn" href="#/offerings">Back to Offerings</a></div>
{:else}
  {#if s === 0}<Crumb parts={svc ? [['Services', '#/services'], [svc, detailHref('svc', svc)], ['Use an offering']] : [['Services', '#/services'], ['Use an offering']]} />{:else if off}<Crumb parts={[['Offerings', '#/offerings'], [off.n, '#/offerings/' + encodeURIComponent(off.n)], ['Use in a service']]} />{/if}
  <PageHeader title={s === 0 || !off ? `Use an offering in ${svc || 'a service'}` : `Use ${off.n} in a service`} {code} />
  <BuiltBy />
  <p class="purpose">A <Term k="claim" text="claim" /> adds the offering to the service's contract, pinned by <span title={GLOSS.digest[1]}>digest</span>, and goes through the same lifecycle.</p>
  <Fig question="Where is this request on its way to a running resource?" answer="Step {s + 1} of {CI2.length}: {CI2[s]}. Later steps open once this one passes." key={false}>
    <ol class="pipe" aria-label="Steps">{#each CI2 as l, i (i)}<li class={i < s ? 'done' : i === s ? 'cur' : ''} aria-current={i === s ? 'step' : undefined}>{#if i <= s}<a href={stepHref(i)}><span class="pn">{i < s ? '✓' : i + 1}</span><span>{l}</span></a>{:else}<span class="locked" aria-disabled="true"><span class="pn">{i + 1}</span><span>{l}</span></span>{/if}</li>{/each}</ol>
    <div class="ci-body">
      {#if s === 0}<OffPicker offerings={picker?.offerings ?? []} total={picker?.total ?? 0} page={picker?.page ?? 1} {svc} />
      {:else if s >= 1 && off && !off.requestable}
        <div class="callout warn" role="alert"><b>You cannot request {off.n}.</b> {off.prov === 'inferred' ? 'It was found running and is not accepted yet: the platform team reviews it first.' : 'It is not accepted for you, or it declares no parameters a team may set.'} <a href="#/offerings/{encodeURIComponent(off.n)}">Open {off.n}</a></div>
      {:else if s === 1 && off}
        <form class="form" data-ciform="1" onsubmit={(e) => e.preventDefault()}><label class="fld"><span>For service</span><input name="svc" list="ci-svcs" value={svc} autocomplete="off" bind:this={svcIn} oninput={(e) => suggest((e.target as HTMLInputElement).value)} onchange={setSvc}><small>Your services first; any service you may change is accepted{#if (svcs.total ?? 0) > svcs.length}. Showing {svcs.length} of {fmt(svcs.total!)}: type to narrow{/if}</small><datalist id="ci-svcs">{#each svcs as c (c.n)}<option value={c.n}>{c.team}</option>{/each}</datalist></label>{#if svc && envs?.length}<div class="fld ci-envs"><span>Environments</span><Lbx id="ci-env" key="env" label="Environments" multi ph="Find an environment" all="Every environment ({envs.length})" allV="all" sel={envQ === 'all' ? ['all'] : picked.map((e) => e.name)} groups={[['', envs.map((e) => [e.name, e.name])]]}>{#snippet sum()}Environments: <b>{lbxSummary(picked.map((e) => e.name))}</b>{/snippet}</Lbx><small>Only where {svc} is declared or placed along its ladder; one request, values per environment</small></div>
          {:else}<p class="more" role="status">{!svc || envs?.length === 0 ? 'The values below apply wherever the service runs.' : envs === null ? `Pacto could not read ${svc}'s environments, so the values below apply wherever it runs.` : `Pacto is reading ${svc}'s environments…`}</p>{/if}{#each cfgs as c (c.name)}<SchemaForm schema={c.schema} bind:vals check={checker(c.ref)} onset={setVal} unchecked="The offering names no pinned reference here, so Pacto cannot check these values: they are not checked." />{/each}
          {#each picked as e (e.name)}{#if ev[e.name]}{#each cfgs as c (c.name)}<SchemaForm schema={c.schema} env={e.name} bind:vals={ev[e.name]} check={envChecker(c, e.name)} name={(k) => ek(e.name, k)} onset={(k, v) => setEnvVal(e.name, k, v)} unchecked="The offering names no pinned reference here, so Pacto cannot check these values: they are not checked." />{/each}{/if}{/each}</form><p class="more">Only the offering's parameters can be set; Pacto checks each value against the offering's <Term k="schema" text="schema" />, and anything else is refused.</p>
      {:else if s === 2 && off}
        {#if refused}<div class="callout warn" role="alert"><b>Fix {refused === 1 ? 'one value' : `${refused} values`} first.</b> <a href={stepHref(1)}>Back to the choices</a></div>
        {:else}{#if refused === null}<p class="more" role="status" data-checked="0">Pacto could not check these values, so they are not checked.</p>{/if}<p class="lede">The request is a change to {svc || "the service"}'s own contract. Nothing exists until it passes the gate.</p>{#if plan}<pre class="code" data-plan="1">{`# pacto.yaml of ${svc || 'the service'}\n${plan}`}</pre>{:else}<p class="more">The provider of {off.n} writes no snippet, so Pacto cannot preview the change.</p>{/if}<p class="more">A preview, built from the snippet the server writes for {off.n}. Nothing exists until it passes the gate.</p>
          <ul class="rows">{#each picked.length ? picked.map((e) => e.name) : [''] as e (e)}<li><span class="t1">create a {off.n} request {svc || 'the service'}{e ? `-${e}` : ''} <span class="more">the platform team <Term k="render" text="renders" /> it {e ? `in ${e}` : 'wherever the service runs'}</span></span><span class="s"><details class="lbl"><summary>labels</summary><pre class="code">{lblYaml(e)}</pre></details></span></li>{/each}</ul>{/if}
      {:else if s === 3 && off}
        {#if refused}<div class="callout warn" role="alert"><b>Fix {refused === 1 ? 'one value' : `${refused} values`} first.</b> <a href={stepHref(1)}>Back to the choices</a></div>
        {:else}<ul class="rows ci-impact">
          <li><span class="t1"><Sw status={refused === 0 ? 'ok' : 'unknown'} word={refused === 0 ? 'every value allowed' : refused === null ? 'not checked' : 'checking'} /> Offering schema</span><span class="s">{refused === 0 ? `Pacto checked each value against ${off.n}'s schema.` : refused === null ? 'Pacto could not check these values, so they are not checked.' : 'Pacto is checking the values.'}</span></li>
          <li><span class="t1"><Sw status="ok" word="adds a claim" /> {svc || 'The service'}'s contract</span><span class="s">{already ? `${svc} already uses ${off.n}: the change sets its values.` : `The change adds ${off.n} to its configurations and changes none of its interfaces.`}</span></li>
          <li><span class="t1"><Sw status="unknown" word="the gate decides" /> Who may publish</span><span class="s">{svc ? `${svc}'s owners${team ? ` (${team})` : ''} publish it as they publish any contract change; the gate checks it there.` : 'Pick the service first.'}</span></li>
        </ul>{/if}
      {:else if s === 4 && off}
        <dl class="kvg"><dt>Service</dt><dd>{svc}</dd><dt>Offering</dt><dd>{off.n} {off.v}</dd><dt>{picked.length > 1 ? 'Environments' : 'Environment'}</dt><dd>{envWord}</dd><dt>Parameters</dt><dd>{#if picked.length}{#each picked as e, i (e.name)}{#if i}<br>{/if}{e.name}: {params(ev[e.name] ?? vals)}{/each}{:else}{params(vals)}{/if}</dd><dt>Impact</dt><dd>{already ? `sets the values ${svc} already uses` : 'adds a claim; no interface changes'}</dd></dl>
        <p class="more">Requesting hands {svc || 'the service'}'s owners the exact change: they publish it signed as they publish any contract change and the gate checks it before it reaches an environment. From the service's folder: <span class="mono">pacto publish</span>.</p>
        <div class="actions"><button type="button" class="btn primary big" data-ci-request="1" disabled={!plan} onclick={() => openDialog({ kind: 'custom', label: `Apply: ${off.n} for ${svc} in ${envWord}`, body: reqDlg })}>Request</button>{#if reqAp}<AgentPrompt spec={reqAp} />{/if}</div>
      {:else if s === 5 && off}
        {#if users === undefined}<p class="more" role="status">Pacto is reading who uses {off.n}…</p>
        {:else if mine}<div class="gate"><Sw status="ok" word="applied" /><div><b>{svc} uses {off.n}.</b> Pacto read it in {svc}'s published contract.</div></div>
        {:else}<div class="gate"><Sw status="unknown" word="not seen yet" /><div><b>Pacto has not seen {svc || 'the service'} use {off.n} yet.</b> {users === null ? 'Pacto could not read who uses it, so this is unknown.' : 'It shows here once Pacto reads the published contract.'}</div></div><div class="actions"><button type="button" class="btn" onclick={readUsers}>Check again</button></div>{/if}
      {:else if s === 6 && off}
        {#if users === undefined}<p class="more" role="status">Pacto is reading {svc || 'the service'}'s state…</p>
        {:else if mine}<div class="gate"><Sw status={mine.st} word={STW[mine.st] ?? 'Unknown'} /><div><b>{svc} with {off.n} is {STW[mine.st] ?? 'Unknown'}.</b> {mine.st === 'unknown' ? 'No signed evidence says the resource is Ready yet: Ready means a signed report says so.' : `From ${svc}'s evidence, as Pacto last read it.`}</div></div><dl class="kv"><dt>Visible on</dt><dd><a href={detailHref('svc', svc)}>{svc}</a> under its resources, and on <a href={'#/offerings/' + encodeURIComponent(off.n)}>{off.n}</a></dd></dl>
        {:else}<div class="gate"><Sw status="unknown" word="Unknown" /><div><b>No evidence yet.</b> Pacto has not seen {svc || 'the service'} use {off.n}, so whether it is Ready is unknown.</div></div>{/if}
      {/if}
    </div>
  </Fig>
  <div class="actions">{#if s > 0}<a class="btn" href={stepHref(s - 1)}>Back</a>{/if}{#if NEXT[s]}<a class="btn primary big" href={stepHref(s + 1)} data-cinext="1" onclick={(e) => { if (blocked) e.preventDefault(); }} aria-disabled={blocked ? 'true' : undefined}>{NEXT[s]}</a>{#if nextAp}<AgentPrompt spec={nextAp} />{/if}{:else if s === 6 && svc}<a class="btn primary big" href={detailHref('svc', svc)}>Open {svc}</a>{/if}</div>
  <Cli s="pacto fleet offerings --consumable" mcp="pacto_fleet_entities" />
{/if}
