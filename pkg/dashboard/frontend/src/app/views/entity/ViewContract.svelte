<script lang="ts">
  // The mockup's viewContract for a service's current contract and for one revision (v/<version>): what it offers and
  // needs with its completeness ring, how it changed over time, then every section folded. The Code view is the
  // revision's own pacto.yaml from the server, byte for byte. Compare two revisions picks A and B from the revisions
  // read and opens the compare; the full history strip arrives with the change history. The Audit log about the
  // revision closes the page.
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
  import AgentPrompt from '../../AgentPrompt.svelte';
  import AudMini from './AudMini.svelte';
  import AggDiff from '../changes/AggDiff.svelte';
  import type { RevisionCompare } from '../../../lib/api.ts';
  import DelMenu, { svcDelItems } from './DelMenu.svelte';
  import { plural, fmt, detailHref, q, withQ, pathOf, G, asOfText } from '../../kit/kit.ts';
  import { promptOf, readinessSpec, envSpec } from '../../kit/prompts.ts';
  import type { ContractModel } from '../../data/api/entity.ts';
  let { m }: { m: ContractModel & { cmp?: RevisionCompare } } = $props();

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
  // a held revision breaks what its targets run and nothing runs it: the history says so, with why in the tooltip
  const held = $derived(steps.find((h) => h.version === m.version && h.class === 'held'));
  const SEC: Record<string, string> = { readiness: 'c-readiness', interfaces: 'c-ifaces', dependencies: 'c-deps', configuration: 'c-config' };
  const envf = $derived(p.get('envf') || '');
  const envsF = $derived(m.envs.filter((e) => !envf || (envf === 'expired' ? e.expired : e.lifetime === envf)));
  const mk = $derived(Math.max(1, +(p.get('mkp') || 1))), me = $derived(Math.max(1, +(p.get('mep') || 1)));
  const keys20 = $derived(m.keys.slice((mk - 1) * 20, mk * 20)), env10 = $derived(m.envs.slice((me - 1) * 10, me * 10));
  const P = $derived(m.prov);
  const lic8 = $derived(P.sbom?.licenses.slice(0, 8) ?? []), licMax = $derived(Math.max(1, ...lic8.map((l) => l.n)));
  const PROVS = ['declared', 'accepted', 'attested', 'inferred'] as const;
  const fpv = $derived(p.get('fpv') || '');
  const srcFile = $derived(m.code.files.find((f) => f.kind === 'contract'));
  const lines = $derived((srcFile?.text ?? '').replace(/\n$/, '').split('\n'));
  const slp = $derived(Math.max(1, +(p.get('slp') || 1))), SL = 120;
  // the delete menu belongs to the service's current contract; an earlier revision is history
  const dels = $derived(m.current ? svcDelItems(m.name, m.version, m.consumers, m.deps.filter((d) => d.offering && !d.unresolved).map((d) => d.offering!)) : []);
  const vers = $derived(steps.map((h) => h.version).filter((v): v is string => !!v));
  const base = $derived(`#/services/${encodeURIComponent(m.name)}/contract`);
  const cmpA = $derived(p.get('compare')?.split('..')[0] || vers[vers.indexOf(m.version) - 1] || vers[0] || '');
  const cmpB = $derived(p.get('compare')?.split('..')[1] || m.version);
  const compare = (e: SubmitEvent) => { e.preventDefault(); const f = new FormData(e.currentTarget as HTMLFormElement); location.hash = withQ(base, { compare: `${f.get('a') || cmpA}..${f.get('b') || cmpB}` }); };
</script>

