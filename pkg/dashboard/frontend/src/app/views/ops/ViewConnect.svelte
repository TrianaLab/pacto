<script lang="ts">
  // The mockup's viewConnect(): one Connect pattern, What → Choices → Review and publish. The kinds and their states are
  // the snapshot's (srcModel), what Pacto found are the detected providers no connected source reads yet, and a cluster
  // connects by joining the fleet (Add a cluster). Publishing any other kind is a signed source block, which arrives with
  // the declarative platform update (511-S9 through 510-S10): the flow checks the values and then says so.
  import Crumb from '../../kit/Crumb.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { withQ, pathOf } from '../../kit/kit.ts';
  import { srcModel, srcFound, SRC_FORM, connectCheck } from './ops.ts';
  import type { readSources } from '../../data/api/ops.ts';
  import type { Route } from '../../router.ts';

  let { src, route }: { src: Awaited<ReturnType<typeof readSources>>; route: Route } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string | number>) => withQ(b, o); });
  const p = $derived(route.query);
  const STEPS = ['What', 'Choices', 'Review and publish'];
  const KINDS = $derived(srcModel(src).filter((k) => !k.arrives));
  const k = $derived(KINDS.find((x) => x.id === p.get('kind')));
  const step = $derived(!k ? 1 : Math.max(1, Math.min(k.id === 'k8s' ? 2 : 3, +(p.get('step') || 1) || 1)));
  const ep = $derived(p.get('ep') ?? '');
  const CL = $derived(src.clusters);
  const members = $derived([...(CL ? [CL.hub.name || 'hub'] : []), ...(CL?.clusters ?? []).filter((c) => c.state === 'approved').map((c) => c.name || c.uid)]);
  const appl = $derived(k?.id === 'argocd' || k?.id === 'flux');
  const nss = $derived(['*', ...new Set((src.providers.meta.sources ?? []).flatMap((s) => s.namespaces ?? []))]);
  const scl = $derived(p.get('scl') || members[0] || '');
  const sns = $derived(p.get('sns') || '*');
  const bad = $derived(k && k.id !== 'k8s' ? connectCheck(ep) : null);
  const found = $derived(srcFound(src));
  const setF = (t: EventTarget | null) => { const el = t as HTMLInputElement | HTMLSelectElement | null; if (el?.dataset?.f) location.hash = withQ(pathOf(), { [el.dataset.f]: el.value, page: '' }); };
  const key = (e: KeyboardEvent) => { if (e.key === 'Enter') { e.preventDefault(); setF(e.target); } };
  $effect(() => { void step; requestAnimationFrame(() => document.querySelector<HTMLElement>('#app h1')?.focus({ preventScroll: true })); });
</script>

