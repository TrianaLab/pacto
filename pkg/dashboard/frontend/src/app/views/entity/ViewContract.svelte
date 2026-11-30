<script lang="ts">
  // The mockup's viewContract for a service's current contract and for one revision (v/<version>): what it offers and
  // needs with its completeness ring, how it changed over time, then every section folded. The Code view is the
  // revision's own pacto.yaml from the server, byte for byte. The full history strip, the compare panel and the
  // sections the API does not answer yet (environments matrix, provenance and inventory, accepted ranges, field
  // provenance) arrive with phase M6 and their stories.
  import Crumb from '../../kit/Crumb.svelte';
  import Strip4 from '../../kit/Strip4.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Station from '../../kit/Station.svelte';
  import Sec from './Sec.svelte';
  import Sw from './Sw.svelte';
  import Fsegs from './Fsegs.svelte';
  import Filt from './Filt.svelte';
  import PagedList from './PagedList.svelte';
  import Ring from './Ring.svelte';
  import Copyable from './Copyable.svelte';
  import Pmk from './Pmk.svelte';
  import CodeBtn from './CodeBtn.svelte';
  import AsOf from './AsOf.svelte';
  import { plural, fmt, detailHref, q, withQ, pathOf, G } from '../../kit/kit.ts';
  import type { ContractModel } from '../../data/api/entity.ts';
  let { m }: { m: ContractModel } = $props();

  const p = $derived(q());
  const anyQ = (...ks: string[]) => ks.some((k) => p.get(k));
  const declared = $derived(m.completeness.filter(([, s]) => s === 'declared').length);
  // one drill per cause: every gap opens the same story, so only the first gap's glyph carries it (two 24 px marks in a row overlap)
  const firstGap = $derived(m.completeness.find(([, s]) => s === 'missing')?.[0]);
  const nOps = $derived(m.ifaces.reduce((a, i) => a + (i.ops ?? 0), 0));
  const capped = (arr: FocusNode[], more: string): FocusNode[] => (arr.length > 7 ? arr.slice(0, 6).concat([{ label: `${arr.length - 6} more`, sub: more, tone: 'none', more: true, href: withQ(pathOf(), { table: '1' }) }]) : arr);
  const spec = $derived({
    center: { label: `${m.name} ${m.version}`, sub: `${declared} of ${m.completeness.length} sections · ${m.valid ? 'valid' : 'invalid'}`, tone: m.status?.wd ? 'warn' : 'accent' },
    lt: 'Offers', rt: 'Needs',
    left: capped(m.ifaces.map((i) => ({ label: i.name, sub: `${i.type} · ${i.ops == null ? 'operations unknown' : plural(i.ops, 'operation')}`, tone: i.ops == null ? 'unknown' : 'ok', edge: { label: i.visibility } })), 'interfaces'),
    right: capped(m.deps.map((d): FocusNode => d.ext ? { label: d.name, sub: 'external system', tone: 'reference', ent: 'ext:' + d.name, edge: { label: `${d.required ? 'required' : 'optional'} · external`, style: d.required ? 'solid' : 'dash' } } : { label: d.name, sub: d.rangeStatus.replace(/-/g, ' '), tone: d.rangeStatus === 'out-of-range' ? 'warn' : d.rangeStatus === 'in-range' ? 'ok' : 'unknown', ent: 'svc:' + d.name, href: detailHref('svc', d.name), edge: { label: `${d.required ? '' : 'optional · '}${d.compatibility ? 'accepts ' + d.compatibility : 'declared'}`, style: d.required ? 'solid' : 'dash', tone: d.rangeStatus === 'out-of-range' ? 'warn' : d.rangeStatus === 'unknown' ? 'unknown' : 'none', pk: d.rangeStatus === 'out-of-range' ? `range:${m.name}:${d.name}` : undefined } }), 'in the table view'),
  });
  const answer = $derived(`${plural(m.ifaces.length, 'interface')}${m.ifaces.length ? ` (${[...new Set(m.ifaces.map((i) => i.type))].join(', ')})` : ''} with ${fmt(nOps)} known operations; ${plural(m.deps.length, 'dependency', 'dependencies')}, ${m.deps.filter((d) => !d.required).length} optional${m.hiddenDeps ? `, ${m.hiddenDeps} hidden by your permissions` : ''}.`);
  const dpf = $derived(p.get('dpf') || '');
  const cnt = (f: (d: ContractModel['deps'][number]) => boolean) => m.deps.filter(f).length;
  const mq = $derived((p.get('mdq') || '').toLowerCase());
  const errs = $derived(m.findings.filter((f) => f.severity === 'error'));
  const steps = $derived((m.history?.groups ?? []).flatMap((g) => g.steps ?? []));
  const TONE: Record<string, string> = { breaking: 'err', unknown: 'unknown', potential: 'unknown', held: 'warn' };
  const SEC: Record<string, string> = { readiness: 'c-readiness', interfaces: 'c-ifaces', dependencies: 'c-deps', configuration: 'c-config' };
