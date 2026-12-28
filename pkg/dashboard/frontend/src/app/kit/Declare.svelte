<script module lang="ts">
  export { withdrawDraft, type DraftRef } from '../data/flows/declareFlow.svelte.ts';
</script>

<script lang="ts">
  // Declare (#600 M15l, services P3; R6-12 RC50): the fields of a declaration (an inferred offering, a template a catalog
  // holds, an unowned external system, a service's draft) drawn as the edit step of the one ChangeFlow: Review and publish
  // in the drawer, fresh sign-in, Who publishes and one Result, all projected from the planned declaration
  // (data/flows/declareFlow.svelte.ts). A service with no draft to review is declared in the builder's declare mode instead (RC09).
  import { untrack } from 'svelte';
  import { ownWant } from './acting.ts';
  import Act from './Act.svelte';
  import ChangeFlow, { type Sentence } from './ChangeFlow.svelte';
  import EntityPick from './EntityPick.svelte';
  import { openDialog } from '../ui.svelte.ts';
  import { FIRST_VERSION } from './entities.ts';
  import { FieldCheck, ruleCheck } from './fieldCheck.svelte.ts';
  import { validation, required, form } from './validation.ts';
  import { scope } from './scope.ts';
  import { W } from './words.ts';
  import { declareDoor } from './doors.ts';
  import { detailHref } from './kit.ts';
  import { createDeclareFlow, type DraftRef } from '../data/flows/declareFlow.svelte.ts';
  import { FOUND_VERB } from '../data/flows/found.ts';
  // kind: what the serviceKey names. label: the button (W.declare unless the kind has its own word, Take ownership).
  // auto: open at once (a shared ?accept=1 address). bare: no button of its own; the host calls open().
  type Props = { serviceKey: string; name: string; kind: 'service' | 'offering' | 'golden path' | 'external system'; label?: string; primary?: boolean; auto?: boolean; bare?: boolean; accept?: string[]; fromDraft?: DraftRef | null; supersedes?: DraftRef | null };
  let { serviceKey, name, kind, label: asked, primary = false, auto = false, bare = false, accept, fromDraft = null, supersedes = null }: Props = $props();
  // R7-16 (RC37): a found offering, template or external system is brought in under its kind's one verb (data/flows/found.ts)
  const label = $derived(asked ?? (kind === 'service' ? W.declare : FOUND_VERB[kind]));
  const takesOwner = $derived(kind === 'offering' || kind === 'external system');
  const takesVersion = $derived(kind === 'offering');
  let version = $state(FIRST_VERSION), owner = $state('');
  // R15-forms (RC05): the version is judged by the server's version rule (POST /api/field-check), the rule the offering
  // acceptance applies (--version), and the owner by its entity rule (a team Pacto reads), as they are typed; an external
  // system's claim names its owner (required(), the one client rule). The fields' one result is what Review waits on, in
  // the server's words (H3: no words of this form's own)
  const vc = new FieldCheck(() => (takesVersion ? ruleCheck('version', 'the offering', version, 'version') : null));
  const oc = new FieldCheck(() => (takesOwner && owner.trim() ? ruleCheck('entity', 'team', owner, 'owner') : null));
  const fv = $derived(validation([...vc.refused, required('owner', owner, 'the team that owns it', kind === 'external system'), ...oc.refused]));
  // what the page picked, read when the drawer opens (it is modal)
  type Picked = { accept?: string[]; fromDraft: DraftRef | null; supersedes: DraftRef | null };
  let picked: Picked = { fromDraft: null, supersedes: null };
  const body = () => ({
    serviceKey,
    ...(picked.accept ? { accept: picked.accept } : {}),
    ...(picked.fromDraft ? { fromDraft: picked.fromDraft } : {}),
    ...(kind === 'offering' ? { offeringAcceptance: { version: version.trim(), owner: owner.trim() || undefined } } : {}),
    ...(kind === 'external system' && owner.trim() ? { owner: owner.trim() } : {}),
  });
  // an external system is owned by the team chosen here; an edited draft always saves a new draft (it supersedes one)
  const flow = createDeclareFlow({ kind: untrack(() => kind), name: untrack(() => name), body, owner: () => (kind === 'external system' ? owner.trim() : ''), supersedes: () => picked.supersedes });
  // the version the plan publishes (a claim's first contract), named in the change's sentence so the publish button's
  // "Publish stripe 0.1.0" never comes from nowhere
  const planVer = $derived((flow.plans[0]?.c as { version?: string } | undefined)?.version ?? '');
  const title = $derived(label === W.declare ? `${W.declare} ${name}` : label === FOUND_VERB.offering ? `Offer ${name}` : `${label} of ${name}`);
  // the change in one sentence, from the fields as they read now (the review reads the plan's own words under it)
  const sentences = $derived<Sentence[]>([{ text: picked.fromDraft ? `Accept ${picked.fromDraft.tag} of ${name} as its declared contract` : kind === 'external system' ? `Take ownership of ${name} for team ${owner.trim() || '…'}: Pacto publishes ${name}${planVer ? ` ${planVer}` : ''}, its contract naming that owner; it stays an external system its vendor runs` : kind === 'offering' ? `Offer ${name} ${version.trim()} to teams${owner.trim() ? `, owned by team ${owner.trim()}` : ''}` : `Declare the ${kind} ${name}${picked.supersedes ? `, as a new draft that supersedes ${picked.supersedes.tag}` : ''}` }]);
  // R7-15: a claim names who owns an external system; it stays an external system its vendor runs, so its next step is
  // its own page (who calls it, now with a reviewer), never a service's "Deliver <name> <version>"
  const after = $derived(kind === 'external system' ? { text: `Open ${name}: changes to it now reach team ${owner.trim() || 'its owner'} for review; it stays an external system, never a service you deliver.`, href: detailHref('ext', name), act: `Open ${name}` } : null);
  // the object's page the result opens: an external system's, an offering's or a service's
  const home = $derived(kind === 'external system' ? detailHref('ext', name) : kind === 'offering' ? `#/offerings/${encodeURIComponent(name)}` : kind === 'service' ? `#/services/${encodeURIComponent(name)}` : '#/offerings');
  // R5-29 (RC09): a service is declared in one flow, the builder's declare mode, seeded with its proposed contract and opened
  // on the environment where it runs; accepting or superseding one of its drafts stays a review of that draft here
  export function open() { if (kind === 'service' && !fromDraft && !supersedes) { location.hash = declareDoor(name); return; } show(); }
  function show() {
    version = FIRST_VERSION; owner = untrack(() => scope.teams[0] ?? '');
    picked = untrack(() => ({ accept: accept ? [...accept] : undefined, fromDraft, supersedes }));
    flow.reset();
    // the drawer every publish reviews in (unified audit round 1, U31, RC03), never a centred modal of its own
    openDialog({ kind: 'custom', label: title, body: dlg, slide: true });
    // a kind with nothing to fill in (a golden path; a service, whose fields are picked on its page) plans at once
    if (!untrack(() => takesVersion || takesOwner)) void flow.preview();
  }
  // a shared address opens the drawer after the address change is handled: the frame closes any dialog on a hashchange, and
  // an effect can run between that event's listeners (ponytail: a timeout, the frame's own listener is the ceiling)
  $effect(() => { if (auto) setTimeout(open); });
  // ponytail: back from a signing login the person presses Publish again (data/freshSignIn.ts keeps the signed intent)
