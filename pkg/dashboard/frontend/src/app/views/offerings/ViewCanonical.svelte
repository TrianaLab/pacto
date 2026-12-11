<script lang="ts">
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  // #/interfaces/<name> and #/adapters/<name> (#600 M15a, CI11): a canonical interface with its adapters and the offerings
  // that implement it, or an adapter with the interface it implements, what it writes and where it is bound. Each binding
  // carries its conformance as the offering gate judges it: conformant, not conformant or unknown, never assumed.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { plural, withQ, detailHref } from '../../kit/kit.ts';
  import { confOf, servesOf, type CanonicalPage, type CanonCode } from '../../data/api/canonical.ts';
  import { cfHref } from '../../data/api/arrives.ts';
  import AuditSection from '../../kit/AuditSection.svelte';
  import CodeBtn from '../../kit/CodeBtn.svelte';
  import KdHist from './KdHist.svelte';
  import BuiltBy from './BuiltBy.svelte';
  import type { AuditPage } from '../../../lib/api.ts';
  import OwnerEdit from '../entity/OwnerEdit.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import { removal, type DelItem } from '../../kit/del.ts';

  let { canon, name, kind, code = null, audit = null }: { canon: CanonicalPage | null; name: string; kind: 'interface' | 'adapter'; code?: CanonCode; audit?: AuditPage | null } = $props();
  // the same catalog entity layout as an offering's page (#600 M15l D11): its tab in the crumb, Code, Audit log and History
  const tab = $derived(kind === 'interface' ? 'Interfaces' : 'Adapters');
  const spec = $derived(canon && code ? { title: canon.n, ref: code.ref, cmd: `pacto block get ${kind}/${canon.n} --detail code`, mcp: 'pacto_block_get', files: [{ name: `${canon.n}.yaml`, kind: `${kind} declarations`, text: code.text }] } : null);
  // a binding row opens the one binding editor, on the offering's page (#600 M15l D6)
  const bindHref = (o: string, env?: string) => withQ(detailHref('off', o), { bind: env || 'default' });
  const f = $derived(canon?.facts ?? {});
  // Retire and Delete (#600 M15b): what uses it is the offerings that implement the interface or bind the adapter, and an
  // interface's adapters; the kernel refuses either while anything uses it (BlockInUse)
  const what = $derived(kind === 'interface' ? 'Offerings and adapters that use it' : 'Offerings that bind it');
  const del = $derived<DelItem[]>(canon ? [
    { key: `retire-${kind}:${canon.n}`, label: `Retire ${kind}`, verb: 'Retire', kind, name: canon.n, change: removal(kind, canon.n, 'Retire', canon.v), uses: [...(f.offerings ?? []), ...(kind === 'interface' ? (f.adapters ?? []).map((a) => a.slice(a.lastIndexOf('/') + 1)) : [])], usesLabel: `${what} (they keep running)` },
    { key: `${kind}:${canon.n}`, label: `Delete ${kind}`, verb: 'Delete', kind, name: canon.n, change: removal(kind, canon.n, 'Delete'), uses: [...(f.offerings ?? []), ...(kind === 'interface' ? (f.adapters ?? []).map((a) => a.slice(a.lastIndexOf('/') + 1)) : [])], usesLabel: what },
  ] : []);
  const tally = $derived(canon ? (['conformant', 'notConformant', 'unknown'] as const).map((s) => [s, canon.bindings.filter((x) => (x.b.conformance.state || 'unknown') === s).length] as const).filter(([, n]) => n) : []);
</script>

