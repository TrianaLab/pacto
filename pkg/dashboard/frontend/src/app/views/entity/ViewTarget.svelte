<script lang="ts">
  // The mockup's viewTarget: one running workload against the revision it runs. Findings name the contract path they
  // contradict; coverage says how many checks ran, and unknown never counts as compliant.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus from '../../kit/Focus.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Sec from './Sec.svelte';
  import Sw from './Sw.svelte';
  import Fsegs from './Fsegs.svelte';
  import PagedList from './PagedList.svelte';
  import Copyable from './Copyable.svelte';
  import Pmk from './Pmk.svelte';
  import AsOf from './AsOf.svelte';
  import { plural, detailHref, q, asOfText } from '../../kit/kit.ts';
  import { STATE_WORD, type TargetModel } from '../../data/api/entity.ts';
  let { m }: { m: TargetModel } = $props();

  const TT = (c: string) => (c === 'Compliant' ? 'ok' : c === 'NonCompliant' || c === 'Invalid' ? 'err' : c === 'Warning' ? 'warn' : 'unknown');
  const fg = $derived(q().get('tfg') || '');
  const byCode = $derived.by(() => { const c = new Map<string, number>(); for (const f of m.findings) c.set(f.code, (c.get(f.code) || 0) + 1); return [...c]; });
  const exact = $derived(m.revisionMatch === 'exact');
  const replicas = $derived(m.runtime.find((r) => r.key === 'replicas')?.value);
  const has = (code: string) => m.findings.some((f) => f.code === code);
  const spec = $derived({
    center: { label: m.name, sub: `${m.tkind} · ${m.comp}`, tone: TT(m.comp) },
    lt: 'Declared', rt: 'Observed',
    left: m.service ? [{ label: `${m.service} ${m.version}`.trim(), sub: `revision match ${m.revisionMatch}`, tone: exact ? 'ok' : 'unknown', href: m.version ? `#/services/${encodeURIComponent(m.service)}/v/${m.version}` : detailHref('svc', m.service), edge: { label: 'declares' } }] : [],
    right: m.runtime.map((r) => ({ label: `${r.key} ${r.value.includes('@') ? r.value.split('@')[1].slice(0, 19) : r.value}`, sub: r.value, tone: (r.key === 'image' && has('IMAGE_DIGEST_MISMATCH') ? 'err' : 'ok'), edge: { label: 'runs' } })),
  });
  const answer = $derived(`${m.version ? `Revision ${m.version} ` : 'The revision '}${exact ? 'matched exactly: the running image digest is the published one' : 'matched by its contract annotation, not by digest'}. ${m.findings.length ? `${plural(m.findings.length, 'finding')}; each names the contract path it contradicts.` : 'No finding.'}`);
</script>

<Crumb parts={m.service ? [[m.service, detailHref('svc', m.service)], [`${m.cluster} / ${m.name}`]] : [[`${m.cluster} / ${m.name}`]]} />
<div class="ph"><h1><bdi>{m.name.length > 48 ? m.name.slice(0, 46) + '…' : m.name}</bdi></h1><span data-ent={m.service && m.comp !== 'Compliant' ? 'svc:' + m.service : undefined}><Sw status={TT(m.comp)} word={STATE_WORD[m.comp] ?? 'unknown'} /></span><span class="asof">{m.tkind} in {m.cluster}/{m.ns}<AsOf asOf={m.meta.asOf} /></span></div>
<div class="hchips"><Copyable full={m.key} shown={m.key.length > 70 ? m.key.slice(0, 68) + '…' : m.key} /></div>
{#if m.stale}<div class="banner"><Sw status="unknown" word="stale" /> Cluster {m.cluster} has not answered since {asOfText(m.evidenceAt)}; what follows is the last snapshot.</div>{/if}
{#if m.quarantined}<div class="banner err"><Sw status="err" word="quarantined" /> Pacto stopped evaluating this target after repeated contradictory evidence.</div>{/if}
<Fig question="Does what runs match what the contract declares?" {answer}><Focus {spec} /></Fig>
<div class="folds">
  <Sec id="t-find" title="Conformance findings" summary="{m.findings.length} · {byCode.map(([c, n]) => `${c} ${n}`).join(' · ') || 'none'}" open>
    <Fsegs key="tfg" opts={byCode.map(([c, n]): [string, string, number] => [c, c, n])} />
    <PagedList items={m.findings.filter((f) => !fg || f.code === fg)} key="tfp" per={10} label="findings">{#snippet row(f)}<li><span class="k"><Sw status={f.severity} word={f.severity} /> {f.code}</span><span title={f.path}>{f.path}</span><span style="grid-column:span 2" title={f.message}>{f.message}</span></li>{/snippet}</PagedList>
  </Sec>
  {#if m.coverage}<Sec id="t-cov" title="Coverage" summary="{m.coverage.evaluated} of {m.coverage.required} checks evaluated"><div class="meter" role="img" aria-label="{m.coverage.evaluated} of {m.coverage.required} evaluated"><i class={m.coverage.evaluated < m.coverage.required ? 'low' : ''} style="inline-size:{(m.coverage.evaluated / Math.max(1, m.coverage.required)) * 100}%"></i></div><p class="more">{plural(m.coverage.required - m.coverage.evaluated, 'check')} could not run: no source reports them. Unknown never counts as compliant.</p></Sec>{/if}
  <Sec id="t-rt" title="Observed runtime" summary="{m.tkind} · {replicas ?? 'unknown'} replicas · as of {asOfText(m.evidenceAt)}"><dl class="kvg">{#each m.runtime as r (r.key)}<dt>{r.key}{#if r.key === 'image'} <Pmk prov="observed" />{/if}</dt><dd>{#if r.key === 'image'}<Copyable full={r.value} />{:else}{r.value}{/if}</dd>{/each}<dt>observed</dt><dd>{asOfText(m.evidenceAt)}{m.source ? ` by ${m.source}` : ''}</dd></dl></Sec>
  <Sec id="t-lab" title="Workload labels" summary={String(m.labels.length)}><dl class="kvg">{#each m.labels as l (l.key)}<dt title={l.key}>{l.key.length > 40 ? l.key.slice(0, 38) + '…' : l.key}</dt><dd><Copyable full={l.value} shown={l.value.length > 60 ? l.value.slice(0, 58) + '…' : l.value} /></dd>{/each}</dl></Sec>
  <Sec id="t-lim" title="What Pacto cannot see" summary={plural(m.limitations.length, 'limitation')}><ul class="rows">{#each m.limitations as l, i (i)}<li><span class="t1 mono">{l.code}</span><span class="s">{l.message}</span></li>{/each}</ul></Sec>
</div>
<Cli s="pacto fleet get target:{m.key}" mcp="pacto_fleet_get" />
