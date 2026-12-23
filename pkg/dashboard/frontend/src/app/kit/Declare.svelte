<script module lang="ts">
  import { ownWant } from './acting.ts';
  import { send } from '../data/write.ts';
  import { api, type DeclareAnswer, type DeclareAcceptAnswer } from '../../lib/api.ts';
  export type DraftRef = { tag: string; digest: string };
  // withdrawDraft closes a declaration draft; the workload stays inferred. It answers Pacto's refusal, or null.
  export async function withdrawDraft(serviceKey: string, intentDigest: string, fromDraft: DraftRef) {
    const r = await send('fleetDeclareAccept', { serviceKey, intentDigest, mode: 'withdraw', fromDraft });
    return r.refusal ?? null;
  }
</script>

<script lang="ts">
  import Cli from './Cli.svelte';
  import Act from './Act.svelte';
  // Declare (#600 M15l, services P3): the one flow that turns what Pacto inferred into a declared contract, for every kind
  // a person declares from a page (an inferred offering, a template a catalog holds, an unowned external system). One
  // dialog: the proposed fields (owner and version where the kind takes them), the server's plan (POST /api/fleet/declare,
  // an agent plans the same block with pacto_block_plan), then the write the host allows: signed by your fresh login, or a draft a
  // person accepts (signedWrite). The way back from the sign-in signs only when the plan still matches. An inferred
  // service picks the fields a source proposes on its own page (accept), and may accept one of its drafts (fromDraft) or
  // save a draft that supersedes one (supersedes: withdrawn once the new draft is saved).
  import { untrack } from 'svelte';
  import { openDialog, toast } from '../ui.svelte.ts';
  import { runSignedWrite, resumeSignedWrite } from '../data/signedWrite.ts';
  import { forget } from '../data/core.ts';
  import { whyText } from '../data/errors.ts';
  import Refusal from './Refusal.svelte';
  import EntityPick from './EntityPick.svelte';
  import { semverWhy, nextVersion } from './entities.ts';
  import { scope } from './scope.ts';
  import { q, pathOf, withQ } from './kit.ts';
  import { W } from './words.ts';
  import { consumeParam } from '../data/urlParams.ts';
  import { declareDoor } from './doors.ts';
  // kind: what the serviceKey names. label: the button (W.declare unless the kind has its own word, Take ownership).
  // auto: open at once (a shared ?accept=1 address). bare: no button of its own; the host calls open().
  type Props = { serviceKey: string; name: string; kind: 'service' | 'offering' | 'golden path' | 'external system'; label?: string; primary?: boolean; auto?: boolean; bare?: boolean; accept?: string[]; fromDraft?: DraftRef | null; supersedes?: DraftRef | null };
  let { serviceKey, name, kind, label = W.declare, primary = false, auto = false, bare = false, accept, fromDraft = null, supersedes = null }: Props = $props();
  const takesOwner = $derived(kind === 'offering' || kind === 'external system');
  const takesVersion = $derived(kind === 'offering');
  let version = $state(nextVersion()), owner = $state(''), ownerOk = $state(true);
  // the version reads semver and the owner names a team Pacto reads (EntityPick), before anything is planned
  const verWhy = $derived(takesVersion ? semverWhy(version) : '');
  const fieldWhy = $derived(verWhy || (takesOwner && !ownerOk ? 'Pick an owner team Pacto reads first.' : ''));
  let ans = $state<DeclareAnswer | null>(null);
  let busy = $state(false), stop = $state(''), done = $state<DeclareAcceptAnswer | null>(null);
  let refusal = $state<{ code?: string; message?: string } | null>(null), note = $state('');
  // what the page picked, read when the dialog opens (it is modal) and kept across the sign-in
  type Picked = { accept?: string[]; fromDraft: DraftRef | null; supersedes: DraftRef | null };
  let picked: Picked = { fromDraft: null, supersedes: null };
  const body = () => ({
    serviceKey,
    ...(picked.accept ? { accept: picked.accept } : {}),
    ...(picked.fromDraft ? { fromDraft: picked.fromDraft } : {}),
    ...(kind === 'offering' ? { offeringAcceptance: { version: version.trim(), owner: owner.trim() || undefined } } : {}),
    ...(kind === 'external system' && owner.trim() ? { owner: owner.trim() } : {}),
  });
  const keep = (i: string) => `pacto-declare:${serviceKey}:${i}`;
  const title = $derived(label === W.declare ? `${W.declare} ${name}` : `${label} of ${name}`);
  const reset = () => { ans = null; stop = ''; refusal = null; };
  async function run(f: () => Promise<void>) {
    if (busy) return;
    busy = true; stop = ''; refusal = null;
    try { await f(); } catch (e) { stop = whyText(e); } finally { busy = false; }
  }
  const plan = () => run(async () => {
    const a = await api.fleetDeclare(body());
    if (a.refusal || !a.plan) { refusal = a.refusal ?? { message: `Pacto has no plan to declare ${name}` }; return; }
    ans = a;
  });
  async function write(mode: 'sign' | 'draft', intentDigest: string) {
    const r = await send('fleetDeclareAccept', { ...body(), intentDigest, mode });
    if (r.refusal) { refusal = r.refusal; return; }
    const sup = picked.supersedes;
    if (r.draft && sup) { const w = await withdrawDraft(serviceKey, intentDigest, sup); note = w ? ` ${sup.tag} stays open: ${w.message || w.code}` : ` It supersedes ${sup.tag}, now withdrawn.`; }
    done = r; forget();
    // the page redraws the declared object (its Declare can leave the page with the dialog), so the toast says it too
    toast(r.draft ? `Saved ${r.tag || 'a draft'} of ${name}: a person signs it before it publishes` : `Declared ${name}${r.published ? `: published ${r.published}` : ''}${r.signed ? ', signed by you' : ''}`, 6000);
    window.dispatchEvent(new Event('pacto:refresh'));
  }
  const declare = () => run(async () => {
    if (!ans) return;
    stop = (await runSignedWrite(ans, { verb: 'declare', key: keep, keep: { version, owner, ...picked }, back: (i) => withQ(pathOf(), { declared: i }), draft: (i) => write('draft', i) })) ?? '';
  });
  // R5-29 (RC09): a service is declared in one flow, the builder's declare mode, seeded with its proposed contract and opened
  // on the environment where it runs; accepting or superseding one of its drafts stays a review of that draft here
  export function open() { if (kind === 'service' && !fromDraft && !supersedes) { location.hash = declareDoor(name); return; } show(true); }
  function show(planNow: boolean) {
    version = nextVersion(); owner = untrack(() => scope.teams[0] ?? ''); done = null; note = ''; reset();
    picked = untrack(() => ({ accept: accept ? [...accept] : undefined, fromDraft, supersedes }));
    // the drawer every publish reviews in (unified audit round 1, U31, RC03), never a centred modal of its own
    openDialog({ kind: 'custom', label: title, body: dlg, slide: true });
    // a kind with nothing to fill in the dialog (a golden path; a service, whose fields are picked on its page) plans at once
    if (planNow && !untrack(() => takesVersion || takesOwner)) void plan();
  }
  // a shared address opens the dialog; back from the signing login, the kept inputs are planned again and signed when the
  // plan still matches. Both open after the address change is handled: the frame closes any dialog on a hashchange, and
  // an effect can run between that event's listeners (ponytail: a timeout, the frame's own listener is the ceiling).
  $effect(() => { if (auto) setTimeout(open); });
  $effect(() => {
    const signed = q().get('declared');
    if (!signed) return;
    untrack(() => {
      consumeParam('declared');
      try { if (!sessionStorage.getItem(keep(signed))) return; } catch { return; }
      setTimeout(() => { show(false); void run(async () => {
        stop = (await resumeSignedWrite<{ version: string; owner: string } & Picked>(signed, { verb: 'declare', key: keep, replan: async (k) => { ({ version, owner } = k); picked = { accept: k.accept, fromDraft: k.fromDraft ?? null, supersedes: k.supersedes ?? null }; const a = await api.fleetDeclare({ ...body(), intentDigest: signed }); ans = a; return a; }, sign: () => write('sign', signed) })) ?? '';
      }); });
    });
  });
  const signs = $derived(ans?.signing.mode === 'fresh-login');
  // where you may sign, you may still save a draft for the owner instead (a service you do not own)
  const drafts = $derived(!!ans?.write.available && !ans?.noDraft);
  const saveDraft = () => run(async () => { const i = ans?.plan?.intentDigest; if (i) await write('draft', i); });
  const p = $derived(ans?.plan);
  // the object's page the result opens: an external system's, an offering's or a service's
  const home = $derived(kind === 'external system' ? `#/externals/${encodeURIComponent(name)}` : kind === 'offering' ? `#/offerings/${encodeURIComponent(name)}` : kind === 'service' ? `#/services/${encodeURIComponent(name)}` : '');
