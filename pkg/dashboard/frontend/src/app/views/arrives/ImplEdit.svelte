<script lang="ts">
  import { possessive } from '../../kit/words.ts';
  import { samePerson } from '../../../lib/format.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { refusalOf } from '../../data/errors.ts';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import RefusalNote from '../../kit/Refusal.svelte';
  import Impl from '../offerings/Impl.svelte';
  // Build's How it is built of one offering (#600 M16 phase 13b-2): the read-only drawing (offerings/Impl) with its editors.
  // Change adapter plans the binding of one environment through POST /api/block/plan with the offering edit paths
  // (adapters.<env>.ref, or adapter for the default), the same call pacto block plan --set and pacto_block_plan make, and
  // publishes it signed by the person through the one Review and publish (kit/ChangeFlow, R5-04). The interface and each adapter carry their own actions here (CanonEdit).
  // Builder round 10 B6: the form is drawn from the picked adapter's input schema (its platform-owned fields, every
  // required one at once, a list as a list editor), the values it starts with are the binding's own, and a value the
  // new adapter does not take is removed by the plan (block.DropUndeclared), which lists each one. B7: Allowed cloud
  // accounts is the offering's allowedAccounts, planned the same way beside Change adapter.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural } from '../../kit/kit.ts';
  import { readBlock } from '../../data/builder/reads.ts';
  import { session } from '../../../lib/session.svelte.ts';
  import { blockedWhy, PLATFORM, objRef } from '../../data/builder/perm.ts';
  import { draftTitle, readDrafts } from '../../data/builder/drafts.ts';
  import { cached } from '../../data/core.ts';
  import { live } from '../../../lib/live.svelte.ts';
  import { proposalOf } from '../../kit/propose.ts';
  import Deltas from '../../kit/Deltas.svelte';
  import { planDeltas, planCode, type Delta } from '../../data/changeFlow.ts';
  import { knownAccounts, type KnownAccount } from '../../data/builder/reads.ts';
  import { movesSaid } from '../../data/builder/reads.ts';
  import { untrack } from 'svelte';
  import CanonEdit from './CanonEdit.svelte';
  import IfaceFields from './IfaceFields.svelte';
  import { adapterChoices, bindingEdit, bindingValues, platformFields, providedBy, scopeWords, choiceWord, confWords, type AdapterChoice, type Binding, type Implementation } from '../../data/builder/reads.ts';
  import PlanFields from '../../kit/PlanFields.svelte';
  import SchemaForm, { flat, valuesOf, labelOf, leaves, type FormSlot, type JsonSchema } from '../../kit/SchemaForm.svelte';
  import { validation, required } from '../../kit/validation.ts';
  import { refusalsAt } from '../../kit/fieldCheck.svelte.ts';
  import { planFields, filled, unfielded } from '../../kit/planFields.ts';
  import type { Refusal } from '../../data/errors.ts';

  // bind: the environment a binding row elsewhere (an interface or adapter page) opened this editor on, 'default' for every
  // environment (#600 M15l D6): the one binding editor, whichever page the row is on. owner: the offering's owner, read
  // through the one ownership rule (changeBlocked): who may not change it sees each control disabled with the reason
  // users: how many services use the offering, null when unread; envs: the environments it is available in (cold test 15
  // C14: the adapter choice says what it moves)
  // lv: the level the page shows in place (U28), 2 to 5
  let { impl, name, bind = '', asks = '', owner = PLATFORM, users = null, envs = [], lv = 2 }: { impl: Implementation; name: string; bind?: string | null; asks?: string; owner?: string; users?: number | null; envs?: string[]; lv?: number } = $props();
  // the environments a binding applies in: its own, else every available one with no adapter of its own
  const appliesIn = (e: string) => (e ? [e] : envs.filter((x) => !impl.adapters.some((b) => b.environment === x)));
  // cold test 11 B5: who may not change it proposes the change instead (kit/propose.ts); only an agent sees them disabled.
  // Cold test 12 C23: each control keeps its action's name; the propose rule changes only what it does
  const prop = $derived(proposalOf(owner || PLATFORM, 'how this offering is built'));
  const blocked = $derived(prop ? '' : blockedWhy(objRef('offering', name), 'how this offering is built'));
  // the interface's adapters to pick from, read when the editor opens; a reference can still be typed
  let choices = $state<AdapterChoice[]>([]);

  // mode: Change adapter, or the cloud accounts the offering's claims may reach
  let mode = $state<'adapter' | 'accounts'>('adapter');
  let env = $state(''), ref = $state('');
  // the one flow: preview plans the change (as a proposal's ask stores it when the person proposes, kit/propose planAs),
  // and ChangeFlow's Publish publishes the plan reviewed by its intent digest, or sends it to the owning team
  const flow = createBlockFlow(() => [{ kind: 'offering', name, edit: $state.snapshot(edit) }], { propose: () => prop?.team ?? '' });
  // the clean plan: what the person reviews below the change (its checks, the values it removes, what it changes)
  const plan = $derived(flow.errs.length || flow.published.length ? null : flow.plan);
  // the refusals of the last plan, kept once the review goes back to the form: each shows at its field, and a value the
  // plan requires that the form draws no field for becomes one (kit/planFields). A plan refused only at fields the form
  // draws goes straight back to the form, so the person reads each refusal where they fix it
  let refusals = $state<Refusal[]>([]);
  const atField = (r: Refusal) => fpaths.includes(strip(r.path)) || (r.code === 'ParameterRequired' && !!r.path);
  $effect(() => { if (!flow.plans.length || flow.busy) return; const e = flow.errs; refusals = e; if (e.length && e.every(atField)) untrack(() => flow.reset()); });
  let extra = $state<Record<string, string>>({});
  // the picked adapter's form: its platform fields, read from its input schema; null while none is picked or read
  let schema = $state<JsonSchema | null>(null);
  // the fields of the adapter's input schema that name another block, as the server serves them (inputSlots)
  let slots = $state<FormSlot[]>([]);
  let schemaWhy = $state('');
  let vals = $state<Record<string, string>>({});
  const cur = $derived(impl.adapters.find((b) => (b.environment ?? '') === env && !b.class));
  const def = $derived(impl.adapters.find((b) => !b.environment && !b.class));
  const at = $derived(env ? `adapters.${env}.values.` : 'adapterValues.');
  // cold test 14 C18 and 16 C19: a neutral placeholder that no real account can equal, and the accounts Pacto already knows
  // from the producers offered below, each named by its producer and cluster
  const ACCOUNTS: JsonSchema = { type: 'object', properties: { allowedAccounts: { type: 'array', maxItems: 32, items: { type: 'string', pattern: '^[a-z0-9][-a-z0-9]{4,61}[a-z0-9]$', examples: ['12-digit account ID'] }, description: 'A 12-digit AWS account ID, a GCP project ID or an Azure subscription ID. Empty allows every account its producers\' identities name.' } } };
  let known = $state<KnownAccount[]>([]);
  const listed = $derived((valuesOf(ACCOUNTS, vals).allowedAccounts as string[] | undefined) ?? []);
  const addAccount = (a: string) => { vals = flat({ allowedAccounts: [...listed.filter(Boolean), a] }); flow.reset(); };
  const form = $derived(mode === 'accounts' ? ACCOUNTS : schema);
  // cold test 18 R18-10 (RC05): one validation result drives Plan: it stays off while a required field of the picked
  // adapter is empty, says which beside it, and the form marks each empty one at once (eager)
  // (presence only: required(); every other verdict is the plan's)
  const needed = $derived(mode === 'adapter' && schema ? leaves(schema).filter((l) => l.required) : []);
  const check = $derived(validation([
    required('adapter', env || ref, 'an adapter to plan the change', mode === 'adapter'),
    ...needed.map((l) => required('values', vals[l.k], labelOf(l.k).toLowerCase())),
  ]));
  const drawn = $derived(mode === 'accounts' ? ['allowedAccounts'] : [env ? `adapters.${env}.ref` : 'adapter', ...Object.keys(schema?.properties ?? {}).map((k) => at + k)]);
  const fields = $derived(planFields(refusals, drawn, extra));
  // a refusal at one of the form's fields shows there (SchemaForm given, an item's index read as its list); the rest above,
  // in words through the one refusal renderer (kit/Refusal), the code kept in data-code
  const fpaths = $derived(Object.keys(form?.properties ?? {}).map((k) => (mode === 'accounts' ? '' : at) + k));
  const strip = (p?: string) => (p ?? '').replace(/\[\d+\]$/, '');
  // (H1, H2: the refusals at the form's fields are handed as the plan answered them, partitioned by the validator's own
  // refusalsAt; SchemaForm reads an item's index as its list)
  const given = $derived(refusalsAt(refusals, (p) => (fpaths.includes(strip(p)) ? 'form' : ''), 'form'));
  const loose = $derived(unfielded(refusals, fields).filter((r) => !fpaths.includes(strip(r.path))));
  const removed = $derived((plan?.notes ?? []).filter((n) => n.code === 'ParameterNotDeclared' && n.path));
  // cold test 12 C22 and 13 C24: one line per check the plan could not pass alone, with its field and next step (the
  // server's plan.checks, once each), never one paragraph of every reason; a removed value has its own list below
  const checks = $derived((plan?.checks ?? []).filter((c) => c.code !== 'ParameterNotDeclared'));
  // the accounts Pacto knows from its producers that the list does not hold yet, each one Add away
  const unlisted = $derived(known.filter((a) => !listed.includes(a.id)));
  // a binding path in words: 'Adapter in prod' for adapters.prod.ref, a value's label with its environment otherwise
  // cold test 15 C13: a check's raw path and a CLI next step stay behind Code; the line says the field in words
  const isCli = (t: string) => /^pacto\s/.test(t.trim());
  const fieldWords = (path: string) => { const e = /^adapters\.([^.]+)\./.exec(path)?.[1]; return `${/(^|\.)(ref|adapter)$/.test(path) ? 'Adapter' : labelOf(path)}${e ? ` in ${e}` : ''}`; };
  // once published (or sent), the form stops being editable and ChangeFlow says the result once (cold test 14 M21)
  const done = $derived(flow.published.length > 0);
  // cold test 14 B1: what the change does against the published revision, field by field (the shared planDeltas); a
  // proposal's plan holds the person's open draft too (planAs), so the first change shows beside the new one
  const deltas = $derived<Delta[]>(plan ? planDeltas(plan) : []);
  const edit = $derived.by((): Record<string, unknown> => {
    if (mode === 'accounts') { const l = (valuesOf(ACCOUNTS, vals).allowedAccounts as string[] | undefined) ?? []; return { allowedAccounts: l.length ? l : null }; }
    return { ...bindingEdit(env, ref), ...(ref.trim() && schema ? bindingValues(env, valuesOf(schema, vals)) : {}), ...filled(extra) };
  });
  // cold test 16 C17 and 17 C18: the field diff against what is published: a form that sets only what it binds now plans
  // nothing (the planner refuses it NothingToChange), so the dialog opens neutral and Plan stays off until a value differs
  const now = $derived(env ? cur : def);
  const unchanged = $derived(mode === 'adapter' && ref.trim() === (now?.ref ?? '') && (!schema || Object.entries(valuesOf(schema, vals)).every(([k, v]) => JSON.stringify(v ?? null) === JSON.stringify((now?.values as Record<string, unknown> | undefined)?.[k] ?? null))));
  const cli = $derived(`pacto block plan offering/${name}${Object.entries(edit).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  // cold test 12 B4: the person's open draft on this offering, which a proposal joins (one draft per person and object): the
  // server's ask preview names it (plan.joins), so the page says so before it is sent, by its title, never its id
  const mine = $derived(plan?.joins ? draftTitle(plan.joins) : '');
  // cold test 15 C16: the person's open draft on this offering, the stored object every view reads: the rows and the accounts
  // it changes say pending in your draft, and a dialog reopened starts from the values it holds
  let drafts = $state<NonNullable<Awaited<ReturnType<typeof readDrafts>>>['drafts']>([]);
  $effect(() => { void live.tick; let on = true; void cached('drafts:pending', readDrafts).then((l) => { if (on) drafts = l?.drafts ?? []; }); return () => { on = false; }; });
  const myDraft = $derived((drafts ?? []).find((d) => d.kind === 'offering' && d.name === name && d.actorClass === 'person' && samePerson(d.author, session.data?.user)));
  const drafted = (path: string) => myDraft?.set?.[path];
  const reset = () => { flow.reset(); refusals = []; };
  function open(e: string, b?: Binding) {
    mode = 'adapter'; env = e; ref = String(drafted(e ? `adapters.${e}.ref` : 'adapter') ?? b?.ref ?? ''); extra = {}; reset();
    void adapterChoices(impl.interface.name).then((c) => (choices = c));
    openDialog({ kind: 'custom', label: `Change the adapter of ${name}: ${scopeWords(impl, e)}`, body: dlg });
  }
  function openAccounts() {
    mode = 'accounts'; env = ''; ref = ''; extra = {}; schema = null; reset();
    vals = flat({ allowedAccounts: (drafted('allowedAccounts') as string[] | undefined) ?? impl.allowedAccounts ?? [] });
    void knownAccounts().then((k) => (known = k));
    openDialog({ kind: 'custom', label: `Allowed cloud accounts of ${name}`, body: dlg });
  }
  // the picked adapter's schema, read again whenever the pick changes; the values start from the binding's own, each one
  // the new adapter declares (the plan removes the rest and says so)
  let seq = 0;
  $effect(() => {
    if (mode !== 'adapter') return;
    const r = ref.trim(), my = ++seq;
    if (!r) { schema = null; schemaWhy = ''; vals = {}; return; }
    void readBlock({ ref: r, detail: 'input_schema' }).then((d) => {
      if (my !== seq) return;
      const s = platformFields(d.inputSchema as never) as JsonSchema, keys = Object.keys(s.properties ?? {});
      const from = untrack(() => flat(Object.fromEntries([...Object.entries(cur?.values ?? {}), ...keys.filter((k) => drafted(at + k) != null).map((k) => [k, drafted(at + k)] as const)].filter(([k]) => keys.includes(k)))));
      schema = s; slots = d.inputSlots ?? []; schemaWhy = ''; vals = from;
    }, (e: unknown) => { if (my === seq) { schema = null; schemaWhy = refusalOf(e).message; } });
  });
  $effect(() => { const e = bind; if (e) untrack(() => { const v = e === 'default' ? '' : e; open(v, impl.adapters.find((b) => (b.environment ?? '') === v)); }); });
  const what = $derived(mode === 'accounts' ? 'cloud accounts' : 'adapter binding');
  // why Plan the change stays off: an empty required field, or a form that sets only what it binds now
  // (a form that sets only what it binds now has no sentence, so the review says there is nothing to change: H3, never
  // words of this form's own beside the presence rule's)
  const why = $derived(check.why);
  const spec = $derived(promptOf({ kind: what, name, goal: mode === 'accounts' ? `Change the cloud accounts ${possessive(name)} claims may reach` : `Change the adapter ${name} binds: ${scopeWords(impl, env)}`, person: true, personAct: `publish the ${what} of ${name}`, cmd: cli, mcp: 'pacto_block_plan', steps: ['Plan it with pacto_block_plan and the offering edit paths.', 'Read its refusals and the values it removes.', 'Stop before publishing: a person signs it.'] }));
  // cold test 14 C16: an adapter's own actions (owner, retire) show once, on the first row that binds it, never per row
  const firstOf = $derived(Object.fromEntries([...providedBy(impl)].reverse().map((a) => [a.adapter, a.key])));
  // an option's words: the adapter and its version, marked current where this environment binds it now
  const optLabel = (c: AdapterChoice) => `${choiceWord(c)}${c.ref === cur?.ref ? ' (current)' : ''}`;
  const picked = $derived(choices.find((c) => c.ref === ref.trim()));
  // the change in one sentence: the adapter a scope binds, or the accounts the offering's claims may reach
  const sentences = $derived<Sentence[]>(unchanged ? [] : mode === 'accounts' ? [{ text: `Allowed cloud accounts: ${listed.filter(Boolean).join(', ') || 'every account its producers name'}` }] : [{ text: `${scopeWords(impl, env)}: ${picked?.label ?? (ref.trim() || 'the default adapter')}` }]);
  // the adapter the open draft moves env to, in words (R18-18)
  const pendingTo = (e: string) => { const r = String(drafted(e ? `adapters.${e}.ref` : 'adapter') ?? ''); return r ? (choices.find((c) => c.ref === r)?.label ?? (r.split('/').pop() ?? '').split(/[:@]/)[0]) : ''; };
  const defLabel = $derived(`The default adapter${def ? `, ${choices.find((c) => c.ref === def.ref)?.label ?? def.adapter ?? 'unknown'}` : ''}${env && !cur ? ' (current)' : ''}`);
  const uid = $props.id();
</script>

{#snippet dlg()}
  {#if mode === 'accounts'}<h2 tabindex="-1">Allowed cloud accounts <span class="more">{name}</span></h2>{#if myDraft && !done}<p class="more" data-draft-start>It starts from your open draft ({draftTitle(myDraft)}), which waits for review.</p>{/if}
    {#if !done}<p class="more">List the cloud accounts where {name} may create resources. Leave it empty to allow every account its producers run in.</p>
    {#if unlisted.length}<p class="more" data-known-accounts>Accounts Pacto knows from its producers: {#each unlisted as a (a.id)}<button type="button" class="btn sm" data-add-account={a.id} onclick={() => addAccount(a.id)}>Add {a.id} <span class="more">({a.of})</span></button>{' '}{/each}</p>{/if}{/if}
  {:else}<h2 tabindex="-1">Change the adapter of {name}</h2>{#if myDraft && !done}<p class="more" data-draft-start>It starts from your open draft ({draftTitle(myDraft)}), which waits for review.</p>{/if}<p class="more" data-bind-scope>{scopeWords(impl, env)}.</p>{#if !done}
    <div class="form"><label class="fld"><span>Adapter</span><select data-bind-pick={env || 'default'} value={choices.some((c) => c.ref === ref) ? ref : ''} data-path={env ? `adapters.${env}.ref` : 'adapter'} aria-invalid={check.invalid('adapter')} onchange={(e) => { ref = e.currentTarget.value; reset(); }}>{#if env}<option value="">{defLabel}</option>{:else}<option value="" disabled>Pick an adapter</option>{/if}{#each choices as c (c.ref)}<option value={c.ref}>{optLabel(c)}</option>{/each}</select></label></div>
    {#if picked && unchanged}<p class="more" data-bind-picked>{confWords(picked.conf)}. {name} binds {picked.label} here now.</p>{:else if picked}<p class="more" data-bind-picked>{confWords(picked.conf)}. Every service that uses {name} {env ? `in ${env}` : 'where the default adapter applies'} moves to {picked.label} once this is published{prop ? ' and team ' + prop.team + ' approves it' : ''}.{#if users != null}{' '}<span data-bind-moves>{movesSaid(users, appliesIn(env), envs)}</span>{/if}</p>{/if}
    <details class="md"><summary>Use an adapter reference</summary><label class="fld"><span>Adapter reference</span><input data-bind-ref={env || 'default'} bind:value={ref} oninput={reset} aria-invalid={check.invalid('adapter')} placeholder="oci://registry/adapter:1.0.0@sha256:…" autocomplete="off" spellcheck="false"></label></details>
    {#if env && !ref.trim()}<p class="more" data-bind-default>{env} drops its own adapter and uses the default one. The plan removes the values only its own adapter took and lists them.</p>{/if}
    {#if schemaWhy}<p class="more" role="status" data-bind-schema="unread">Pacto could not read this adapter's fields ({schemaWhy}); plan it to see what it needs.</p>{/if}{/if}{/if}
  {#snippet values()}{#if form && Object.keys(form.properties ?? {}).length}<SchemaForm schema={form} slots={mode === 'accounts' ? [] : slots} bind:vals eager={mode === 'adapter'} check={null} unchecked="" at={mode === 'accounts' ? '' : at} {given} name={(k) => 'b.' + k} onset={() => flow.reset()} />
  {:else if mode === 'adapter' && schema}<p class="more" data-bind-nofields>This adapter takes no platform values.</p>{/if}
  <PlanFields {fields} bind:values={extra} onchange={() => flow.reset()} />
  {#each loose as r, i (i)}<RefusalNote {r} />{/each}{/snippet}
  {#if prop && !done}<p class="callout" data-propose-why>{prop.why}</p>{/if}
  <ChangeFlow {flow} kind="offering" {name} home="#/build/offer/{encodeURIComponent(name)}?tab=built" {sentences} edit={values} what={prop ? '' : `the ${what}`} next="Plan the change" blocked={why} owner={owner || PLATFORM} />
  {#if plan}{#if checks.length}<ul class="rows" data-plan-checks aria-label="What a person checks">{#each checks as c (c.code + (c.path ?? ''))}{@const nx = !c.person && c.next && !isCli(c.next) ? c.next : ''}<li data-plan-check={c.code}><span class="g g-warn" aria-hidden="true">▲</span> <!-- R18-11 lane x hand-off: the server's person sentence (refusal.PersonSentence) already says what to do, so it replaces the message and its Next --><span class="t1">{(c.person || c.message).replace(/\.?$/, '.')}</span><span class="s">{c.path ? fieldWords(c.path) : ''}{c.path && nx ? ' · ' : ''}{nx ? `Next: ${nx}` : ''}</span></li>{/each}</ul>{/if}
    <p class="more" role="status">{checks.length ? `Pacto could not pass ${checks.length === 1 ? 'this check' : 'these checks'} alone: a person decides ${checks.length === 1 ? 'it' : 'them'}.` : 'Pacto found no problem with it.'}{plan.impact?.length ? ` ${plan.impact.length === 1 ? 'One service moves' : 'The services it names move'}${picked ? ` to ${picked.label}` : ''}.` : ''} {prop ? (mine ? `Sending it adds it to your open draft (${mine}), so one draft holds every change you proposed here and publishing it never undoes another; it waits in team ${possessive(prop.team)} Review.` : `Sending it puts it in team ${possessive(prop.team)} Review; they publish it.`) : 'Publishing signs it as you.'}</p>
    {#if deltas.length}<h3 class="h4">{mine ? 'What your draft changes' : 'What changes'}</h3><Deltas d={deltas} />{/if}
    {#if removed.length}<ul class="rows" data-removed aria-label="Values the plan removes">{#each removed as n (n.path)}{@const e = /^adapters\.([^.]+)\./.exec(n.path ?? '')?.[1]}<li data-removed-path={n.path}><span class="t1">{labelOf(n.path ?? '')}{e ? ` in ${e}` : ''} will be removed</span><span class="s">the adapter bound there does not take it</span></li>{/each}</ul>{/if}
    {#if plan.impact?.length}<ul class="rows">{#each plan.impact as a (a.service)}<li><span class="t1">{a.service}</span><span class="s">{a.why}</span></li>{/each}</ul>{/if}
    {/if}
  <details class="md"><summary>Code</summary><p class="more mono">{cli}</p>{#each checks.filter((c) => c.path || isCli(c.next ?? '')) as c (c.code + (c.path ?? ''))}<p class="more mono" data-check-code={c.code}>{c.path ?? ''}{c.next && isCli(c.next) ? ` · ${c.next}` : ''}</p>{/each}{#if plan && !done}<pre class="code">{planCode(plan)}</pre>{/if}</details>
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<!-- audit r3 W22 (RC26): the interface level has its own editable view, in place: what teams fill and Add a field, with
     the breadcrumb back; the adapters and the producer below it are the next levels' views, never drawn under it -->
{#if lv === 3}<div data-lv-view="interface">{#if impl.interface.read}<IfaceFields name={impl.interface.name} {owner} {asks} />{:else}<p class="more">Pacto does not hold the interface {impl.interface.name}, so what teams fill cannot be changed here: import it from the catalog first. <a href="#/build/catalog?import=interface">Import an interface</a></p>{/if}<p class="more"><CanonEdit kind="interface" name={impl.interface.name} /></p></div>
{:else}<div data-lv-view={lv === 2 ? 'offering' : lv === 4 ? 'adapter' : 'producer'}>
<Impl {impl} {name} {asks} {lv} pending={myDraft?.fields ?? []} {pendingTo}>
  {#snippet act(a)}<span class="mt-acts" role="group" aria-label="Actions on {a.adapter ?? 'this binding'}">{#each a.envs as e (e)}{@const l = e ? `Change the override for ${e}` : 'Change the default adapter'}<button type="button" class="btn sm" data-bind-edit={e || 'default'} data-propose={prop ? '1' : undefined} disabled={!!blocked} aria-describedby={blocked ? `${uid}-blocked` : undefined} onclick={() => open(e, impl.adapters.find((b) => (b.environment ?? '') === e && !b.class))}>{l}</button>{' '}{/each}</span>{/snippet}
  {#snippet detail(a)}{#if a.adapter && firstOf[a.adapter] === a.key}<CanonEdit kind="adapter" name={a.adapter} />{/if}{/snippet}
  {#snippet none()}<button type="button" class="btn sm" data-bind-edit="default" data-propose={prop ? '1' : undefined} disabled={!!blocked} aria-describedby={blocked ? `${uid}-blocked` : undefined} onclick={() => open('')}>Change adapter</button>{/snippet}
  {#snippet accounts()}<button type="button" class="btn sm" data-accounts-edit="1" data-propose={prop ? '1' : undefined} disabled={!!blocked} aria-describedby={blocked ? `${uid}-blocked` : undefined} onclick={openAccounts}>Change allowed cloud accounts</button>{/snippet}
  {#snippet foot()}{#if blocked}<span class="more" id="{uid}-blocked" data-blocked>{blocked}</span> {/if}{#if prop}<span class="more" data-propose-why>{prop.why}</span> {/if}<CanonEdit kind="interface" name={impl.interface.name} />{/snippet}
</Impl></div>{/if}