</script>

<Crumb parts={[[m.name, detailHref('svc', m.name)], [`contract ${m.version}`]]} />
<div class="ph"><h1>{m.name} <span class="ver2">{m.version}</span></h1>{#if m.current}<span class="tag">current</span>{:else}<span class="tag dash">earlier revision</span>{/if}<span class="asof"><AsOf asOf={m.meta.asOf} /></span><a class="tag" href="#c-validation"><Sw status={m.valid ? 'ok' : 'err'} word={m.valid ? 'valid' : 'invalid'} /></a><span class="ph-actions">{#if m.team}<a class="btn" href={detailHref('team', m.team)}>{m.team}</a>{/if}<CodeBtn code={m.code} /></span></div>
<Strip4 name={m.name} status={m.status} />
<div class="hchips">{#if m.digest}<Copyable full={m.digest} shown={m.digest.slice(0, 23) + '…'} />{/if}{#if m.pactoVersion}<span class="more">pactoVersion {m.pactoVersion}</span>{/if}</div>
{#if !m.valid && errs.length}<div class="banner err"><Sw status="err" word="invalid" /> {plural(errs.length, 'error')}. <a href="{withQ(pathOf(), { vfp: '' })}#c-validation">First finding: {errs[0].message}</a></div>{/if}
<Fig question="What does {m.name} {m.version} offer, and what does it need?" {answer}>
  <Focus {spec} />
  {#snippet aside()}<div class="ringwrap"><Ring parts={m.completeness} /></div><ul class="rlist">{#each m.completeness as [k, s] (k)}<li><span class="g g-{s === 'missing' ? 'warn' : s === 'declared' ? 'ok' : 'unknown'}" data-drill={s === 'missing' && k === firstGap ? `gap:${m.name}` : undefined}>{s === 'missing' ? '▲' : s === 'declared' ? '✓' : '?'}</span><a href="#{SEC[k] ?? 'c-meta'}">{k}</a> <Pmk prov={s === 'declared' ? 'declared' : 'inferred'} worded={false} /><span class="more">{s}</span></li>{/each}</ul><p class="more">{declared} of {m.completeness.length} sections declared. Completeness counts what the contract declares; whether readiness passes is part of Contract valid above.</p>{/snippet}
</Fig>
{#if m.history}<Fig question="How has this contract changed over time?" answer="{plural(m.history.revisions, 'revision')}; {steps.filter((s) => s.class === 'breaking').length} breaking (✕) among the ones read.{m.history.completeness === 'partial' ? ' Partial: a missing revision is unknown.' : ''}" key={false}>
  <div class="vrow" role="list">{#each steps as h (h.key)}{@const t = TONE[h.class] ?? 'ok'}<span class="vlink vl2-{t}" role="listitem"><span class="g g-{t}" title="{h.class}{h.reason ? ': ' + h.reason : ''}">{G[t]}</span></span><span class="vs2 {h.version === m.version ? 'on' : ''}"><a class="vstep2" data-ver={h.version} href="#/services/{encodeURIComponent(m.name)}/v/{h.version}" title="{h.version}{h.digest ? ' · ' + h.digest : ''}"><b>{h.version}</b>{#if h.digest}<span class="more mono">{h.digest.slice(0, 15)}</span>{/if}</a></span>{/each}</div>
</Fig>{/if}
<div class="folds">
  <Sec id="c-ifaces" title="Interfaces and operations" summary="{m.ifaces.length} interfaces · {fmt(nOps)} operations" open={anyQ('opi')}>
    <div class="cards">{#each m.ifaces as i (i.name)}<div class="dcard"><h3>{i.name} <Pmk prov="declared" /></h3><dl class="kvg"><dt>type</dt><dd>{i.type}</dd><dt>ref</dt><dd><Copyable full={i.ref} /></dd><dt>visibility</dt><dd>{i.visibility}</dd><dt>operations</dt><dd>{#if i.ops == null}<span class="g g-unknown">?</span> document unreadable{:else}{fmt(i.ops)}{/if}</dd></dl></div>{/each}</div>
  </Sec>
  <Sec id="c-deps" title="Dependencies" summary="{m.deps.length} · {cnt((d) => !d.required)} optional · {cnt((d) => !!d.unresolved)} unresolved{m.hiddenDeps ? ` · ${m.hiddenDeps} hidden` : ''}" open={anyQ('dpf', 'dpfp')}>
    <Fsegs key="dpf" opts={[['in-range', '✓ in range', cnt((d) => d.rangeStatus === 'in-range')], ['out-of-range', '✕ out of range', cnt((d) => d.rangeStatus === 'out-of-range')], ['unknown', '? unknown', cnt((d) => d.rangeStatus === 'unknown')], ['unresolved', '✕ unresolved', cnt((d) => !!d.unresolved)], ['optional', 'optional', cnt((d) => !d.required)]]} />
    {#if m.hiddenDeps}<p class="more">{m.hiddenDeps} more dependencies are hidden by your permissions.</p>{/if}
    <PagedList items={m.deps.filter((d) => !dpf || (dpf === 'optional' ? !d.required : dpf === 'unresolved' ? d.unresolved : d.rangeStatus === dpf))} key="dpfp" per={12} label="dependencies">{#snippet row(d)}<li class="dep" data-dep={d.name}><span class="k"><a href={detailHref(d.ext ? 'ext' : 'svc', d.name)} data-ent="{d.ext ? 'ext' : 'svc'}:{d.name}">{d.name}</a> <Pmk prov={d.recon === 'observed' ? 'observed' : 'declared'} tip={d.recon === 'observed' ? 'Observed, not declared' : d.recon === 'both' ? 'Declared and observed' : 'Declared, not observed'} /></span><span>{d.compatibility ? `accepts ${d.compatibility}` : ''}</span><span><Sw status={d.rangeStatus} word={d.rangeStatus.replace(/-/g, ' ')} /></span><span>{d.required ? 'required' : 'optional'}</span></li>{/snippet}</PagedList>
  </Sec>
  <Sec id="c-config" title="Configuration and policies" summary="{m.configs.length} blocks">
    <div class="cards">{#each m.configs as c (c.name)}<div class="dcard"><h3>{c.name} <Pmk prov="declared" /></h3><dl class="kvg"><dt>required</dt><dd>{c.required ? 'required' : 'optional'}</dd>{#if c.schema}<dt>schema</dt><dd><Copyable full={c.schema} /></dd>{/if}{#if c.ref}<dt>ref</dt><dd><Copyable full={c.ref} /></dd>{/if}</dl></div>{/each}</div>
  </Sec>
  <Sec id="c-readiness" title="Readiness" summary={m.readiness ? `score ${m.readiness.score} of min ${m.readiness.minScore} · ${m.readiness.score >= m.readiness.minScore ? 'passing' : 'below minimum'}` : 'not declared'}>
    {#if m.readiness}{@const R = m.readiness}<div class="rbar"><div class="meter" role="img" aria-label="Score {R.score} against minimum {R.minScore}"><i class={R.score >= R.minScore ? '' : 'low'} style="inline-size:{R.score}%"></i><b style="left:{R.minScore}%" data-l="min {R.minScore}"></b></div><span><Sw status={R.score >= R.minScore ? 'ok' : 'err'} word={R.score >= R.minScore ? 'passing' : 'below minimum'} /> score <b>{R.score}</b> of 100 · min {R.minScore} · {#if R.expired}<span class="g g-warn">▲</span> expired {R.expires}{:else}expires {R.expires}{/if}</span></div>
    {:else}<p><Sw status="warn" word="not declared" /> <a href={withQ(pathOf(), { drill: 'gap:' + m.name })}>See what it blocks</a></p>{/if}
  </Sec>
  <Sec id="c-validation" title="Validation and checks" summary="{m.valid ? 'valid' : 'invalid'} · {m.findings.length} findings" open={anyQ('vfp') || !m.valid}>
    <div class="flow">{#each m.stages as s, i (s.name)}{#if i}<span class="arrow"></span>{/if}<Station name={s.name} sub={s.status === 'pass' ? 'passed' : s.status === 'skip' ? 'skipped' : 'failed'} state={s.status === 'pass' ? 'ok' : s.status === 'skip' ? 'unknown' : 'err'} />{/each}</div>
    <h3 class="h4">Findings <span class="more">{m.findings.length}</span></h3>{#if m.findings.length}<PagedList items={m.findings} key="vfp" per={10} label="findings">{#snippet row(f, k)}<li id="vf-{k}"><span class="k"><Sw status={f.severity} word={f.severity} /> {f.code}</span><span title={f.path}>{f.path}</span><span></span><span></span><span class="sub">{f.message}</span></li>{/snippet}</PagedList>{:else}<p class="more">No finding.</p>{/if}
  </Sec>
  <Sec id="c-meta" title="Metadata and extensions" summary="{m.metadata.length} keys" open={anyQ('mdq', 'mdp')}>
    <div class="bar"><Filt key="mdq" ph="Search {m.metadata.length} keys" /></div><PagedList items={m.metadata.filter((x) => !mq || (x.key + x.value).toLowerCase().includes(mq))} key="mdp" per={50} label="metadata keys">{#snippet row(x)}<li><span class="k" title={x.key}>{x.key}</span><span style="grid-column:span 3"><Copyable full={x.value || '""'} shown={(x.value || '""').length > 64 ? x.value.slice(0, 62) + '…' : x.value || '""'} /></span></li>{/snippet}</PagedList>
  </Sec>
</div>
<Tv n="{m.ifaces.length + m.deps.length} rows"><Table cols={[{ l: 'Interface', w: '30%', v: (i) => i.name }, { l: 'Type', w: '20%', v: (i) => i.type }, { l: 'Visibility', w: '20%', v: (i) => i.visibility }, { l: 'Operations', w: '30%', num: true, v: (i) => (i.ops == null ? 'unknown' : i.ops) }]} rows={m.ifaces} label="Interfaces" page={+(p.get('page') || 1)} /><Table cols={[{ l: 'Dependency', w: '30%', v: (d) => d.name }, { l: 'Accepts', w: '20%', v: (d) => d.compatibility }, { l: 'Status', w: '25%', v: (d) => d.rangeStatus }, { l: 'Required', w: '25%', v: (d) => (d.required ? 'required' : 'optional') }]} rows={m.deps} label="Dependencies" pageKey="dpage" page={+(p.get('dpage') || 1)} /></Tv>
<Cli s="pacto fleet get revision:{m.name}@{m.version}" mcp="pacto_fleet_get" />
