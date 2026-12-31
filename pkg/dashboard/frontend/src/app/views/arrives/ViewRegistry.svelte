<script lang="ts">
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import Act from '../../kit/Act.svelte';
  import { PLATFORM } from '../../../lib/session.svelte.ts';
  import { hrefFor } from '../../router.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Empty from '../../kit/Empty.svelte';
  import { EMPTY, EMPTY_LINE } from '../../data/flows/words.ts';
  import { registryRead } from '../../data/flows/states.ts';
  import { registryState } from '../../data/flows/states.ts';
  import { fact } from '../../data/facts.registry.ts';
  import { referrersOf } from '../../data/ax/events.ts';
  import { identity } from '../../kit/human.ts';
  import { sigOf } from '../../kit/vocab.ts';
  // viewRegistry() (#600, M10b): where your platform lives, from the Audit log's registry index. The figure
  // forks the registry into one repository per kind of artifact it holds, and the records and evidence that attach as
  // referrers; the card under it is the picked repository's newest signed versions, each opening its events in the Audit
  // log. A registry Pacto could not read is unknown, never empty.
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Station from '../../kit/Station.svelte';
  import AgentLine from './AgentLine.svelte';
  import OpsCard from './OpsCard.svelte';
  import Drawer from '../../kit/Drawer.svelte';
  import ShareCatalog from './ShareCatalog.svelte';
  import type { Route } from '../../router.ts';
  import { kindWord, type Catalog, cfHref, repoPath, type RegistryData, type Repo, type RepoEvents, type Runs } from '../../data/flows/reads.ts';
  import type { DelItem } from '../../kit/del.ts';
  import { asOfText } from '../../kit/kit.ts';
  import Identifier from '../../kit/Identifier.svelte';
  import { promptOf } from '../../kit/prompts.ts';

  let { registry = null, repos = [], cur = null, events = null, ver = null, refs = null, runs = null, cat = null, catalogs = [], route = null }: { route?: Route | null; registry?: RegistryData; repos?: Repo[]; cur?: Repo | null; events?: RepoEvents; ver?: string | null; refs?: RepoEvents; runs?: Runs; cat?: Catalog | null; catalogs?: string[] } = $props();
  // delItems for build/registry: remove each catalog a block was imported from; the kernel answers what
  // from it is in use (CatalogInUse), the same plan pacto block plan catalog/<name> --action delete makes. The catalogs are
  // the catalog blocks, every one, and any other an offering names; what uses one is listed from the offerings read only when that read holds every
  // offering, and past one page the kernel's plan counts it, so a partial list never reads as the whole
  // the catalog page holds every declared offering when the served offerings.declared counts no more than it lists
  const OD = $derived(fact('offerings.declared', {}));
  const whole = $derived(!!cat && OD?.state === 'known' && (OD.total === 0 || (cat.offerings ?? []).filter((o) => o.prov === 'declared')[OD.total - 1] !== undefined));
  const dels = $derived<DelItem[]>([...new Set([...catalogs, ...(cat?.offerings ?? []).flatMap((o) => o.from ?? [])])].map((c) => ({ key: 'catalog:' + c, label: 'Remove imported catalog', verb: 'Remove', kind: 'catalog', name: c, uses: whole ? (cat?.offerings ?? []).filter((o) => o.from?.includes(c) && o.consumers > 0).map((o) => o.n) : [], usesLabel: 'Blocks from it in use', change: { kind: 'catalog', name: c, action: 'delete' } })));
  const runIn = (digest: string) => runs?.by[digest] ?? [];
  const runWords = (digest: string) => (!runs ? 'unknown: Pacto could not read the Stages' : runIn(digest).length ? runIn(digest).join(', ') : runs.partial ? 'in no environment Pacto read; the Stages read is partial' : 'in no environment Pacto read');
  const regs = $derived(registry?.registries ?? []);
  const isCur = (k: string) => cur?.k === k;
  const reg = $derived(regs.find(registryRead)?.registry ?? regs[0]?.registry ?? '');
  // a read registry list with no registry in it is none yet (settled means known); unknown only while unread
  const n = $derived(registry ? (reg ? `registry ${reg}` : 'no registry yet') : 'registry unknown');
  const href = (k: string) => '#/build/registry?' + new URLSearchParams({ repo: k }).toString();
  const verHref = (k: string, digest: string) => '#/build/registry?' + new URLSearchParams({ repo: k, ver: digest }).toString();
  // the version the drawer opens: the artifact with that digest, from the track or from its own events
  const art = $derived(ver ? (events?.events.find((e) => e.digest === ver) ?? refs?.events.find((e) => e.digest === ver && !e.subject) ?? null) : null);
  // RC12: the referrers listed are the served registry.referrers rows, the answer the heading counts
  const RF = $derived(art ? fact('registry.referrers', { object: art.digest }) : null);
  const audHref = (e: { kind: string; object?: string }) => '#/audit?' + new URLSearchParams({ type: e.kind, ...(e.object ? { obj: e.object } : {}) }).toString();
  const spec = promptOf({ kind: 'registry', name: 'the connected registries', goal: 'Summarize what the registries hold and what Pacto could not read', cmd: 'pacto fleet audit', mcp: 'pacto_fleet_audit', scope: 'read-only',
    steps: ['Read the registry index with pacto_fleet_audit.', 'Name each registry Pacto could not read and why: its events are unknown, never none.'] });
</script>

