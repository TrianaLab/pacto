<script lang="ts">
  // viewRequest() (#600 M16 phase 10): Request is two ChangeFlow screens. The first picks the service (the field starts empty
  // and focused, your services first; one that already uses the offering is told the request changes its settings), the
  // environments and the values, each value with a 'Different value in prod?' link that opens that environment's own
  // values. Next plans the change to the service's contract (pacto_edit's arguments, requestEdit) and the second screen is
  // Review and publish: one plain sentence, the YAML folded, then Request <noun>. The result has its own address,
  // #/offerings/requests/<service>.<offering>, which follows it from Requested to Ready. Values are SchemaForm over the
  // offering's input_schema, judged by POST /api/block/check, never by this page.
  import { untrack } from 'svelte';
  import NotFound from '../../kit/NotFound.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import SchemaForm, { valuesOf, type JsonSchema } from '../../kit/SchemaForm.svelte';
  import Lbx from '../../kit/Lbx.svelte';
  import { latest } from '../../kit/resource.svelte.ts';
  import { lbxSummary, fmt, plural, detailHref } from '../../kit/kit.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { checkValues, configsOf, inputSchemaOf, requestEdit, requestSentence, requestResultHref, serviceChoices, serviceEnvs, teamOf, usersOf, type Off, type SvcChoice, type SvcEnv } from '../../data/api/offerings.ts';
  import type { Route } from '../../router.ts';

  let { off, name, route }: { off: Off | null; name: string; route: Route } = $props();
  // the service: the address's (Request a resource on a service page), else empty for the person to pick
  let svc = $state(untrack(() => route.query.get('for') ?? route.query.get('svc') ?? ''));
  let svcIn = $state<HTMLInputElement>();
  $effect(() => { if (svcIn && !svc) untrack(() => svcIn?.focus()); });
  // the field's suggestions, read again as the person types; a late answer for an older prefix is dropped
  let svcs = $state<SvcChoice[] & { total?: number; mineTotal?: number }>([]);
  let sseq = 0;
  async function suggest(text: string) {
    const my = ++sseq;
    const l = await serviceChoices(text).catch(() => null);
    if (my !== sseq || !l) return;
    svcs = l;
    if (svcIn && document.activeElement === svcIn) queueMicrotask(() => svcIn?.dispatchEvent(new FocusEvent('focus')));
  }
  $effect(() => { untrack(() => suggest(svc)); });
  const pick = (v: string) => { svc = v.trim(); flow.reset(); };

  // whether the service uses the offering already: the request then changes its settings
  const usersR = latest(() => (off && svc ? usersOf(off.key) : null), () => `${off?.key ?? ''}#${svc}`);
  const already = $derived(!!svc && !!usersR.value?.some((u) => u.n === svc));

  // the environments the service is declared or placed in, staging picked first (else the first)
  const envQ = $derived(route.query.get('env') || '');
  const envsR = latest<SvcEnv[] | null>(() => (svc ? serviceEnvs(svc) : null), () => svc);
  const envs = $derived(envsR.value);
  const picked = $derived.by(() => {
    if (!envs?.length) return [];
    const want = envQ === 'all' ? envs : envs.filter((e) => envQ.split(',').includes(e.name));
    return want.length ? want : [envs.find((e) => e.name === 'staging') ?? envs[0]];
  });

  // the values set once, then each environment opened by 'Different value in <env>?' with its own
  const cfgs = $derived(off ? configsOf(off).map((c) => ({ ...c, schema: inputSchemaOf(c.tune) as JsonSchema })) : []);
  // a value the server's snippet proposes (one its schema accepts) starts the form, so the request can pass untouched
  const proposed = (k: string) => { for (const c of off?.snippet?.entries?.configurations ?? []) { const v = k.split('.').reduce<unknown>((o, x) => (o && typeof o === 'object' ? (o as Record<string, unknown>)[x] : undefined), c.values); if (v != null && typeof v !== 'object') return String(v); } return undefined; };
  let vals = $state<Record<string, string>>(untrack(() => Object.fromEntries((off?.tune ?? []).flatMap((t) => { const v = proposed(t.k); return v == null ? [] : [[t.k, v]]; }))));
  let ev = $state<Record<string, Record<string, string>>>({});
  const differ = (e: string) => { if (!ev[e]) ev[e] = { ...vals }; flow.reset(); };
  const tunable = (s: JsonSchema) => s['x-pacto-tier'] === 'tunable';
  // what one environment sets for a configuration: its tunable values that differ from the values set once
  const envValues = (c: (typeof cfgs)[number], e: string) => valuesOf(c.schema, Object.fromEntries(c.tune.flatMap((t) => { const v = ev[e]?.[t.k]; return v == null || v === (vals[t.k] ?? t.def ?? '') || (t.p && t.p.tier !== 'tunable') || t.p?.sensitive ? [] : [[t.k, v]]; })));
  const checker = (ref: string) => (ref ? (values: Record<string, unknown>) => checkValues(ref, values) : null);
  const envList = $derived(picked.map((e) => ({ name: e.name, file: e.file, added: e.added, values: Object.fromEntries(cfgs.filter((c) => c.name && ev[e.name]).map((c) => [c.name, envValues(c, e.name)]).filter(([, v]) => Object.keys(v as object).length)) })));

  const flow = createBlockFlow(() => (off && svc ? [{ kind: 'service', name: svc, edit: requestEdit(off, $state.snapshot(vals), $state.snapshot(envList), already) }] : []));
  const sentences = $derived<Sentence[]>(off && svc ? [{ text: requestSentence(svc, off, vals, picked.map((e) => e.name), already) }] : []);
  // the noun on the publish button: what the offering gives, by its interface's category, else its name
  const noun = $derived(off?.cat || off?.n || '');
  // once the request is written, its result has its own address
  $effect(() => { const p = flow.published[0]; if (p && off) untrack(() => (location.hash = requestResultHref(svc, off.n, p.ref, !!p.draft, already))); });
