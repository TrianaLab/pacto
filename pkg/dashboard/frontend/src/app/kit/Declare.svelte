<script lang="ts">
  // Declare (#600 M15l, services P3): the one flow that turns what Pacto inferred into a declared contract, for every kind
  // a person declares from a page (an inferred offering, a template a catalog holds, an unowned external system). One
  // dialog: the proposed fields (owner and version where the kind takes them), the server's plan (POST /api/fleet/declare,
  // the same call pacto_fleet_declare makes), then the write the host allows: signed by your fresh login, or a draft a
  // person accepts (signedWrite). The way back from the sign-in signs only when the plan still matches. An inferred
  // service declares on its own page, where the fields a source proposes are picked one by one.
  import { untrack } from 'svelte';
  import { openDialog } from '../ui.svelte.ts';
  import { api, type DeclareAnswer, type DeclareAcceptAnswer } from '../../lib/api.ts';
  import { runSignedWrite, resumeSignedWrite } from '../data/signedWrite.ts';
  import { forget } from '../data/core.ts';
  import { whyText } from '../data/errors.ts';
  import { scope } from './scope.ts';
  import { q, pathOf, withQ } from './kit.ts';
  import { W } from './words.ts';
  // kind: what the serviceKey names. label: the button (W.declare unless the kind has its own word, Take ownership).
  // auto: open at once (a shared ?accept=1 address).
  let { serviceKey, name, kind, label = W.declare, primary = false, auto = false }: { serviceKey: string; name: string; kind: 'offering' | 'golden path' | 'external system'; label?: string; primary?: boolean; auto?: boolean } = $props();
  const takesOwner = $derived(kind !== 'golden path');
  const takesVersion = $derived(kind === 'offering');
  let version = $state('1.0.0'), owner = $state('');
  let ans = $state<DeclareAnswer | null>(null);
  let busy = $state(false), stop = $state(''), done = $state<DeclareAcceptAnswer | null>(null);
  let refusal = $state<{ code?: string; message?: string } | null>(null);
  const body = () => ({
    serviceKey,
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
    const r = await api.fleetDeclareAccept({ ...body(), intentDigest, mode });
    if (r.refusal) { refusal = r.refusal; return; }
    done = r; forget(); window.dispatchEvent(new Event('pacto:refresh'));
  }
  const declare = () => run(async () => {
    if (!ans) return;
    stop = (await runSignedWrite(ans, { verb: 'declare', key: keep, keep: { version, owner }, back: (i) => withQ(pathOf(), { declared: i }), draft: (i) => write('draft', i) })) ?? '';
  });
  export function open() {
    version = '1.0.0'; owner = untrack(() => scope.teams[0] ?? ''); done = null; reset();
    openDialog({ kind: 'custom', label: title, body: dlg });
  }
  // a shared address opens the dialog; back from the signing login, the kept inputs are planned again and signed when the
  // plan still matches
  $effect(() => { if (auto) untrack(open); });
  $effect(() => {
    const signed = q().get('declared');
    if (!signed) return;
    untrack(() => {
      try { if (!sessionStorage.getItem(keep(signed))) return; } catch { return; }
      open();
      void run(async () => {
        stop = (await resumeSignedWrite<{ version: string; owner: string }>(signed, { verb: 'declare', key: keep, replan: async (k) => { ({ version, owner } = k); const a = await api.fleetDeclare({ ...body(), intentDigest: signed }); ans = a; return a; }, sign: () => write('sign', signed) })) ?? '';
      });
    });
  });
  const signs = $derived(ans?.signing.mode === 'fresh-login');
  const p = $derived(ans?.plan);
</script>

{#snippet dlg()}
  <h2 tabindex="-1">{label} <span class="more">{name}</span></h2><ol class="del-steps">{#each ['Fields', 'Plan', signs || !ans ? 'Sign' : 'Draft'] as s2, i (s2)}<li aria-current={i === (done ? 2 : ans ? 1 : 0) ? 'step' : undefined}>{s2}</li>{/each}</ol>
  {#if takesVersion || takesOwner}<div class="form">{#if takesVersion}<label class="fld"><span>Version</span><input data-declf="version" bind:value={version} oninput={reset} autocomplete="off" spellcheck="false"></label>{/if}{#if takesOwner}<label class="fld"><span>Owner</span><input data-declf="owner" bind:value={owner} oninput={reset} autocomplete="off" spellcheck="false" placeholder="the team that owns it"></label>{/if}</div>{/if}
  {#if refusal}<p class="callout warn" role="alert">{#if refusal.code}<b class="mono">{refusal.code}</b> {/if}{refusal.message ?? ''}</p>{/if}
  {#if stop}<p class="callout warn" role="alert">{stop}</p>{/if}
  {#if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.tag || 'a draft'}: a person signs it before it publishes.` : `Published ${done.published ?? name}${done.signed ? ', signed by you' : ''}.`}</p>
  {:else if p}<h3 class="h4">What will happen</h3><ul class="rows"><li><span class="t1">Publish {p.service} {p.version}{p.bundleRepo ? ` to ${p.bundleRepo}` : ''}{p.owner ? `, owned by ${p.owner}` : ''}</span></li>{#each p.notes ?? [] as n, i (i)}<li><span class="t1">{n}</span></li>{/each}<li><span class="more">{signs ? 'Pacto signs it as you after a fresh sign-in.' : `This dashboard cannot sign for you${ans?.signing.reason ? ` (${ans.signing.reason})` : ''}: declaring saves a draft a person accepts.`}</span></li></ul>
    {#if p.contract?.text}<details class="md"><summary>Code</summary><pre class="code">{p.contract.text}</pre></details>{/if}{/if}
  {#if ans?.command}<p class="more mono">{ans.command}</p>{/if}
  <div class="actions">{#if !done}{#if ans}<button type="button" class="btn primary" data-declare-go="1" disabled={busy} onclick={declare}>{signs ? `${label} and sign` : 'Save draft'}</button>{:else}<button type="button" class="btn primary" data-declare-plan="1" disabled={busy || (takesVersion && !version.trim())} onclick={plan}>Plan it</button>{/if}{/if}<button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn{primary ? ' primary' : ''}" data-declare={serviceKey} onclick={open}>{label}</button>
