<script lang="ts">
  import { possessive } from '../../kit/words.ts';
  import { EVERY_TEAM } from '../../data/shell/home.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factMore } from '../../data/facts.registry.ts';
  import { plural } from '../../kit/kit.ts';
  import { unread } from '../../kit/vocab.ts';
  // The environment panel's create mode (#600 M16 phase 9): a '+' on a ladder (between two steps or at either end) or
  // + New environment opens it. The name is checked as it is typed: a name already taken is refused at the field and
  // counted, and a look-alike offers Use it here, which puts that environment on the ladder instead. No cluster is
  // chosen for you and no field holds a value it does not have. Inserting between two steps asks where the checks go;
  // they stay on the step into the old target unless you move them. Add to draft writes the shared ladder draft.
  // One form for every environment (flow audit B10), with the pactoVersion 2.4 environments[] fields: its lifetime, and for
  // a temporary one the service that declares it, its expiry and its owner. A persistent environment is the platform
  // map's (team platform owns it, it never expires); a temporary one is a field of one service's contract, so it plans that
  // service's next version (add_environments) through the one ChangeFlow. edit: the same form for a temporary environment
  // that exists (EnvPanel's Change), its name and service fixed, planning set_environment_expires.
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import EntityPick from '../../kit/EntityPick.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { readClusterNames, edAddEnvFrom, edSave, edRunsOn, type EdDraft, type PlatformMap } from '../../data/delivery.ts';
  import { envNameCheck, edInsertStep, ownerOfService } from '../../data/delivery.ts';
  import { mFHref } from './delivery.ts';
  import Act from '../../kit/Act.svelte';
  import { validation, form, required } from '../../kit/validation.ts';
  import { FieldCheck, ruleCheck, type PlanCheck } from '../../kit/fieldCheck.svelte.ts';
  import { untrack } from 'svelte';
  import { ownerOfKind, PLATFORM, writeDoor } from '../../data/flows/perm.ts';
  import { teamWords } from '../../data/changeFlow.ts';
  import { envModeOptions, type EnvMode } from './envModes.ts';

  type Edit = { service: string; name: string; expires?: string; owner?: string };
  let { map = null, draft = null, onedit, lid = '', at = -1, edit = null }: { map?: PlatformMap; draft?: EdDraft | null; onedit?: (x: EdDraft) => void; lid?: string; at?: number; edit?: Edit | null } = $props();
  // the lifetime, and a temporary environment's service, expiry (local time, read as the person's) and owner team
  const local = (iso = '') => { const d = iso ? new Date(iso) : null; return d && !isNaN(+d) ? new Date(+d - d.getTimezoneOffset() * 6e4).toISOString().slice(0, 16) : ''; };
  let life = $state<'persistent' | 'temporary'>(untrack(() => (edit ? 'temporary' : 'persistent')));
  let svc = $state(untrack(() => edit?.service ?? '')), exp = $state(untrack(() => local(edit?.expires))), team = $state(untrack(() => edit?.owner ?? ''));
  // the service and owner fields name what the fleet holds (EntityPick), judged by the server's entity rule (POST
  // /api/field-check): the form counts each check in its one result, and each field shows it
  const svcC = new FieldCheck(() => (life === 'temporary' && !edit && svc.trim() ? ruleCheck('entity', 'service', svc, 'svc') : null));
  const teamC = new FieldCheck(() => (life === 'temporary' && !edit && team.trim() ? ruleCheck('entity', 'team', team, 'team') : null));
  // R14-18 (RC64): the expiry is a native date and time field (its value YYYY-MM-DDTHH:MM on the reader's clock); every
  // line that names it writes it as the dashboard writes a time (YYYY-MM-DD HH:MM, expSaid)
  const expAt = $derived(exp.trim() ? +new Date(exp.trim().replace(' ', 'T')) : NaN);
  const expSaid = $derived(exp.trim().replace('T', ' '));
  const tName = $derived.by(() => edit?.name ?? name.trim());
  // R6-40: the result names the environment it made or changed, never only the service version that carries it
  const doneSaid = $derived(edit ? `${tName} of ${svc.trim()} now expires ${expSaid}.` : `The temporary environment ${tName} of ${svc.trim()} is published, expiring ${expSaid}.`);
  const iso = $derived(Number.isNaN(expAt) ? '' : new Date(expAt).toISOString().replace(/\.\d{3}Z$/, 'Z'));
  // a temporary environment is a change to the service that declares it: its Review and publish is asked of that service's
  // team (the fleet's owner of it), never of nobody
  let svcOwner = $state('');
  $effect(() => { const s = svc.trim(); svcOwner = ''; if (s) void ownerOfService(s).then((o) => { if (svc.trim() === s) svcOwner = o; }); });
  const flow = createBlockFlow(() => (life !== 'temporary' || !v.ok ? [] : [{ kind: 'service', name: svc.trim(), edit: edit
    ? { set_environment_expires: [{ name: tName, expires: iso }] }
    : { add_environments: [{ name: tName, noFile: true, lifetime: 'temporary', expires: iso, ...(team.trim() ? { owner: { team: team.trim() } } : {}) }] } }]));
  // a sentence while the form is incomplete too, so Review names the missing field (blocked), never "Add or change something"
  // R7-23 (RC69): Review counts what was added: nothing typed yet adds nothing, so the button never reads (1) over an empty form
  // R13-30 (RC05): a typed name is input too: a taken one leaves Review off with the name's own error, never "Nothing to publish"
  const sentences = $derived.by<Sentence[]>(() => life !== 'temporary' || (!edit && !svc.trim() && !exp && !name.trim()) ? [] : [{ text: edit ? `${tName} of ${svc.trim()} expires ${expSaid} instead${edit.expires ? ` of ${local(edit.expires)}` : ''}` : `${svc.trim() || 'A service'} declares the temporary environment ${tName}${exp.trim() ? `, expiring ${expSaid}` : ''}${team.trim() ? `, owned by team ${team.trim()}` : ''}` }]);
  // R7-23 (RC69): one option set from every door: the position is a field of the form (a ladder's + fills it in), so
  // + New environment places it on a ladder too, never only the map's +
  let pick = $state(untrack(() => (lid ? `${lid}|${at}` : '')));
  $effect.pre(() => { if (lid) pick = `${lid}|${at}`; });
  const pl = $derived(pick ? pick.slice(0, pick.lastIndexOf('|')) : ''), pat = $derived(pick ? +pick.slice(pick.lastIndexOf('|') + 1) : -1);
  const l = $derived(draft?.ladders.find((x) => x.id === pl));
  const nm = (id: string) => draft?.envs.find((e) => e.id === id)?.name ?? id;
  const prev = $derived(l && pat > 0 ? l.path[pat - 1] : ''), next = $derived(l && pat >= 0 ? l.path[pat] ?? '' : '');
  // every place a new environment can go: beside the ladders, or before, between or after the steps of each ladder
  const places = $derived<[string, string][]>([['', 'Beside the ladders, no step yet'], ...(draft?.ladders ?? []).flatMap((x) => x.path.map((_, i) => i).concat(x.path.length).map((i): [string, string] => [`${x.id}|${i}`, `On ${x.name}, ${i === 0 ? `before ${nm(x.path[0] ?? '')}` : i === x.path.length ? `after ${nm(x.path[i - 1])}` : `between ${nm(x.path[i - 1])} and ${nm(x.path[i])}`}`]))]);
  const where = $derived(!l ? '' : prev && next ? `on ${l.name}, between ${nm(prev)} and ${nm(next)}` : prev ? `on ${l.name}, after ${nm(prev)}` : next ? `on ${l.name}, before ${nm(next)}` : `on ${l.name}`);
  let name = $state(''), cluster = $state(''), ns = $state(''), off = $state(''), move = $state(false);
  // R8-24 (RC69): one option set for create, insert and edit: a cluster and namespace, every cluster with a label (the
  // edit panel's Runs on), or an environment offering
  let sel = $state('');
  // R8-24: Use it here picks the existing environment and stays, so the move-checks choice is made before it joins
  let using = $state<string | null>(null);
  // R9-08: renaming away from the environment Use it here picked leaves reuse: no stale "joins here as it is"
  $effect.pre(() => { if (using && chk.like?.id !== using) using = null; });
  let clusters = $state<string[] | null>([]);
  void readClusterNames().then((c) => (clusters = c));
  const chk = $derived(draft ? envNameCheck(draft, name) : {});
  // R9-08 (RC69): one entry, four modes, each validated as itself: edit (a temporary environment that exists), reuse (Use
  // it here picked an existing environment, whose taken name is the point), insert (a ladder's +: only what can be a step)
  // and create (+ New environment: every lifetime). The options each mode offers are envModeOptions', the one option set.
  const mode = $derived<EnvMode>(edit ? 'edit' : using ? 'reuse' : lid ? 'insert' : 'create');
  const opts = $derived(envModeOptions(mode));
  // a mode that does not offer the lifetime picked falls back to the one it offers (a ladder's + is persistent only)
  $effect.pre(() => { if (!opts.lifetimes.includes(life)) life = opts.lifetimes[0]; });
  const like = $derived(chk.like && !l?.path.includes(chk.like.id) ? chk.like : null);
  // a name taken by the environment Use it here offers reads as that offer, never as an error
  // R15-forms (RC05): a name, a team and a Runs on selector are judged by the server's field rules (POST /api/field-check)
  // as they are typed; whether an expiry is still ahead is the service plan's (Review), never a rule here
  const fc = new FieldCheck(() => {
    const jobs = [opts.uniqueName && name.trim() ? ruleCheck('name', 'environment', name, 'name', { held: draft?.envs.map((e) => e.name), new: true }) : null, !using && !cluster && !off.trim() && sel.trim() ? ruleCheck('selector', 'the clusters it runs on', sel, 'sel') : null, !using && !cluster && off.trim() ? ruleCheck('pinnedRef', 'the environment offering', off, 'off') : null, life === 'temporary' && team.trim() ? ruleCheck('name', 'team', team, 'tmp', { new: false }) : null].filter((j): j is PlanCheck => !!j);
    return jobs.length ? () => Promise.all(jobs.map((j) => j())).then((r) => r.flat()) : null;
  });
  const nameRef = $derived(fc.at('name')[0]);
  // a name the environment Use it here offers reads as that offer, never as an error (the server's NameTaken, R8-24)
  const err = $derived<[string, string] | null>(nameRef && !(like && nameRef.code === 'NameTaken') ? [nameRef.code, nameRef.message] : null);
  // one validation result (round 3 W04, RC05): the name first, then a temporary environment's fields, each reason naming
  // its field; it drives Add to draft and the temporary flow's Review (ChangeFlow blocked), so the label never flips
  // R8-24: once Use it here picked the existing environment, its taken name is the point, never a refusal of Put it here
  const v = $derived(validation([required('name', name, 'the environment a name', opts.uniqueName), ...fc.rules,
    required('svc', svc, 'the service that declares it', life === 'temporary'), ...svcC.rules, required('exp', exp, 'its expiry', life === 'temporary'), ...teamC.rules]));
  // a temporary environment's first mistake, said under its fields, with its code (ParameterRequired for a missing one)
  const TMP = ['svc', 'exp', 'team', 'tmp'];
  // (the result's own words at its field: H1, never a reason picked out and reshaped here)
  const tmpAt = $derived(TMP.find((f) => v.of(f)) ?? '');
  const tmpCode = $derived(tmpAt ? [...svcC.at(tmpAt), ...teamC.at(tmpAt), ...fc.at(tmpAt)][0]?.code ?? 'ParameterRequired' : '');
  const problems = $derived(v.reasons);
  // R13-30 (RC69): the team that owns a persistent environment, read from the kind owners the session serves (the platform
  // map's), the fact both lifetimes state
  const mapOwner = $derived(teamWords(ownerOfKind('ladder') || PLATFORM));
  function commit(x: EdDraft, focus: string) { edSave(x); onedit?.(x); location.hash = mFHref(focus); }
  // Use it here: the existing environment joins the ladder at this place, its cluster and namespace as they are
  // R14-28 (RC69): with no place picked yet it stays in the form and asks where inline (the Where on the path field, focused),
  // never a jump to the environment's own panel that reads as nothing happening
  function useIt(id: string) {
    if (!map || !draft) { location.hash = mFHref('env:' + id); return; }
    if (!l) { using = id; queueMicrotask(() => document.querySelector<HTMLElement>('[data-envc-where]')?.focus()); return; }
    if (prev && next && using !== id) { using = id; return; }
    const x = $state.snapshot(draft) as EdDraft; edInsertStep(map, x, pl, pat, id, move);
    commit(x, 'ladder:' + pl);
  }
  function add() {
    if (problems.length || !map || !draft) return;
    const x = $state.snapshot(draft) as EdDraft;
    const id = edAddEnvFrom(x, { name: name.trim(), joins: {}, ...(off.trim() ? { off: off.trim() } : cluster ? { cluster, ns: ns.trim() || undefined } : {}) });
    if (!off.trim() && !cluster && sel.trim()) edRunsOn(x, id, sel);
    if (l) edInsertStep(map, x, pl, pat, id, move);
    commit(x, 'env:' + id);
  }