</script>

{#snippet dlg()}
  <h2 tabindex="-1">{label} <span class="more">{name}</span></h2><ol class="del-steps cf-steps">{#each ['Edit', 'Review and publish', 'Result'] as s2, i (s2)}<li aria-current={i === (done ? 2 : ans ? 1 : 0) ? 'step' : undefined}>{s2}</li>{/each}</ol>
  {#if takesVersion || takesOwner}<div class="form">{#if takesVersion}<label class="fld"><span>Version</span><input data-declf="version" bind:value={version} oninput={reset} autocomplete="off" spellcheck="false" aria-invalid={verWhy ? 'true' : undefined} aria-describedby="decl-ver-e"></label><p class="ferr" id="decl-ver-e" hidden={!verWhy}>{verWhy}</p>{/if}{#if takesOwner}<EntityPick kind="team" label="Owner" bind:value={owner} bind:ok={ownerOk} placeholder="the team that owns it" attrs={{ 'data-declf': 'owner' }} oninput={reset} />{/if}</div>{/if}
  {#if refusal}<Refusal r={refusal} tone="warn" />{/if}
  {#if stop}<p class="callout warn" role="alert">{stop}</p>{/if}
  {#if done}{@const dg = (done.published ?? '').split('@')[1] ?? ''}<div class="cf-result" role="status" data-cf-result={done.draft ? 'Draft' : 'Published'}><p class="callout ok" data-declare-done="1"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.tag || 'a draft'}: a person signs it before it publishes.${note}` : `Published ${name}${done.signed ? ', signed by you' : ''}.`}</p>
    <!-- one result with its links, as ChangeFlow's: the object and its Audit log entry, never a raw digest (U31) -->
    <p class="actions"><a class="btn" href={withQ('#/audit', { q: dg || name, focus: dg })} data-cf-audit="1">See in Audit log</a>{#if home}<a class="btn" href={home} data-cf-home="1">Open {name}</a>{/if}</p></div>
  {:else if p}<h3 class="h4">What changes <span class="more">{1 + (p.notes?.length ?? 0)}</span></h3><ul class="rows cf-sents"><li><span class="t1">Publish {p.service} {p.version}{p.bundleRepo ? ` to ${p.bundleRepo}` : ''}{p.owner ? `, owned by ${p.owner}` : ''}</span></li>{#each p.notes ?? [] as n, i (i)}<li><span class="t1">{n}</span></li>{/each}<li><span class="more">{signs ? `Pacto signs it as you after a fresh sign-in${drafts ? '; Save draft leaves it for a person who may update it instead' : ''}.` : `This dashboard cannot sign for you${ans?.signing.reason ? ` (${ans.signing.reason})` : ''}: declaring saves a draft a person accepts.`}</span></li></ul>
    {#if p.contract?.text}<details class="md"><summary>Code</summary><pre class="code">{p.contract.text}</pre></details>{/if}{/if}
  {#if ans?.command}<Cli s={ans.command} />{/if}
  <div class="actions">{#if !done}{#if ans}<button type="button" class="btn primary" data-declare-go="1" data-declare-save={signs ? undefined : '1'} disabled={busy} onclick={declare}>{signs ? `${label} and sign` : 'Save draft'}</button>{#if signs && drafts}<button type="button" class="btn" data-declare-draft="1" data-declare-save="1" disabled={busy} onclick={saveDraft}>Save draft</button>{/if}{:else}<Act action="local" class="btn primary" data-declare-plan="1" {busy} why={fieldWhy} onclick={plan}>Plan it</Act>{/if}{/if}<button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

{#if !bare}<Act action={ownWant(kind === 'external system' ? 'own' : 'declare', name)} class="btn{primary ? ' primary' : ''}" data-declare={serviceKey} onclick={open}>{label}</Act>{/if}