{#snippet nav(lbl: string | null)}<div class="actions flow-nav"><a class="btn" href={step === 1 ? '#/sources' : wq(pathOf(), { step: step - 1 })}>Back</a>{#if lbl}<a class="btn primary" data-next="1" href={wq(pathOf(), { step: step + 1 })} onclick={(e) => bad && e.preventDefault()} aria-disabled={bad ? 'true' : undefined} aria-describedby={bad ? 'nav-why' : undefined}>{lbl}</a>{/if}<p class="nav-why" id="nav-why" role="status" hidden={!bad}>{bad ? `Fix this before you continue: ${bad.code}` : ''}</p></div>{/snippet}

<Crumb parts={[['Data sources', '#/sources'], ['Connect a data source']]} /><div class="ph"><h1 tabindex="-1">Connect {k ? k.t : 'a data source'}</h1></div><p class="purpose">Pacto reads it, never writes to it; the connection is a signed declaration.</p>
<ol class="pipe" aria-label="Steps">{#each STEPS as l, i (l)}<li class={i + 1 < step ? 'done' : i + 1 === step ? 'cur' : ''}><a href={wq(pathOf(), { step: i + 1 })} aria-current={i + 1 === step ? 'step' : undefined}><span class="pn">{i + 1 < step ? '✓' : i + 1}</span>{l}</a></li>{/each}</ol>
{#if step === 1 || !k}
  <section class="sec">{#if found.length}<h2 class="h4">Found around the installation</h2><div class="cards">{#each found as f (f.id + f.where)}<a class="dcard pick" href="#/sources/connect?kind={f.id}&step=2"><h3>{f.t}</h3><p>found {f.where ? `in cluster ${f.where}` : 'around the installation'}</p></a>{/each}</div>{/if}<h2 class="h4">Every kind</h2><div class="cards">{#each KINDS as x (x.id)}<a class="dcard pick" href="#/sources/connect?kind={x.id}&step=2"><h3>{x.t}</h3><p class="more">{x.g}</p></a>{/each}</div></section>{@render nav(null)}
{:else if step === 2}
  {#if k.id === 'k8s'}<div class="form scr"><p class="callout info">A Kubernetes cluster connects by joining the fleet as a member; Pacto then reads its workloads, mesh edges and egress. <a href="#/sources/add-cluster">Add a cluster</a></p><h2 class="h4">Members Pacto reads</h2><ul class="rows">{#each members as m (m)}<li><span class="t1">{m}</span></li>{/each}</ul></div>
  {:else}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="form scr" onchange={(e) => setF(e.target)} onkeydown={key}><label class="fld"><span>Endpoint <b class="req" aria-hidden="true">*</b></span><input data-f="ep" value={ep} placeholder="https://…" spellcheck="false" autocomplete="off" aria-describedby="src-ep-e" aria-invalid={bad ? 'true' : undefined}><small>Where Pacto reads it from</small><p class="ferr" id="src-ep-e" hidden={!bad}>{#if bad}<b>{bad.code}</b> {bad.msg}{/if}</p></label>
      {#if appl}<fieldset class="fld src-scope"><legend>Scope it applies <b class="req" aria-hidden="true">*</b></legend><label class="fld"><span>Member cluster</span><select data-f="scl">{#each members as c (c)}<option value={c} selected={c === scl}>{c}{c === (CL?.hub.name || 'hub') ? ' (control plane)' : ''}</option>{/each}</select></label><label class="fld"><span>Namespace</span><select data-f="sns">{#each nss as n (n)}<option value={n} selected={n === sns}>{n === '*' ? 'every namespace (*)' : n}</option>{/each}</select></label><small>one applier per cluster and namespace</small></fieldset>{/if}
      {#each SRC_FORM[k.id] ?? [] as [f, l, ph, sets] (f)}<label class="fld"><span>{l}</span><input data-f={f} value={p.get(f) ?? ''} placeholder={ph} spellcheck="false" autocomplete="off"><small>sets <span class="mono">{sets}</span></small></label>{/each}
      <label class="fld"><span>Read as</span><select data-f="as"><option value="" selected={p.get('as') !== 'static'}>its own identity (federated, no key)</option><option value="static" selected={p.get('as') === 'static'}>a read-only token from a Secret reference</option></select></label>
      {#if p.get('as') === 'static'}<label class="fld"><span>Secret reference</span><input data-f="secret" value={p.get('secret') ?? ''} placeholder="namespace/name" spellcheck="false" autocomplete="off"><small>Pacto reads the Secret in the cluster; the token never passes through Pacto's UI or an agent</small></label>{/if}
    </div>
  {/if}
  <Cli s="pacto fleet status" mcp="pacto_fleet_status" />{@render nav(k.id === 'k8s' ? null : 'Next: preview')}
{:else}
  <section class="card"><h2 class="h4">What changes</h2><ul class="rows"><li><span class="t1">Pacto starts reading {k.g}</span></li><li><span class="t1">Answers get more complete; no service changes state until Pacto reads it</span></li><li><span class="t1">Read only: Pacto never writes to {k.t}</span></li></ul></section>
  <section class="card"><h2 class="h4">Publish the connection</h2><div class="empty" role="status" data-arrives="511-S9"><b>Connecting {k.t} arrives with the declarative platform update</b>The connection is a signed source declaration. Until Pacto publishes those, the dashboard checks your values and publishes nothing.</div></section>{@render nav(null)}
{/if}
