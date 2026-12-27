<script lang="ts">
  import { sameTeam } from '../../../lib/team.ts';
  import { hrefFor } from '../../router.ts';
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
  // domain (R12-15, RC64): a service's business domain, edited here too, so owner and domain are one form (this one) on every
  // surface: the service's More menu and the builder's service panel open the same dialog, one planned change
  let { kind = 'service', name, team = '', contacts, truncated = false, summary, domain, sm = false, menu = false }: { kind?: Kind; name: string; team?: string; contacts?: Contact[]; truncated?: boolean; summary?: string; domain?: string; sm?: boolean; menu?: boolean } = $props();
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
  let t = $state(''), dri = $state(''), s = $state(''), dom = $state(''), teamOk = $state(true);
  const hasDomain = $derived(kind === 'service' && domain !== undefined);
  // U04: a pick that takes away the person's own right says so before the plan
  const lost = $derived(ownerLossWords(`this ${what}`, owner, t.trim(), (o: string) => may({ owner: o || '\u0000', verb: 'own' })));
  let cs = $state<Contact[]>([]);
  // the team picker (round 3 W15, RC38): every team Pacto reads is listed before anything is typed, one click picks it
  let teams = $state<string[]>([]);
  $effect(() => { void entityValues('team').then((v) => (teams = v ?? []), () => (teams = [])); });
  const clean = (l: Contact[]) => l.filter((c) => c.value.trim()).map((c) => ({ type: c.type, value: c.value.trim(), ...(c.purpose ? { purpose: c.purpose } : {}) }));
  // only what changed is set: a team or dri typed, the contact list when it differs (empty drops it), an emptied summary drops it
  // a new domain is the service edit's (domain), which plans the summary and the team by their service edit fields too; the
  // directly responsible person and the contact routes are set by the contract's next version alone, so they wait for a
  // second change (domainApart says so beside the fields)
  const domMoved = $derived(hasDomain && !!dom.trim() && dom.trim() !== (domain ?? ''));
  const edit = $derived.by(() => {
    const e: Record<string, unknown> = {};
    if (domMoved) {
      e.domain = dom.trim();
      if (summary !== undefined && s.trim() && s.trim() !== summary) e.summary = s.trim();
      if (t.trim() && !sameTeam(t, owner)) e.owner = t.trim();
      return e;
    }
    if (summary !== undefined && s.trim() !== summary) e['service.summary'] = s.trim() || null;
    if (t.trim() && !sameTeam(t, owner)) e['service.owner.team'] = t.trim();
    if (dri.trim()) e['service.owner.dri'] = dri.trim();
    if (listed && JSON.stringify(clean(cs)) !== JSON.stringify(clean(contacts!))) e['service.owner.contacts'] = clean(cs).length ? clean(cs) : null;
    return e;
  });
  const flow = createBlockFlow(() => [{ kind, name, edit: $state.snapshot(edit) }], { propose: () => prop?.team ?? '' });
  const changed = () => flow.reset();
  const cli = $derived(`pacto block plan ${kind}/${name}${Object.entries(edit).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  // R12-15 (RC83): a Close of a form with a pick asks first (Dialog.svelte, ui.svelte.ts closeDialog) and only Discard closes
  // it, so the form opens again on what is published; a form closed with nothing picked has nothing to keep
  const domainApart = $derived(domMoved && (!!dri.trim() || (listed && JSON.stringify(clean(cs)) !== JSON.stringify(clean(contacts ?? [])))) ? 'Change the domain first, then the directly responsible person and the contact routes in a second change: one change sets either.' : '');
  function open() {
    t = owner; dri = ''; s = summary ?? ''; dom = domain ?? ''; cs = (contacts ?? []).map((c) => ({ ...c })); flow.reset();
    openDialog({ kind: 'custom', label: `${edits} of ${name}`, body: dlg });
  }
  // the change in plain sentences, each one taken out of the draft on its own (the field goes back to what is published)
  const sentences = $derived.by((): Sentence[] => {
    const out: Sentence[] = [];
    if ('domain' in edit) out.push({ text: `Domain: ${domain || 'none'} → ${dom.trim()}`, remove: () => (dom = domain ?? '') });
    if ('summary' in edit) out.push({ text: `Summary: ${s.trim()}`, remove: () => (s = summary ?? '') });
    if ('owner' in edit) out.push({ text: `Owner: team ${owner || 'none'} → team ${t.trim()}`, remove: () => (t = owner) });
    if ('service.summary' in edit) out.push({ text: s.trim() ? `Summary: ${s.trim()}` : 'Remove the summary', remove: () => (s = summary ?? '') });
    if ('service.owner.team' in edit) out.push({ text: `Owner: team ${owner || 'none'} → team ${t.trim()}`, remove: () => (t = owner) });
    if ('service.owner.dri' in edit) out.push({ text: `Directly responsible person: ${dri.trim()}`, remove: () => (dri = '') });
    if ('service.owner.contacts' in edit) out.push({ text: `Contact routes: ${plural(clean(contacts ?? []).length, 'route')} → ${plural(clean(cs).length, 'route')}`, remove: () => (cs = (contacts ?? []).map((c) => ({ ...c }))) });
    return out;
  });
  // the fields this form edits, in words: its title names each one (an "and" list, no serial comma)
  const edits = $derived(((l: string[]) => `Change ${l.length > 1 ? `${l.slice(0, -1).join(', ')} and ${l[l.length - 1]}` : l[0]}`)(['owner', ...(summary !== undefined ? ['summary'] : []), ...(hasDomain ? ['domain'] : []), 'contact routes']));
  const home = $derived(kind === 'service' ? `#/services/${encodeURIComponent(name)}` : hrefFor(`/${kind === 'golden-path' ? 'golden-paths' : kind + 's'}/${encodeURIComponent(name)}` as `/${string}`));
  const spec = $derived(promptOf({ kind: what, name, goal: `Change the owner and contact routes of the ${what} ${name}`, person: true, personAct: `publish the new owner of ${name}`, cmd: cli, mcp: 'pacto_block_plan', steps: ['Plan the next version with pacto_block_plan (service.owner.* and service.summary edit paths).', 'Read its refusals and who it reaches.', 'Stop before publishing: a person publishes it from the dashboard or with pacto block publish.'] }));
</script>

{#snippet form()}
  <div class="form">{#if summary !== undefined}<label class="fld"><span>Summary</span><input data-owf="summary" bind:value={s} oninput={changed} placeholder="one line that says what it is for" autocomplete="off"></label>{/if}
    <EntityPick kind="team" blank label="Team" bind:value={t} bind:ok={teamOk} placeholder="unchanged" attrs={{ 'data-owf': 'team' }} oninput={changed} />
    <!-- R12-15 (RC64): the team chips sit under their own label, never under the Summary field above them -->
    {#if teams.length}<p class="more" id="owf-teams-l">Or pick one of the teams Pacto reads:</p><div class="chips" role="group" aria-labelledby="owf-teams-l" data-owf-teams>{#each teams.slice(0, 24) as x (x)}<button type="button" class="chip" data-dirties aria-current={t.trim() === x ? 'true' : undefined} data-owf-team={x} onclick={() => { t = x; teamOk = true; changed(); }}>{x}</button>{/each}{#if teams.length > 24}<span class="more">and more: type to find one</span>{/if}</div>{/if}
    <!-- a pick says what it changes in words, so a second pick reads as one too (not only the chip's highlight) -->
    <!-- R4-23: the line is always there, so a pick never moves the fields below it -->
    <p class="more" role="status" data-owf-picked={'service.owner.team' in edit ? '1' : undefined}>{'service.owner.team' in edit ? `New owner: team ${t.trim()}` : owner ? `Owner now: team ${owner}` : 'Owner now: no team yet'}</p>
    {#if lost}<p class="callout warn" role="note" data-owf-lost>{lost}</p>{/if}
    {#if hasDomain}<label class="fld"><span>Domain</span><input data-owf="domain" bind:value={dom} oninput={changed} placeholder="e.g. payments" autocomplete="off" spellcheck="false"><small>The business area it belongs to. Home groups services by it.</small></label>{#if domainApart}<p class="ferr" data-owf-apart>{domainApart}</p>{/if}{/if}
    <label class="fld"><span>Directly responsible person (optional)</span><input data-owf="dri" bind:value={dri} oninput={changed} placeholder="unchanged" autocomplete="off" spellcheck="false"></label></div>
  <h3 class="h4">Contact routes{#if !listed}{' '}<span class="more">Pacto does not list them all here: they stay as the contract declares them</span>{/if}</h3>
  {#if listed}<ul class="rows" aria-label="Contact routes">{#each cs as c, i (i)}<li><select data-owc="type:{i}" aria-label="Contact {i + 1} kind" bind:value={c.type} onchange={changed}>{#each TYPES as x (x)}<option value={x}>{x}</option>{/each}</select><input data-owc="value:{i}" aria-label="Contact {i + 1} value" bind:value={c.value} oninput={changed} autocomplete="off" spellcheck="false"><select data-owc="purpose:{i}" aria-label="Contact {i + 1} purpose" bind:value={c.purpose} onchange={changed}>{#each PURPOSES as x (x)}<option value={x}>{x || 'any purpose'}</option>{/each}</select><button type="button" class="btn sm" data-dirties data-owrm={i} aria-label="Remove contact {i + 1}" onclick={() => { cs.splice(i, 1); changed(); }}>Remove</button></li>{/each}</ul>
    <button type="button" class="btn sm" data-dirties data-owadd="1" onclick={() => { cs.push({ type: 'chat', value: '', purpose: '' }); changed(); }}>+ Add a contact route</button>{/if}
{/snippet}
{#snippet dlg()}
  <!-- R14-18 (RC64): the dialog is named for every field it edits, never "Change owner" over a summary, domain and contacts -->
  <h2 tabindex="-1" data-ow-title>{edits} <span class="more">{name}</span></h2>
  {#if prop}<p class="callout" data-propose-why>{prop.why}</p>{/if}
  <ChangeFlow {flow} {owner} {kind} {name} {home} {sentences} edit={form} blocked={!teamOk ? 'Pick a team Pacto reads as the owner first.' : domainApart} after={kind === 'service' && sentences.length ? { text: `The next version of ${name} waits for delivery like any other`, href: '#/delivery', act: 'Follow it in Delivery' } : null} />
  <details class="md"><summary>Code</summary><p class="more mono">{cli}</p></details>
  <div class="actions"><AgentPrompt {spec} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

{#if menu}<button type="button" class="ovm-i" data-owedit="{kind}:{name}" data-propose={prop ? '1' : undefined} disabled={!!blocked} data-blocked={blocked || undefined} onclick={open}>{W.changeOwner}{#if blocked || prop}<span class="more">{' · '}{blocked || prop?.why}</span>{/if}</button>{:else}<Act action="local" class={sm ? 'btn sm' : 'btn'} data-owedit="{kind}:{name}" data-propose={prop ? '1' : undefined} why={blocked} data-blocked={blocked || undefined} onclick={open}>{W.changeOwner}</Act>{#if prop}<span class="more" data-propose-why>{prop.why}</span>{/if}{/if}