<Crumb parts={[['Build', '#/build'], ['Where your platform lives']]} /><PageHeader title="Where your platform lives" {n} asOf={registry?.asOf || undefined} ask={spec} {dels}>{#snippet actions()}<Act action={{ owner: PLATFORM, verb: 'request', what: 'a catalog' }} class="btn" href={cfHref('catalog', 1)} data-cat-import="catalog">Import a catalog</Act><ShareCatalog auto={route?.query.get('share') === '1'} />{/snippet}</PageHeader>
<p class="purpose">Every signed artifact in your registry.</p>
<Fig question="What is in your registry?" answer="One repository per kind of artifact. Versions are signed; records and evidence attach to them." key={false}>
  {#if registry}<div class="flow regflow">{#each regs as r (r.registry)}{@const rs = registryState(r)}<Station name={r.registry} sub={rs.sub} state={rs.tone} />{:else}<Empty title={EMPTY.registry.title} why={EMPTY.registry.why} act={{ label: 'Connect a registry', href: hrefFor('/build/path/sources/connect', { kind: 'oci', step: 2 }) }} />{/each}
    {#if repos.length}<span class="arrow" aria-hidden="true"></span><span class="fork">{#each repos as r (r.k)}<a class="stn st-{isCur(r.k) ? 'ok' : 'unknown'} reglink" href={href(r.k)} aria-current={isCur(r.k) ? 'true' : undefined}><b>{r.t}</b><span class="sub">{r.q || (r.k === 'records' ? 'attached records' : r.count ? 'signed versions' : 'no signed version yet')}</span></a>{/each}</span>{/if}</div>
    {#if registry.completeness !== 'complete'}<p class="more">Partial: an artifact Pacto did not read is unknown, not missing.</p>{/if}
    {#if registry.hidden}<p class="more">Some events name a service outside your view.</p>{/if}
  {:else}<p class="more">Pacto could not read the registry index: unknown, not empty.</p>{/if}
</Fig>
{#if cur}<section class="card"><h2>{cur.t} <span class="more mono">{cur.k === 'records' ? 'records attached to every artifact' : repoPath(events?.events ?? [])}</span></h2>
  {#if !events}<p class="more">Pacto could not read its versions: unknown, not none.</p>
  {:else if cur.k === 'records'}<p class="more">Records and evidence attach to the artifacts above: {[...new Set(cur.kinds.map(kindWord))].join(', ')}. Open any version to see them.</p>
  {:else if events.events.length}<ol class="vtrack">{#each events.events as e (e.digest + e.repository)}<li class="vstep" class:on={ver === e.digest}><a href={verHref(cur.k, e.digest)}><!-- R9-39: each version of one object is titled with its version, so two versions never read as one object twice --><b>{e.object ? `${e.object}${e.tags?.[0] ? ` ${e.tags[0]}` : ''}` : (e.tags ?? [])[0] || e.label}</b><span class="more">{asOfText(e.time)} · {e.actor ? identity(e.actor) : 'signer unknown'}</span><span class="more">{runIn(e.digest).length ? 'in ' + runIn(e.digest).join(', ') : (e.tags ?? []).join(', ') || e.label}</span></a></li>{/each}</ol>{#if events.total > events.events.length}<!-- one figure, one place: the versions are counted in the Audit log, their home; here is the way there --><p class="more"><a href={audHref({ kind: cur.kinds[0] ?? cur.k })} data-reg-all>Open in Audit log</a></p>{/if}
  {:else}<p class="more">{EMPTY_LINE.signed}</p>{/if}
  <AgentLine tools={['pacto_fleet_audit']} note="reads the same signed history" /></section>{/if}
<OpsCard />
{#if ver && cur}{@const close = href(cur.k)}
  <Drawer title={art ? `${art.object || art.repository} ${(art.tags ?? [])[0] ?? art.label}` : 'Version not found'} closeHref={close}>
    {#if !art}<p class="more">{refs ? 'Pacto reads no artifact with this digest in the registry: it may be deleted or outside your view.' : 'Pacto could not read this version: unknown.'}</p>
    {:else}<dl class="kvg"><dt>artifact</dt><dd><Identifier full={`oci://${art.registry}/${art.repository}${(art.tags ?? [])[0] ? ':' + (art.tags ?? [])[0] : ''}`} /></dd><dt>digest</dt><dd><Identifier full={art.digest} /></dd><dt>signed by</dt><dd>{art.actor ? identity(art.actor) : 'signer unknown'} · {sigOf(art.verdict)[1]}</dd><dt>published</dt><dd>{art.time && !art.time.startsWith('0001') ? asOfText(art.time) : 'unknown: the artifact names no date'}</dd>{#if art.action}<dt>what happened</dt><dd>{art.action}</dd>{/if}<dt>runs</dt><dd>{runWords(art.digest)}</dd></dl>
      <h3 class="h4">Attached records <span class="more" {...figAttrs('registry.referrers', art.digest)}>{#if RF}<FactFig f={RF} bare />{/if}</span></h3><FactList k="registry.referrers" at={{ object: art.digest }} page="rgp" label="the referrers of this version">{#snippet list(rows)}<ul class="rows">{#each referrersOf(rows, refs?.events ?? []) as r (r.digest)}<li title="Digest {r.digest}"><span class="t1">{kindWord(r.kind)}</span><span class="more">{r.actor ? identity(r.actor) : 'signer unknown'}</span></li>{/each}</ul>{/snippet}{#snippet none()}<p class="more">{EMPTY_LINE.referrers}</p>{/snippet}</FactList>
      <p class="more">Rolling back means promoting a previous digest through the gate.</p>{/if}
    {#snippet foot()}{#if art}<a class="btn" href={audHref(art)}>Open its events in the Audit log</a> {/if}<a class="btn" href={close}>Close</a>{/snippet}
  </Drawer>
{/if}