</script>

{#snippet fields()}
  {#if takesVersion || takesOwner}<div class="form" use:form={fv}>{#if takesVersion}<label class="fld"><span>Version</span><input data-declf="version" bind:value={version} oninput={() => flow.reset()} autocomplete="off" spellcheck="false" aria-invalid={vc.invalid('version')} aria-describedby="decl-ver-e"></label><p class="ferr" id="decl-ver-e" hidden={!vc.of('version')} data-code={vc.at('version')[0]?.code}>{vc.of('version')}</p>{/if}{#if takesOwner}<!-- R13-23 (RC50): the owner is the one team picker (kit/EntityPick), fed from the team record and refusing a team Pacto does not read; it starts at your own team --><EntityPick kind="team" label="Owner team" bind:value={owner} check={oc} field="owner" placeholder="the team that owns it" hint="Picked from the teams Pacto reads." attrs={{ 'data-declf': 'owner' }} oninput={() => flow.reset()} />{/if}</div>{/if}
{/snippet}
{#snippet dlg()}
  <!-- R13-23 (RC50): the drawer's heading carries its close control, as every ChangeFlow drawer does -->
  <header class="dlg-head"><h2 tabindex="-1">{title}</h2><button type="button" class="icon-btn" aria-label="Close" data-dclose="1">✕</button></header>
  <ChangeFlow {flow} {kind} {name} {home} {sentences} edit={fields} blocked={fv.why} ver={(flow.plans[0]?.c as { version?: string } | undefined)?.version ?? ''} {after} />
  <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

{#if !bare}<Act action={ownWant(kind === 'external system' ? 'own' : 'declare', name)} class="btn{primary ? ' primary' : ''}" data-declare={serviceKey} onclick={open}>{label}</Act>{/if}