{#if !canon}
  <div class="empty"><b>No {kind} named {name}</b><span>It is not in the catalog, or you cannot see it.</span> <a class="btn" href={withQ('#/offerings', { tab: kind === 'interface' ? 'interfaces' : 'adapters' })}>{tab}</a></div>
{:else}
  <Crumb parts={[['Offerings', '#/offerings'], [tab, withQ('#/offerings', { tab: tab.toLowerCase() })], [canon.n]]} />
  <PageHeader title={canon.n} asOf={canon.asOf}>{#snippet status()}<span class="tag">{kind}</span>{#if canon.v}<span class="more">{canon.v}</span>{/if}{/snippet}{#snippet actions()}{#if kind === 'interface'}<a class="btn" href="{cfHref('adapter', 1)}&iface={encodeURIComponent(canon.n)}" data-cat-import="adapter">Import an adapter</a>{/if}<OwnerEdit {kind} name={canon.n} summary={canon.summary ?? ''} team={canon.owner} /><DelMenu items={del}>{#snippet extra()}<a class="ovm-i" href="#/audit?obj={encodeURIComponent(canon.n)}">Show in Audit log</a>{/snippet}</DelMenu>{#if spec}<CodeBtn code={spec} />{/if}{/snippet}</PageHeader>
  <PendingDrafts {kind} name={canon.n} />
  <BuiltBy />
  <p class="purpose">{#if kind === 'interface'}What services ask for, the same on every platform: each adapter implements it on one.{:else}How the platform implements {f.interface || 'its interface'}: what it writes, where it is bound and whether it conforms.{/if}</p>
  {#if canon.partial}<p class="more" data-partial="1">Pacto could not read every offering{canon.unread.length ? ` (${canon.unread.join(', ')})` : ''}, so a binding missing here is unknown.</p>{/if}
  <section class="sec" aria-labelledby="cn-facts"><h2 class="h4" id="cn-facts">{kind === 'interface' ? 'The interface' : 'The adapter'}</h2>
    <ul class="rows">
      {#if canon.cat}<li><span class="t1">Category</span><span class="r">{canon.cat}{canon.fam ? ` · ${canon.fam}` : ''}</span></li>{/if}
      {#if kind === 'adapter'}<li><span class="t1">Implements</span><span class="r">{#if f.interface}<a href="#/interfaces/{encodeURIComponent(f.interface)}">{f.interface}</a>{:else}<span class="more">unknown</span>{/if}</span>{#if f.implements}<span class="s mono">{f.implements}</span>{/if}</li>
        <li><span class="t1">Writes</span><span class="r mono">{f.target || 'unknown'}</span>{#if f.adapter}<span class="s">adapter key {f.adapter}</span>{/if}</li>{/if}
      {#if kind === 'interface'}<li><span class="t1">Adapters</span><span class="r">{#each f.adapters ?? [] as a, i (a)}{i ? ', ' : ''}<a href="#/adapters/{encodeURIComponent(a)}">{a.slice(a.lastIndexOf('/') + 1)}</a>{:else}<span class="more">none you can see</span>{/each}</span></li>{/if}
      <li><span class="t1">Offerings</span><span class="r">{#each f.offerings ?? [] as o, i (o)}{i ? ', ' : ''}<a href="#/offerings/{encodeURIComponent(o)}">{o}</a>{:else}<span class="more">none yet</span>{/each}</span></li>
    </ul></section>
  <section class="sec" aria-labelledby="cn-b"><h2 class="h4" id="cn-b">Where it is bound <span class="more">{plural(canon.bindings.length, 'binding')}{#each tally as [s, n] (s)} · {n} {confOf(s)[2]}{/each}</span></h2>
    {#if canon.bindings.length}<ul class="rows" data-bindings="1">{#each canon.bindings as x (x.offering + x.b.at + (x.b.class ?? ''))}{@const c = confOf(x.b.conformance.state)}
      <li><a class="t1" href="#/offerings/{encodeURIComponent(x.offering)}">{x.offering}</a><span class="r"><span class="stw" title={x.b.conformance.reason || c[2]}><span class="g g-{c[0]}" aria-hidden="true">{c[1]}</span>{c[2]}</span></span><span class="s">{servesOf(x.b)}{kind === 'interface' && x.b.adapter ? ` · ${x.b.adapter}` : ''}{x.b.conformance.selfAttested ? ' · attested by its own publisher' : ''}{x.b.conformance.guarantees?.length ? ` · ${x.b.conformance.guarantees.map((g) => `${g.name} ${g.status}`).join(', ')}` : ''} · <a href={bindHref(x.offering, x.b.environment)} data-bind-open="{x.offering}|{x.b.environment || 'default'}">Change adapter</a></span></li>{/each}</ul>
    {:else}<p class="more">{canon.unread.length ? 'Unknown: Pacto could not read the offerings that bind it.' : 'No offering binds it yet.'}</p>{/if}</section>
  <AuditSection page={audit} objs={[canon.n]} ref="{kind}/{canon.n}" />
  <KdHist {kind} id={canon.n} source={code?.ref.split('@')[0].replace(/:[^:/]+$/, '') ?? ''} />
  <Cli s="pacto fleet entities --kind {kind} --text {canon.n}" mcp="pacto_fleet_get" />
{/if}