<Crumb parts={[[m.name, detailHref('svc', m.name)], [`contract ${m.version}`]]} />
<div class="ph"><h1>{m.name} <span class="ver2">{m.version}</span></h1>{#if m.current}<span class="tag">current</span>{:else if held}<span class="tag err" title={held.reason}>held, nothing runs it</span>{:else}<span class="tag dash">earlier revision</span>{/if}<span class="asof"><AsOf asOf={m.meta.asOf} /></span><a class="tag" href="#c-validation"><Sw status={m.valid ? 'ok' : 'err'} word={m.valid ? 'valid' : 'invalid'} /></a><span class="ph-actions">{#if m.team}<a class="btn" href={detailHref('team', m.team)}>{m.team}</a>{/if}<DelMenu items={dels} /><CodeBtn code={m.code} /></span></div>
<Strip4 name={m.name} status={m.status} />
<div class="hchips">{#if m.digest}<Copyable full={m.digest} shown={m.digest.slice(0, 23) + '…'} />{/if}{#if m.pactoVersion}<span class="more">pactoVersion {m.pactoVersion}</span>{/if}</div>
{#if !m.valid && errs.length}<div class="banner err"><Sw status="err" word="invalid" /> {plural(errs.length, 'error')}. <a href="{withQ(pathOf(), { vfp: '' })}#c-validation">First finding: {errs[0].message}</a></div>{/if}
{#if m.cmp}<AggDiff name={m.name} cmp={m.cmp} page={+(p.get('page') || 1)} />{/if}
<Fig question="What does {m.name} {m.version} offer, and what does it need?" {answer}>
  <Focus {spec} />
  {#snippet aside()}<div class="ringwrap"><Ring parts={m.completeness} /></div><ul class="rlist">{#each m.completeness as [k, s] (k)}<li><span class="g g-{s === 'missing' ? 'warn' : s === 'declared' ? 'ok' : 'unknown'}" data-drill={s === 'missing' && k === firstGap ? `gap:${m.name}` : undefined}>{s === 'missing' ? '▲' : s === 'declared' ? '✓' : '?'}</span><a href="#{SEC[k] ?? 'c-meta'}">{k}</a> <Pmk prov={s === 'declared' ? 'declared' : 'inferred'} worded={false} /><span class="more">{s}</span></li>{/each}</ul><p class="more">{declared} of {m.completeness.length} sections declared. Completeness counts what the contract declares; whether readiness passes is part of Contract valid above.</p>{/snippet}
</Fig>
{#if m.history}<Fig question="How has this contract changed over time?" answer="{plural(m.history.revisions, 'revision')}; {steps.filter((s) => s.class === 'breaking').length} breaking (✕) among the ones read.{m.history.completeness === 'partial' ? ' Partial: a missing revision is unknown.' : ''}" key={false}>
  <div class="vrow" role="list">{#each steps as h (h.key)}{@const t = TONE[h.class] ?? 'ok'}<span class="vlink vl2-{t}" role="listitem"><span class="g g-{t}" title="{h.class}{h.reason ? ': ' + h.reason : ''}">{G[t]}</span></span><span class="vs2 {h.version === m.version ? 'on' : ''}"><a class="vstep2" data-ver={h.version} href="#/services/{encodeURIComponent(m.name)}/v/{h.version}" title="{h.version}{h.digest ? ' · ' + h.digest : ''}"><b>{h.version}</b>{#if h.digest}<span class="more mono">{h.digest.slice(0, 15)}</span>{/if}</a></span>{/each}</div>
</Fig>{/if}
{#if vers.length}<Fig question="Compare two revisions" answer="Pick A and B from the {plural(vers.length, 'revision')} read, then compare them." key={false}>
  <form class="hnav hcmp" data-hcmp={m.name} onsubmit={compare}><datalist id="vers-{m.name}">{#each vers as v (v)}<option value={v}></option>{/each}</datalist><label>A <input name="a" list="vers-{m.name}" value={cmpA} aria-label="Revision A: a version"></label><label>B <input name="b" list="vers-{m.name}" value={cmpB} aria-label="Revision B"></label><button class="btn primary" type="submit">Compare</button></form>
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
  <Sec id="c-envs" title="Environments and values" summary="{m.envTotal} environments · {m.envs.filter((e) => e.lifetime === 'temporary').length} temporary · {m.envs.filter((e) => e.expired).length} expired" open={anyQ('envp', 'envf', 'mkp', 'mep')}>
    <Fsegs key="envf" opts={[['persistent', 'persistent', m.envs.filter((e) => e.lifetime === 'persistent').length], ['temporary', 'temporary', m.envs.filter((e) => e.lifetime === 'temporary').length], ['expired', '▲ expired', m.envs.filter((e) => e.expired).length]]} />
    <PagedList items={envsF} key="envp" per={20} label="environments">{#snippet row(e)}<li><span class="k" title={e.name}><a href={withQ(pathOf(), { env: e.name })}>{e.name}</a></span><span>{#if e.file}<Copyable full={e.file} />{:else}no values file{/if}</span><span>{e.lifetime}{#if e.expires} · {#if e.expired}<span class="g g-warn">▲</span> expired {:else}expires {/if}{e.expires}{/if}{#if e.expired} <AgentPrompt spec={promptOf(envSpec({ name: m.name, team: m.team }, e))} />{/if}</span><span><Sw status={e.status} word={e.status === 'ok' ? 'valid' : e.status === 'err' ? plural(e.findings, 'finding') : e.status === 'warn' ? 'unverified' : 'skipped'} /></span><span class="sub">owner {#if e.owner.team}<a href={detailHref('team', e.owner.team)}>{e.owner.team}</a>{:else}none{/if}{e.owner.dri ? ` · dri ${e.owner.dri}` : ''}</span></li>{/snippet}</PagedList>
    {#if m.envTotal > m.envs.length}<p class="more">{m.envTotal - m.envs.length} more environments are not in this answer.</p>{/if}
    <h3 class="h4">Values by key and environment</h3>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scroll region takes focus so the keyboard can scroll it) -->
    <div class="mtx" tabindex="0" role="region" aria-label="Values by key and environment"><table><thead><tr><th>key</th>{#each env10 as e (e.name)}<th title={e.name}>{e.name.length > 18 ? e.name.slice(0, 16) + '…' : e.name}</th>{/each}</tr></thead><tbody>{#each keys20 as k (k.block + '/' + k.key)}<tr><th title={k.key}>{k.key.length > 30 ? k.key.slice(0, 28) + '…' : k.key}</th>{#each env10 as e (e.name)}{@const set = e.sets.includes(`${k.block}/${k.key}`)}<td title={k.secretRef ? 'secret ref: the value is never shown' : !e.file ? 'no values file: default' : set ? 'set by ' + e.file : 'default'}>{#if k.secretRef}🔒 ref{:else if set}F set{:else}<span class="more">default</span>{/if}</td>{/each}</tr>{/each}</tbody></table></div>
    <div class="pager"><span>keys {(mk - 1) * 20 + 1}–{Math.min(m.keys.length, mk * 20)} of {m.keys.length} · environments {(me - 1) * 10 + 1}–{Math.min(m.envs.length, me * 10)} of {m.envs.length}</span><span class="sp"><a class="btn" href={withQ(pathOf(), { mkp: Math.max(1, mk - 1) })}>‹ keys</a><a class="btn" href={withQ(pathOf(), { mkp: Math.min(Math.max(1, Math.ceil(m.keys.length / 20)), mk + 1) })}>keys ›</a><a class="btn" href={withQ(pathOf(), { mep: Math.max(1, me - 1) })}>‹ environments</a><a class="btn" href={withQ(pathOf(), { mep: Math.min(Math.max(1, Math.ceil(m.envs.length / 10)), me + 1) })}>environments ›</a></span></div><p class="more">F: value set by the environment's file · default: the schema default · 🔒 ref: a secret reference; its value is never read or shown.</p>
  </Sec>
  <Sec id="c-readiness" title="Readiness" summary={m.readiness ? `score ${m.readiness.score} of min ${m.readiness.minScore} · ${m.readiness.score >= m.readiness.minScore ? 'passing' : 'below minimum'}` : 'not declared'}>
    {#if m.readiness}{@const R = m.readiness}<div class="rbar"><div class="meter" role="img" aria-label="Score {R.score} against minimum {R.minScore}"><i class={R.score >= R.minScore ? '' : 'low'} style="inline-size:{R.score}%"></i><b style="left:{R.minScore}%" data-l="min {R.minScore}"></b></div><span><Sw status={R.score >= R.minScore ? 'ok' : 'err'} word={R.score >= R.minScore ? 'passing' : 'below minimum'} /> score <b>{R.score}</b> of 100 · min {R.minScore} · {#if R.expired}<span class="g g-warn">▲</span> expired {R.expires}{:else}expires {R.expires}{/if}</span>{#if R.score < R.minScore || R.expired}<AgentPrompt spec={promptOf(readinessSpec({ name: m.name, team: m.team }, R))} />{/if}</div>
    {:else}<p><Sw status="warn" word="not declared" /> <a href={withQ(pathOf(), { drill: 'gap:' + m.name })}>See what it blocks</a> <AgentPrompt spec={promptOf(readinessSpec({ name: m.name, team: m.team }, null))} /></p>{/if}
  </Sec>
  <Sec id="c-prov" title="Provenance, signature and software inventory" summary="{P.sig?.status ?? 'unknown'} · {P.referrers ? P.referrers.length + ' referrers' : 'referrers unavailable'} · {P.sbom ? fmt(P.sbom.packages) + ' packages' : 'no software inventory'}" open={anyQ('lcp')}>
    <div class="flow"><Station name="signature" sub="{P.sig?.status ?? 'unknown'}{P.sig?.source ? ' · source ' + P.sig.source : ''}" state={P.sig?.status === 'verified' ? 'ok' : P.sig?.status === 'unverified' ? 'err' : 'unknown'} /><span class="arrow"></span><Station name="owner right" sub={P.ownerRight ? (P.ownerRight.allowed ? 'the signer may publish for this owner' : P.ownerRight.message || 'signer lacks the owner right') : 'not checked'} state={P.ownerRight ? (P.ownerRight.allowed ? 'ok' : 'err') : 'unknown'} /></div>
    <dl class="kvg">{#if m.digest}<dt>digest</dt><dd><Copyable full={m.digest} /></dd>{/if}<dt>status</dt><dd><Sw status={P.sig?.status ?? 'unknown'} /></dd>{#if P.sig?.signer}<dt>signer</dt><dd><Copyable full={P.sig.signer} /></dd>{/if}{#if P.sig?.issuer}<dt>issuer</dt><dd><Copyable full={P.sig.issuer} /></dd>{/if}{#if P.sig?.signerRepository}<dt>repository</dt><dd>{P.sig.signerRepository}</dd>{/if}{#if P.sig?.signerCommit}<dt>commit</dt><dd><Copyable full={P.sig.signerCommit} shown={P.sig.signerCommit.slice(0, 12)} /></dd>{/if}{#if P.sig?.expectedSigner}<dt>expected signer</dt><dd><Sw status="err" word="mismatch" /> <Copyable full={P.sig.expectedSigner} /></dd>{/if}{#if P.sig?.reason}<dt>reason</dt><dd>{P.sig.reason}</dd>{/if}<dt>read from</dt><dd>{P.source || 'unknown'}{P.checkedAt ? ' · checked ' + asOfText(P.checkedAt) : ''}</dd></dl>
    <h3 class="h4">OCI referrers</h3>{#if P.referrers}{#if P.referrers.length}<ul class="rows">{#each P.referrers as x (x.digest)}<li><span class="t1 mono">{x.type}</span><span class="r"><Copyable full={x.digest} /></span></li>{/each}</ul>{:else}<p class="more">No referrer is attached.</p>{/if}{:else}<p><Sw status="unknown" word="referrers unavailable" /> <span class="more">{P.referrersWhy}</span></p>{/if}
    <h3 class="h4">Software inventory {#if P.sbom}<span class="more">{P.sbom.format} · {fmt(P.sbom.packages)} packages · {P.sbom.licenses.length} licences</span>{/if}</h3>
    {#if P.sbom}<ol class="bars hb">{#each lic8 as l (l.id)}<li><span>{l.id}</span><span class="bar"><i style="inline-size:{(l.n / licMax) * 100}%"></i></span><span class="v">{l.n}</span></li>{/each}{#if P.sbom.other}<li><span>other licences</span><span class="bar"><i style="inline-size:{Math.min(100, (P.sbom.other / licMax) * 100)}%;--bg:var(--c-text-3)"></i></span><span class="v">{P.sbom.other}</span></li>{/if}</ol>
      {#if P.sbom.licenses.length > 8}<PagedList items={P.sbom.licenses.slice(8)} key="lcp" per={16} label="other licences">{#snippet row(l)}<li><span class="k" title={l.id}>{l.id}</span><span>{l.n} packages</span><span></span><span></span></li>{/snippet}</PagedList>{/if}
    {:else}<p class="more">The bundle carries no software inventory Pacto can read.</p>{/if}
  </Sec>
  <Sec id="c-breaks" title="Announced breaks" summary={String(m.breaks.length)}>
    {#if m.breaks.length}<PagedList items={m.breaks} key="bkp" per={20} label="announced breaks">{#snippet row(b)}<li><span class="k" title={b.reason}>{b.reason}</span><span><a href={detailHref('svc', b.consumer)}>{b.consumer}</a></span><span>{b.expires ? 'expires ' + b.expires : 'no expiry'}</span><span></span></li>{/snippet}</PagedList>{:else}<p class="more">No break is announced.</p>{/if}
    {#if m.breaksHidden}<p class="more">{m.breaksHidden} more breaks are hidden by your permissions.</p>{/if}
  </Sec>
  <Sec id="c-acc" title="Accepted ranges and breaks" summary="{m.accepted.length} accepted fields" open={anyQ('acp')}>
    {#if m.accepted.length}<PagedList items={m.accepted} key="acp" per={20} label="accepted fields">{#snippet row(a)}<li><span class="k" title={a.field}>{a.field}</span><span><Pmk prov="accepted" tip="Accepted by {a.signer}" worded={false} />{a.signer}</span><span><Sw status={a.state === 'verified' ? 'ok' : 'err'} word={a.state} /></span><span></span></li>{/snippet}</PagedList>{:else}<p class="more">Nobody accepted an inferred field into this revision.</p>{/if}
  </Sec>
  <Sec id="c-validation" title="Validation and checks" summary="{m.valid ? 'valid' : 'invalid'} · {m.findings.length} findings" open={anyQ('vfp') || !m.valid}>
    <div class="flow">{#each m.stages as s, i (s.name)}{#if i}<span class="arrow"></span>{/if}<Station name={s.name} sub={s.status === 'pass' ? 'passed' : s.status === 'skip' ? 'skipped' : 'failed'} state={s.status === 'pass' ? 'ok' : s.status === 'skip' ? 'unknown' : 'err'} />{/each}</div>
    <h3 class="h4">Findings <span class="more">{m.findings.length}</span></h3>{#if m.findings.length}<PagedList items={m.findings} key="vfp" per={10} label="findings">{#snippet row(f, k)}<li id="vf-{k}"><span class="k"><Sw status={f.severity} word={f.severity} /> {f.code}</span><span title={f.path}>{f.path}</span><span></span><span></span><span class="sub">{f.message}</span></li>{/snippet}</PagedList>{:else}<p class="more">No finding.</p>{/if}
  </Sec>
  <Sec id="c-fields" title="Field provenance" summary={m.fields ? `${m.fields.length} fields · ${PROVS.map((k) => `${m.fields!.filter((f) => f.prov === k).length} ${k}`).join(' · ')}` : 'unknown for this revision'} open={anyQ('fpv', 'fdp')}>
    {#if m.fields}<Fsegs key="fpv" opts={PROVS.map((k): [string, string, number] => [k, k, m.fields!.filter((f) => f.prov === k).length])} />{#if m.fieldsHidden}<p class="more">{m.fieldsHidden} fields are hidden by your permissions.</p>{/if}
      <PagedList items={m.fields.filter((f) => !fpv || f.prov === fpv)} key="fdp" per={50} label="fields">{#snippet row(f)}<li><span class="k" title={f.path}>{f.path}</span><span><Pmk prov={f.prov} />{f.prov}</span><span title={f.by}>{f.by}</span><span>{f.asOf ? asOfText(f.asOf) : ''}</span></li>{/snippet}</PagedList>
    {:else}<p class="more">Pacto reports where each field comes from for a service's current revision only.</p>{/if}
  </Sec>
  <Sec id="c-meta" title="Metadata and extensions" summary="{m.metadata.length} keys" open={anyQ('mdq', 'mdp')}>
    <div class="bar"><Filt key="mdq" ph="Search {m.metadata.length} keys" /></div><PagedList items={m.metadata.filter((x) => !mq || (x.key + x.value).toLowerCase().includes(mq))} key="mdp" per={50} label="metadata keys">{#snippet row(x)}<li><span class="k" title={x.key}>{x.key}</span><span style="grid-column:span 3"><Copyable full={x.value || '""'} shown={(x.value || '""').length > 64 ? x.value.slice(0, 62) + '…' : x.value || '""'} /></span></li>{/snippet}</PagedList>
  </Sec>
  <Sec id="c-src" title="Source" summary="{srcFile?.name ?? 'pacto.yaml'} · {lines.length} lines" open={anyQ('slp')}>
    <pre class="code srcv">{#each lines.slice((slp - 1) * SL, slp * SL) as l, i (i)}{#if i}{'\n'}{/if}<span class="ln">{(slp - 1) * SL + i + 1}</span>{l}{/each}</pre>{#if lines.length > SL}<div class="pager" data-key="slp"><span>lines {(slp - 1) * SL + 1}–{Math.min(lines.length, slp * SL)} of {lines.length}</span><span class="sp"><button type="button" data-page={slp - 1} disabled={slp === 1} aria-label="Previous lines" onclick={() => (location.hash = withQ(pathOf(), { slp: slp - 1 }))}>‹</button><button type="button" data-page={slp + 1} disabled={slp * SL >= lines.length} aria-label="Next lines" onclick={() => (location.hash = withQ(pathOf(), { slp: slp + 1 }))}>›</button></span></div>{/if}<p class="more">The {srcFile?.name ?? 'pacto.yaml'} of this revision, read from the bundle ({lines.length} lines).</p>
  </Sec>
</div>
<Tv n="{m.ifaces.length + m.deps.length} rows"><Table cols={[{ l: 'Interface', w: '30%', v: (i) => i.name }, { l: 'Type', w: '20%', v: (i) => i.type }, { l: 'Visibility', w: '20%', v: (i) => i.visibility }, { l: 'Operations', w: '30%', num: true, v: (i) => (i.ops == null ? 'unknown' : i.ops) }]} rows={m.ifaces} label="Interfaces" page={+(p.get('page') || 1)} /><Table cols={[{ l: 'Dependency', w: '30%', v: (d) => d.name }, { l: 'Accepts', w: '20%', v: (d) => d.compatibility }, { l: 'Status', w: '25%', v: (d) => d.rangeStatus }, { l: 'Required', w: '25%', v: (d) => (d.required ? 'required' : 'optional') }]} rows={m.deps} label="Dependencies" pageKey="dpage" page={+(p.get('dpage') || 1)} /></Tv>
<Cli s="pacto fleet get revision:{m.name}@{m.version}" mcp="pacto_fleet_get" />
<AudMini aud={m.aud} ref="service/{m.name}@{m.version}" />