</script>

{#snippet diff(k: string, s: JsonSchema)}{#if tunable(s) && picked.length > 1}{#each picked.filter((e) => !ev[e.name]) as e (e.name)}<button type="button" class="linkb" data-differ="{e.name}:{k}" onclick={() => differ(e.name)}>Different value in {e.name}?</button>{' '}{/each}{/if}{/snippet}
{#snippet form()}
  <form class="form" data-ciform="1" onsubmit={(e) => e.preventDefault()}>
    <label class="fld"><span>Service</span><input name="svc" list="rq-svcs" value={svc} autocomplete="off" bind:this={svcIn} oninput={(e) => suggest((e.target as HTMLInputElement).value)} onchange={(e) => pick((e.target as HTMLInputElement).value)}><small>{svcs.mineTotal != null ? `Your teams' ${plural(svcs.mineTotal, 'service')} first` : 'Your services first'}{#if (svcs.total ?? 0) > svcs.length}. Showing {svcs.length} of {fmt(svcs.total!)}: type to narrow{/if}</small><datalist id="rq-svcs">{#each svcs as c (c.n)}<option value={c.n}>{c.team}</option>{/each}</datalist></label>
    {#if already}<p class="callout" role="status" data-already="1">{svc} already uses {off!.n}: this request changes its settings.</p>{/if}
    {#if svc && envs?.length}<div class="fld ci-envs"><span>Environments</span><Lbx id="rq-env" key="env" label="Environments" multi ph="Find an environment" all="Every environment ({envs.length})" allV="all" sel={envQ === 'all' ? ['all'] : picked.map((e) => e.name)} groups={[['', envs.map((e) => [e.name, e.name])]]}>{#snippet sum()}Environments: <b>{lbxSummary(picked.map((e) => e.name))}</b>{/snippet}</Lbx></div>
    {:else if svc}<p class="more" role="status">{envs === null ? `Pacto could not read ${svc}'s environments, so the values apply wherever it runs.` : envs === undefined ? `Pacto is reading ${svc}'s environments…` : 'The values apply wherever the service runs.'}</p>{/if}
    {#each cfgs as c (c.name)}<SchemaForm schema={c.schema} bind:vals proposed check={checker(c.ref)} onset={() => flow.reset()} after={diff} unchecked="The offering names no pinned reference here, so Pacto cannot check these values: they are not checked." />{/each}
    {#each picked as e (e.name)}{#if ev[e.name]}{#each cfgs as c (c.name)}<SchemaForm schema={c.schema} env={e.name} bind:vals={ev[e.name]} check={null} name={(k) => `e.${e.name}.${k}`} onset={() => flow.reset()} unchecked="Pacto checks these values when it plans the request." />{/each}{/if}{/each}
  </form>
{/snippet}

{#if !off}
  <NotFound kind="Offering" {name} back={['Offerings', '#/offerings']} />
{:else}
  <Crumb parts={[['Offerings', '#/offerings'], [off.n, detailHref('off', off.n)], ['Request']]} />
  <PageHeader title="Request {off.n}" />
  {#if !off.requestable}<div class="callout warn" role="alert"><b>{off.n} is not available to you.</b> {off.prov === 'inferred' ? 'It was found running and is not offered yet: the platform team reviews it first.' : `Ask ${teamOf(off)} for access.`} <a href={detailHref('off', off.n)}>Open {off.n}</a></div>
  {:else}<ChangeFlow {flow} kind="service" name={svc || 'the service'} home={svc ? detailHref('svc', svc) : '#/offerings'} {sentences} edit={form} request next="Next" what={noun} />{/if}
  <Cli s="pacto block plan service/{svc || '<service>'} --set add_configuration_refs=…" mcp="pacto_block_plan" />
{/if}
