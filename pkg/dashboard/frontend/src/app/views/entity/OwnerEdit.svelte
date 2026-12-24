<script lang="ts">
  import { heldFigure } from '../../data/facts.registry.ts';
  // Change owner (#600 M13c2, M15l): the one dialog that changes who owns a published contract, for every kind that has
  // service.owner (a service, an offering, a golden path, an interface, an adapter; a claimed external system is a service). The next
  // version reassigns its owner (team, dri), adds, changes or removes its contact routes and, where the page passes a
  // summary, rewrites it: service.owner.* and service.summary edit paths, planned through POST /api/block/plan (pacto
  // block plan --set, the same call pacto_block_plan makes). It ends as every kernel change ends (DelMenu, the adapter
  // binding): the plan you reviewed publishes by its intent digest, signed as you or saved as a draft a person accepts.
  import { figAttrs } from '../../data/figures.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Act from '../../kit/Act.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { plural, isTeamLabel, ownerLossWords } from '../../kit/kit.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import EntityPick from '../../kit/EntityPick.svelte';
  import { entityValues } from '../../kit/entities.ts';
  import { W } from '../../kit/words.ts';
  import { may } from '../../kit/acting.ts';
  import { proposalOf } from '../../kit/propose.ts';
  type Contact = { type: string; value: string; purpose: string };
  type Kind = 'service' | 'offering' | 'golden-path' | 'interface' | 'adapter';
  // contacts: the routes the contract declares; none passed (a page that does not read them) leaves them unchanged here
  let { kind = 'service', name, team = '', contacts, truncated = false, summary, sm = false, menu = false }: { kind?: Kind; name: string; team?: string; contacts?: Contact[]; truncated?: boolean; summary?: string; sm?: boolean; menu?: boolean } = $props();
  const TYPES = ['email', 'url', 'group', 'oncall', 'chat', 'other'];
  const PURPOSES = ['', 'ownership', 'support', 'escalation', 'oncall', 'notifications'];
  const what = $derived(kind === 'golden-path' ? 'golden path' : kind);
  // the owner a list labels (fleet ownerLabel): a sentence, never a team, when several claim it or only contacts name it
  const owner = $derived(isTeamLabel(team) ? team : '');
  const listed = $derived(!!contacts && !truncated);
  // the one ownership rule (builder round 10 C23, cold test 11 B5): who may not change it proposes the change to the
  // owning team (kit/propose.ts), the reason in visible text; only an agent sees it disabled
  const prop = $derived(owner ? proposalOf(owner, `this ${what}`) : null);
  const blocked = $derived(owner && !prop ? (may({ owner, verb: 'own', what: `this ${what}` }).why) : '');
  let t = $state(''), dri = $state(''), s = $state(''), teamOk = $state(true);
  // U04: a pick that takes away the person's own right says so before the plan
  const lost = $derived(ownerLossWords(`this ${what}`, owner, t.trim(), (o: string) => may({ owner: o || '\u0000', verb: 'own' }).allowed));
  let cs = $state<Contact[]>([]);
  // the team picker (round 3 W15, RC38): every team Pacto reads is listed before anything is typed, one click picks it
  let teams = $state<string[]>([]);
  $effect(() => { void entityValues('team').then((v) => (teams = v ?? []), () => (teams = [])); });
  const clean = (l: Contact[]) => l.filter((c) => c.value.trim()).map((c) => ({ type: c.type, value: c.value.trim(), ...(c.purpose ? { purpose: c.purpose } : {}) }));
  // only what changed is set: a team or dri typed, the contact list when it differs (empty drops it), an emptied summary drops it
  const edit = $derived.by(() => {
    const e: Record<string, unknown> = {};
    if (summary !== undefined && s.trim() !== summary) e['service.summary'] = s.trim() || null;
    if (t.trim() && t.trim() !== owner) e['service.owner.team'] = t.trim();
    if (dri.trim()) e['service.owner.dri'] = dri.trim();
    if (listed && JSON.stringify(clean(cs)) !== JSON.stringify(clean(contacts!))) e['service.owner.contacts'] = clean(cs).length ? clean(cs) : null;
    return e;
  });
  const flow = createBlockFlow(() => [{ kind, name, edit: $state.snapshot(edit) }], { propose: () => prop?.team ?? '' });
  const changed = () => flow.reset();
  const cli = $derived(`pacto block plan ${kind}/${name}${Object.entries(edit).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  // R4-23: Close keeps what was picked; the form starts again only once what is published moved (a new owner read back)
  let base: string | null = null;
  function open() {
    if (base !== owner) { t = owner; dri = ''; s = summary ?? ''; cs = (contacts ?? []).map((c) => ({ ...c })); flow.reset(); base = owner; }
    openDialog({ kind: 'custom', label: `${W.changeOwner} of ${name}`, body: dlg });
  }
  // the change in plain sentences, each one taken out of the draft on its own (the field goes back to what is published)
  const sentences = $derived.by((): Sentence[] => {
    const out: Sentence[] = [];
    if ('service.summary' in edit) out.push({ text: s.trim() ? `Summary: ${s.trim()}` : 'Remove the summary', remove: () => (s = summary ?? '') });
    if ('service.owner.team' in edit) out.push({ text: `Owner: team ${owner || 'none'} → team ${t.trim()}`, remove: () => (t = owner) });
    if ('service.owner.dri' in edit) out.push({ text: `Directly responsible person: ${dri.trim()}`, remove: () => (dri = '') });
    if ('service.owner.contacts' in edit) out.push({ text: `Contact routes: ${plural(clean(contacts ?? []).length, 'route')} → ${plural(clean(cs).length, 'route')}`, remove: () => (cs = (contacts ?? []).map((c) => ({ ...c }))) });
    return out;
  });
  const home = $derived(kind === 'service' ? `#/services/${encodeURIComponent(name)}` : `#/${kind === 'golden-path' ? 'golden-paths' : kind + 's'}/${encodeURIComponent(name)}`);
  const spec = $derived(promptOf({ kind: what, name, goal: `Change the owner and contact routes of the ${what} ${name}`, person: true, personAct: `publish the new owner of ${name}`, cmd: cli, mcp: 'pacto_block_plan', steps: ['Plan the next version with pacto_block_plan (service.owner.* and service.summary edit paths).', 'Read its refusals and who it reaches.', 'Stop before publishing: a person publishes it from the dashboard or with pacto block publish.'] }));
</script>

{#snippet form()}
  <div class="form">{#if summary !== undefined}<label class="fld"><span>Summary</span><input data-owf="summary" bind:value={s} oninput={changed} placeholder="one line that says what it is for" autocomplete="off"></label>{/if}
    <EntityPick kind="team" blank label="Team" bind:value={t} bind:ok={teamOk} placeholder="unchanged" attrs={{ 'data-owf': 'team' }} oninput={changed} />
    {#if teams.length}<div class="chips" role="group" aria-label="Teams Pacto reads" data-owf-teams>{#each teams.slice(0, 24) as x (x)}<button type="button" class="chip" aria-current={t.trim() === x ? 'true' : undefined} data-owf-team={x} onclick={() => { t = x; teamOk = true; changed(); }}>{x}</button>{/each}{#if teams.length > 24}<span class="more">and {heldFigure('owner.teamChoices', teams.slice(24)).total} more: type to find one</span>{/if}</div>{/if}
    <!-- a pick says what it changes in words, so a second pick reads as one too (not only the chip's highlight) -->
    <!-- R4-23: the line is always there, so a pick never moves the fields below it -->
    <p class="more" role="status" data-owf-picked={'service.owner.team' in edit ? '1' : undefined}>{'service.owner.team' in edit ? `New owner: team ${t.trim()}` : owner ? `Owner now: team ${owner}` : 'Owner now: no team yet'}</p>
    {#if lost}<p class="callout warn" role="note" data-owf-lost>{lost}</p>{/if}
    <label class="fld"><span>Directly responsible person (optional)</span><input data-owf="dri" bind:value={dri} oninput={changed} placeholder="unchanged" autocomplete="off" spellcheck="false"></label></div>
  <h3 class="h4">Contact routes <span class="more" {...figAttrs('owner.contacts', name)}>{listed ? heldFigure('owner.contacts', cs).total : 'Pacto does not list them all here: they stay as the contract declares them'}</span></h3>
  {#if listed}<ul class="rows" aria-label="Contact routes">{#each cs as c, i (i)}<li><select data-owc="type:{i}" aria-label="Contact {i + 1} kind" bind:value={c.type} onchange={changed}>{#each TYPES as x (x)}<option value={x}>{x}</option>{/each}</select><input data-owc="value:{i}" aria-label="Contact {i + 1} value" bind:value={c.value} oninput={changed} autocomplete="off" spellcheck="false"><select data-owc="purpose:{i}" aria-label="Contact {i + 1} purpose" bind:value={c.purpose} onchange={changed}>{#each PURPOSES as x (x)}<option value={x}>{x || 'any purpose'}</option>{/each}</select><button type="button" class="btn sm" data-owrm={i} aria-label="Remove contact {i + 1}" onclick={() => { cs.splice(i, 1); changed(); }}>Remove</button></li>{/each}</ul>
    <button type="button" class="btn sm" data-owadd="1" onclick={() => { cs.push({ type: 'chat', value: '', purpose: '' }); changed(); }}>+ Add a contact route</button>{/if}
{/snippet}
{#snippet dlg()}
  <h2 tabindex="-1">{W.changeOwner} <span class="more">{name}</span></h2>
  {#if prop}<p class="callout" data-propose-why>{prop.why}</p>{/if}
  <ChangeFlow {flow} {kind} {name} {home} {sentences} edit={form} blocked={teamOk ? '' : 'Pick a team Pacto reads as the owner first.'} after={kind === 'service' ? { text: `The next version of ${name} waits for delivery like any other`, href: `#/delivery?svc=${encodeURIComponent(name)}`, act: 'Follow it in Delivery' } : null} />
  <details class="md"><summary>Code</summary><p class="more mono">{cli}</p></details>
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

{#if menu}<button type="button" class="ovm-i" data-owedit="{kind}:{name}" data-propose={prop ? '1' : undefined} disabled={!!blocked} data-blocked={blocked || undefined} onclick={open}>{W.changeOwner}{#if blocked || prop}<span class="more">{' · '}{blocked || prop?.why}</span>{/if}</button>{:else}<Act action="local" class={sm ? 'btn sm' : 'btn'} data-owedit="{kind}:{name}" data-propose={prop ? '1' : undefined} why={blocked} data-blocked={blocked || undefined} onclick={open}>{W.changeOwner}</Act>{#if prop}<span class="more" data-propose-why>{prop.why}</span>{/if}{/if}