</script>

{#snippet tmpFields()}
  <EntityPick kind="service" label="Service that declares it" bind:value={svc} check={svcC} field="svc" disabled={!!edit} hint="A temporary environment is a field of this service's contract." attrs={{ 'data-envc-svc': '1' }} oninput={() => flow.reset()} />
  <label class="fld"><span>Expires</span><input type="datetime-local" data-envc-exp="1" bind:value={exp} oninput={() => flow.reset()} aria-invalid={v.invalid('exp', !!exp || !!edit)}><small>Pacto removes what runs in it at this time, in your time zone.</small></label>
  <EntityPick kind="team" blank label="Owner team" bind:value={team} check={teamC} field="team" disabled={!!edit} placeholder={edit ? 'the service owner' : 'leave empty for the service owner'} attrs={{ 'data-envc-owner': '1' }} oninput={() => flow.reset()} />
  {#if tmpAt && (svc || exp || edit || tmpAt === 'tmp')}<p class="ferr" role="alert" data-code={tmpCode}>{v.of(tmpAt)}</p>{/if}
{/snippet}
{#if edit}<div class="envp envcr" data-envc="edit" use:form={v}>
  <h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">Change {edit.name} <span class="more">temporary environment of {edit.service}</span></h3>
  <ChangeFlow {flow} kind="service" owner={svcOwner} name={svc} home="#/services/{encodeURIComponent(svc)}" {sentences} edit={tmpFields} blocked={v.why} done={doneSaid} />
</div>{:else}
<div class="envp envcr" data-envc={lid ? `${lid}|${at}` : 'new'} use:form={v}>
  <h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">New environment <span class="more">{where}</span></h3>
  <!-- R17-25 (RC69): one flow for people, the mode chosen first, the same steps in both modes; underneath it goes to the
       platform-map draft (lasts) or the service's ChangeFlow (temporary), as the line above the primary control says -->
  <ol class="pipe" aria-label="Steps" data-envc-steps><li class="cur"><span class="pn">1</span>How long it lasts</li><li><span class="pn">2</span>Name</li><li><span class="pn">3</span>Where it runs</li><li><span class="pn">4</span>Review</li></ol>
  {#if opts.lifetimes.length > 1}<fieldset class="fld" data-envc-limits><legend>How long it lasts</legend><p class="more" data-envc-rule>A persistent environment is a step on the path: on the platform map, owned by team platform, it never expires. A temporary one belongs to one service, expires and is no step on the path.</p><label class="chk"><input type="radio" name="envc-life" value="persistent" data-envc-life="persistent" bind:group={life}> Lasts <span class="more">a step on the path, on team platform's map, until a person removes it</span></label><label class="chk"><input type="radio" name="envc-life" value="temporary" data-envc-life="temporary" bind:group={life}> Temporary, expires on a date <span class="more">runs for one service until it expires</span></label></fieldset>{:else}<p class="more" data-envc-limits data-envc-tmp-where>A step on a ladder is persistent: on the platform map, owned by team platform, never expires. A temporary environment belongs to one service, with an expiry and an owner: <a href={mFHref('new:env')} data-envc-tmp-link>make it from New environment</a>.</p>{/if}
  <!-- the form states its limits before anything is typed (unified audit round 1, U32, RC28) -->
  <!-- R6-35 (RC69): one form and one option set from every door (+ New environment and a ladder's +): the same lifetimes,
       the same defaults; a temporary one is never a ladder step, which the form says where it applies -->
  <label class="fld"><span>Name</span><input data-envc-name="1" bind:value={name} autocomplete="off" spellcheck="false" aria-invalid={v.invalid('name', !!err)} aria-describedby="envc-nh"></label>
  <p id="envc-nh" class="more" role="status">{#if err}<span class="g g-err" aria-hidden="true">✕</span> <span data-code={err[0]}>{err[1]}</span>{:else if like}<span class="g g-wait" aria-hidden="true">!</span> {like.name} already exists{like.on.length ? ` on ladder ${like.on.join(', ')}` : ''}.{:else}Lowercase letters, digits and dashes.{/if}
    {#if like && using !== like.id}<button type="button" class="btn sm" data-envc-use={like.id} onclick={() => useIt(like.id)}>Use it here</button>{/if}</p>
  {#if like}{@const ST = fact('services.staged', { ...EVERY_TEAM, object: like.id })}{#if ST.state !== 'known' && ST.state !== 'loading'}<p {...figAttrs('services.staged')} class="more" data-envc-stages={like.id}>Stages here: unknown, Pacto cannot tell.</p>{:else if ST.state === 'known' && ST.total}<p {...figAttrs('services.staged')} class="more" data-envc-stages={like.id}>Stages here: {ST.rows.join(', ')}{ST.more ? ` and ${plural(factMore(ST, ST.rows.length), 'more Stage')}` : ''}</p>{/if}{/if}
  <!-- R13-30 (RC69): both lifetimes state the same facts in the same places: who owns it and when it ends (a persistent
       environment's owner is the platform map's team, its expiry never), so neither variant leaves one out -->
  {#if life === 'persistent'}<dl class="kv" data-envc-facts="persistent"><dt>Owner team</dt><dd data-envc-owner-fact>{mapOwner}, which owns the platform map</dd><dt>Expires</dt><dd data-envc-exp-fact>never: it stays until a person removes it from the path</dd></dl>{/if}
  {#if life === 'persistent'}<label class="fld"><span>Where on the path</span><select data-envc-where="1" data-field="where" bind:value={pick}>{#each places as [k, t] (k)}<option value={k}>{t}</option>{/each}</select><small>A ladder's + chooses it for you; you can change it here.</small></label>{:else}<p class="more" data-envc-nowhere>Where on the path: nowhere. A temporary environment is no step on a ladder, so it asks for {svc.trim() || 'the service'} that declares it and when it expires instead{l ? `; the place ${where} stays unused` : ''}.</p>{/if}
  <!-- one form (unified audit round 1, U32): a temporary environment's fields sit in this form under its lifetime, with no
       stepper of their own; Review and publish opens the drawer every publish uses -->
  {#if life === 'temporary'}<p class="more" data-envc-goes="temporary">{name.trim() || 'It'} runs for {svc.trim() || 'your service'} until {exp ? expSaid : 'the date you set'}: a change to {svc.trim() ? possessive(svc.trim()) : "the service's"} contract, which its team publishes.</p><ChangeFlow {flow} next="Add {name.trim() || 'the environment'}" kind="service" owner={svcOwner} name={svc.trim() || 'the service'} home="#/services/{encodeURIComponent(svc.trim())}" {sentences} edit={tmpFields} drawer steps={false} blocked={v.why} done={doneSaid} />
  {:else}
  {#if !using}<label class="fld"><span>Cluster</span><select data-envc-cluster="1" data-field="cluster" bind:value={cluster}><option value="">Choose a cluster</option>{#each clusters ?? [] as c (c)}<option value={c}>{c}</option>{/each}</select><small>{clusters ? 'Joined members only. Leave it unchosen to place it later.' : unread('the joined clusters')}</small></label>
  <label class="fld"><span>Namespace</span><input data-envc-ns="1" data-field="ns" bind:value={ns} autocomplete="off" spellcheck="false" disabled={!cluster}><small>Empty takes the environment's name.</small></label>
  <label class="fld"><span>Or every cluster with a label</span><input data-envc-sel="1" data-field="sel" bind:value={sel} placeholder="region=eu" autocomplete="off" spellcheck="false" disabled={!!cluster || !!off.trim()}><small>Every joined cluster whose labels match runs it.</small></label>
  <details class="md"><summary>Or a new cluster per request</summary><label class="fld"><span>Environment offering</span><input data-envc-off="1" data-field="off" bind:value={off} autocomplete="off" spellcheck="false" disabled={!!cluster}><small>An environment offering such as vcluster, by its reference pinned by digest. It replaces the cluster.</small></label>{#each fc.at('off') as x, i (i)}<p class="ferr" role="alert" data-ferr="off" data-code={x.code}>{x.message}</p>{/each}</details>{:else}<p class="more" data-envc-using={using}>{like?.name} joins {where || 'the place you pick above'} as it is: its clusters and namespace stay.</p>{/if}
  {#if prev && next}<div class="fld envc-mv"><p class="more">The gates now on {nm(prev)} → {nm(next)} stay on the step into {nm(next)}.</p><label class="chk"><input type="checkbox" bind:checked={move} data-envc-mv="move"> Move them to the step into {using && like ? like.name : name.trim() || 'the new environment'}</label></div>{/if}
  <p class="more" data-envc-goes="persistent">{name.trim() || 'It'} goes to {mapOwner} as a platform-map change: it lasts until a person removes it from the path.</p><div class="actions">{#if using && like?.id === using}<Act action={writeDoor({ owner: ownerOfKind('ladder') || PLATFORM, verb: 'publish', what: 'the platform map' })} class="btn primary" data-envc-useadd={using} why={l ? '' : `Pick where on the path ${like.name} joins.`} onclick={() => useIt(using!)}>Add {like.name}</Act> <button type="button" class="btn" onclick={() => (using = null)}>Make a new one instead</button>{:else}<Act action={writeDoor({ owner: ownerOfKind('ladder') || PLATFORM, verb: 'publish', what: 'the platform map' })} class="btn primary" data-envc-add="1" why={v.why} onclick={add}>Add {name.trim() || 'the environment'}</Act>{/if}</div>
  {/if}
</div>{/if}
