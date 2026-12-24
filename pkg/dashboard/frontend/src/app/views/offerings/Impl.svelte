<script lang="ts">
  import { readTone } from '../../data/flows/states.ts';
  import { EMPTY_LINE } from '../../data/flows/words.ts';
  import { listOf, heldFigure } from '../../data/facts.registry.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Sw from '../../kit/Sw.svelte';
  import Fold from '../../kit/Fold.svelte';
  // The offering's How it is built (#600 M15a, CI11; M16 phase 10 and 13b-2): what teams ask for (the canonical interface),
  // one node per adapter its producers file binds with the environments it serves and what it writes, and each consumer
  // configuration with a portability mark (portable, or tied to the offering or an adapter, and why). It only reads: the
  // Offerings page draws it as is, and Build's page of the offering (arrives/ImplEdit) adds the binding editor and the
  // interface's and each adapter's own actions through act and foot.
  import type { Snippet } from 'svelte';
  import { detailHref, plural } from '../../kit/kit.ts';
  import { confOf, confWords, providedBy, kindLabel, type Implementation, type Provided, knownAccounts, accountWords, type KnownAccount } from '../../data/flows/reads.ts';
  import Station from '../../kit/Station.svelte';
  // an adapter's name reads in words, as a schema key does (flow audit B6: awsRds once read as a label)
  import { labelOf } from '../../kit/SchemaForm.svelte';
  import { BUILD_LEVELS } from '../../kit/vocab.ts';
  // U28: in Build (act given), each part names its level from the one table in plain words (cold test 17 C7: no level
  // numbers), so levels 3 to 5 are found where they are changed
  const cap = (w: string) => `${w[0].toUpperCase()}${w.slice(1)}`;
  const lvw = (n: number, words: string) => (act ? `${cap(BUILD_LEVELS[n - 1][0])}: ${words}` : cap(words));

  // lv: the level Build's page shows in place (U28): 3 the interface, 4 the adapters, 5 the producer and scope; that part
  // is marked, scrolled into view and focused, and at 4 the first adapter's detail opens
  // detail: an adapter's own actions (owner, retire), inside its row's detail, so each lane shows only its status and its
  // Change (cold test 18 R18-17); pendingTo: the adapter the person's open draft moves an environment to, so the pending pill
  // sits on the adapter it changes and says from and to (R18-18)
  let { impl, name, asks = '', act, detail, pendingTo, foot, none, accounts, pending = [], lv = 2 }: { impl: Implementation; name: string; asks?: string; act?: Snippet<[Provided]>; detail?: Snippet<[Provided]>; pendingTo?: (env: string) => string; foot?: Snippet; none?: Snippet; accounts?: Snippet; pending?: string[]; lv?: number } = $props();
  let root = $state<HTMLElement>();
  $effect(() => { const n = lv; if (n < 3 || !root) return; const el = root.querySelector<HTMLElement>(`[data-lv-part="${n}"]`); if (!el) return; if (n === 4) { const d = el.querySelector('details'); if (d) d.open = true; } el.scrollIntoView?.({ block: "center" }); el.focus({ preventScroll: true }); });
  // cold test 15 C16: the paths the person's open draft changes (its fields): a row or the accounts it touches says so
  const pendingAt = (env: string) => pending.some((p) => (env ? p.startsWith(`adapters.${env}.`) : p === 'adapter' || p.startsWith('adapterValues.')));
  const accs = $derived(impl.allowedAccounts ?? []);
  // cold test 16 C19: each allowed account named by its producer and cluster, read once there is an account to name
  let known = $state<KnownAccount[]>([]);
  $effect(() => { if (accs.length) void knownAccounts().then((k) => (known = k), () => {}); });
  const nodes = $derived(providedBy(impl));
  const P = $derived(impl.portability);
</script>

<section class="sec" id="off-impl" data-impl="1" aria-labelledby="impl-h" bind:this={root}><h2 class="h4" id="impl-h">How it is built <span class="more" {...figAttrs('offering.adapters', name)} data-fig-value={heldFigure('offering.adapters', nodes).total}>1 interface · {plural(heldFigure('offering.adapters', nodes).total, 'adapter')} · everyone reads this; {act ? 'only the owner changes it' : 'its owner changes it in Build'}</span></h2>
  {#if impl.unread}<p class="callout warn" role="note">Pacto could not read the producers file ({impl.unread}), so the adapters are unknown.</p>{/if}
  <!-- each row opens its detail: the reference, the environments, what it writes, the values set beside it and its proof
       in plain words (builder round 10 C26: the boxes looked interactive and were not) -->
  <ul class="rows" data-impl-adapters="1" data-lv-part="4" class:lv-on={lv === 4} tabindex="-1">{#each nodes as a (a.key)}{@const c = confOf(a.conf.state)}{@const vs = Object.entries(a.values)}{@const an = /[a-z][A-Z]/.test(a.adapter) ? labelOf(a.adapter) : a.adapter || a.ref}<li><details class="impl-d" data-impl-row={a.key}><summary aria-label="{an}{a.version ? ` ${a.version}` : ''}, {a.where}: details"><span class="flow"><Station name="{impl.interface.name}{impl.interface.version ? ` ${impl.interface.version}` : ''}" sub={lvw(3, `what teams ask for${asks ? `: ${asks}` : ''}`)} state={readTone(impl.interface.read)} /><span class="arrow"></span><Station name="{an}{a.version ? ` ${a.version}` : ''}" sub={lvw(4, `how it is provided: ${a.where}`)} state={c[0]} />{#if a.envs.length && pendingAt(a.envs[0])}{@const to = pendingTo?.(a.envs[0]) ?? ''}<span class="pill" data-pending-draft data-pending-to={to || undefined}>{to ? `${an} → ${to}, pending in your draft` : 'pending in your draft'}</span>{/if}<span class="arrow"></span><Station name={kindLabel(a.target) || 'unknown'} sub="Writes" state={readTone(!!a.target)} /></span></summary>
    <dl class="kv impl-kv"><dt>Proof</dt><dd data-conf={a.conf.state}>{confWords(a.conf.state)}{a.conf.reason ? ` (${a.conf.reason})` : ''}.</dd><dt>Serves</dt><dd>{a.where}</dd><dt>Writes</dt><dd title={a.target || undefined}>{a.target ? `${kindLabel(a.target)} resources` : 'unknown: Pacto does not hold the adapter'}</dd>{#if vs.length}<dt>Platform values</dt><dd data-impl-values>{vs.map(([k, v]) => `${k}: ${Array.isArray(v) ? v.join(', ') : typeof v === 'object' ? JSON.stringify(v) : String(v)}`).join('; ')}</dd>{/if}<dt>Reference</dt><dd class="mono impl-ref">{a.ref}</dd></dl>{@render detail?.(a)}</details>
    <span class="s" data-bind-at={a.key}><span data-conf-word={a.conf.state}>{c[2]}</span>{#if act}{' '}{@render act(a)}{/if}</span></li>{:else}<li class="more">{impl.unread ? 'The adapters are unknown.' : EMPTY_LINE.adapters} {@render none?.()}</li>{/each}</ul>
  <p class="more" id="off-accounts" data-lv-part="5" class:lv-on={lv === 5} tabindex="-1" data-accounts={accs.join(' ') || 'any'}>{lvw(5, 'cloud accounts its claims may reach')}: {accs.length ? accs.map((a) => accountWords(a, known)).join(', ') : 'every account its producers\' identities name'}. {#if pending.includes('allowedAccounts')}<span class="pill" data-pending-draft>pending in your draft</span> {/if}{@render accounts?.()}</p>
  <p class="more" data-lv-part="3" class:lv-on={lv === 3} tabindex="-1">Services that ask for <b>{impl.interface.name}</b> get the same thing on every platform; an adapter provides it here.{impl.interface.read ? '' : ' Pacto does not hold the interface, so its version is unknown.'} {@render foot?.()}</p>
  <div class="folds"><Fold title="Which users could move to another adapter">{#snippet summary()}{P.portable} portable, {P.nonPortable} not portable{/snippet}
  {#if P.items.length}<ul class="rows" data-portability="1">{#each P.items as c (c.consumer.key + c.configuration)}<li><a class="t1" href={detailHref('svc', c.consumer.label)}>{c.consumer.label}</a><span class="r">{#if c.keysUnread}<Sw status="unknown" word="portability unknown" title={c.keysUnread} />{:else if c.portable}<Sw status="ok" word="portable" />{:else}<Sw status="warn" word="tied to {c.adapters?.length ? c.adapters.join(', ') : name}" title={(c.reasons ?? []).map((r) => `${r.code}: ${r.message}`).join('\n')} />{/if}</span><span class="s">{c.configuration} · asks for {c.via === 'interface' ? `the interface${c.environments?.length ? ` in ${c.environments.join(', ')}` : ''}` : 'the offering'}</span></li>{/each}</ul>
  {:else}<p class="more">{EMPTY_LINE.unused}</p>{/if}</Fold></div>
</section>

<style>
  /* U28: the part of the level shown in place */
  .lv-on { outline: var(--focus-ring); outline-offset: var(--sp-1); border-radius: var(--radius-sm); }
</style>
