<script lang="ts">
  // viewContract for a service's current contract and for one revision (v/<version>): what it offers and
  // needs with its completeness ring, how it changed over time, then every section folded. The Code view is the
  // revision's own pacto.yaml from the server, byte for byte. Compare two revisions picks A and B from the revisions
  // read and opens the compare; the full history strip arrives with the change history. The Audit log about the
  // revision closes the page.
  import Crumb from '../../kit/Crumb.svelte';
  import Pager from '../../kit/Pager.svelte';
  import Strip4 from '../../kit/Strip4.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Station from '../../kit/Station.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Fsegs from './Fsegs.svelte';
  import Filt from './Filt.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Ring from './Ring.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import Pmk from './Pmk.svelte';
  import Drawer from '../../kit/Drawer.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import AggDiff from '../changes/AggDiff.svelte';
  import HistorySection from '../changes/HistorySection.svelte';
  import type { RevisionCompare } from '../../../lib/api.ts';
  import type { HistoryRead } from '../../data/api/changes.ts';
  import DelMenu from '../../kit/DelMenu.svelte';
  import OwnerEdit from './OwnerEdit.svelte';
  import { svcDelItems } from '../../kit/del.ts';
  import { plural, fmt, detailHref, q, withQ, pathOf, asOfText, pageParam } from '../../kit/kit.ts';
  import { kindWord } from '../../data/api/audit.ts';
  import { promptOf, readinessSpec, envSpec } from '../../kit/prompts.ts';
  import type { ContractModel } from '../../data/api/entity.ts';
  import { neighbourhood, toneSt } from '../../iso/scenes.ts';
  let { m }: { m: ContractModel & { cmp?: RevisionCompare; cmpErr?: { a: string; b: string; why: string }; hread?: HistoryRead | null } } = $props();

  const p = $derived(q());
  // the revision in its neighbourhood, drawn in isometric: the running version takes the service's state, an older one
  // that still runs somewhere needs attention, one that runs nowhere is unknown
  const iso = $derived.by(() => { const v = m.svc; if (!v) return null; const ver = m.version;
    const run = v.targets.filter((t) => t.version && t.version.replace(/^v/, '') === ver.replace(/^v/, ''));
    const st = ver === v.version ? toneSt(v.state) : run.length ? 'attention' : 'unknown';
    return { label: `${v.name} ${ver}`, build: () => ({ ...neighbourhood(v, { ver, state: st, targets: run.length ? run : ver === v.version ? v.targets : [] }), note: `Revision ${ver} of ${v.name}: ${ver === v.version ? 'the running version' : run.length ? 'still runs on some targets' : 'not running anywhere'}. Providers on the right, consumers on the left, the offerings it declares behind, its Stages and targets in front.` }) }; });
  const anyQ = (...ks: string[]) => ks.some((k) => p.get(k));
  const declared = $derived(m.completeness.filter(([, s]) => s === 'declared').length);
  // one drill per cause: every gap opens the same story, so only the first gap's glyph carries it (two 24 px marks in a row overlap)
  const firstGap = $derived(m.completeness.find(([, s]) => s === 'missing')?.[0]);
  const nOps = $derived(m.ifaces.reduce((a, i) => a + (i.ops ?? 0), 0));
  const opi = $derived(p.get('opi') || ''), opq = $derived((p.get('opq') || '').toLowerCase()), opm = $derived(p.get('opm') || '');
  const opsF = $derived(m.operations.filter((o) => (!opi || o.iface === opi) && (!opm || (opm === 'mutating' ? o.mutating : o.method === opm)) && (!opq || `${o.method} ${o.path} ${o.summary}`.toLowerCase().includes(opq))));
  const capped = (arr: FocusNode[], more: string): FocusNode[] => (arr.length > 7 ? arr.slice(0, 6).concat([{ label: `${arr.length - 6} more`, sub: more, tone: 'none', more: true, href: withQ(pathOf(), { table: '1' }) }]) : arr);
  // the lead names the services it needs; an offering it claims is infrastructure, not a provider to select
  const svcDeps = $derived(m.deps.filter((d) => !d.offering));
  const spec = $derived({
    center: { label: `${m.name} ${m.version}`, sub: `${declared} of ${plural(m.completeness.length, 'section')} · ${m.valid ? 'valid' : 'invalid'}`, tone: m.status?.wd ? 'warn' : 'accent' },
    lt: 'Offers', rt: 'Needs',
    left: capped(m.ifaces.map((i) => ({ label: i.name, sub: `${i.type} · ${i.ops == null ? 'operations unknown' : plural(i.ops, 'operation')}`, tone: i.ops == null ? 'unknown' : 'ok', edge: { label: i.visibility } })), 'interfaces'),
    right: capped(svcDeps.map((d): FocusNode => d.ext ? { label: d.name, sub: 'external system', tone: 'reference', ent: 'ext:' + d.name, edge: { label: `${d.required ? 'required' : 'optional'} · external`, style: d.required ? 'solid' : 'dash' } } : { label: d.name, sub: d.rangeStatus.replace(/-/g, ' '), tone: d.rangeStatus === 'out-of-range' ? 'warn' : d.rangeStatus === 'in-range' ? 'ok' : 'unknown', ent: 'svc:' + d.name, href: detailHref('svc', d.name), edge: { label: `${d.required ? '' : 'optional · '}${d.compatibility ? 'accepts ' + d.compatibility : 'declared'}`, style: d.required ? 'solid' : 'dash', tone: d.rangeStatus === 'out-of-range' ? 'warn' : d.rangeStatus === 'unknown' ? 'unknown' : 'none', pk: d.rangeStatus === 'out-of-range' ? `range:${m.name}:${d.name}` : undefined } }), 'in the table view'),
  });
  const answer = $derived(`${plural(m.ifaces.length, 'interface')}${m.ifaces.length ? ` (${[...new Set(m.ifaces.map((i) => i.type))].join(', ')})` : ''} with ${fmt(nOps)} known ${nOps === 1 ? 'operation' : 'operations'}; ${plural(svcDeps.length, 'dependency', 'dependencies')}, ${svcDeps.filter((d) => !d.required).length} optional${m.hiddenDeps ? `, ${m.hiddenDeps} hidden by your permissions` : ''}.`);
  const dpf = $derived(p.get('dpf') || '');
  // the dependency drawer (?dep=): what the contract declares for it, its pin and its requirements
  const dsel = $derived(m.deps.find((d) => d.name === p.get('dep')) ?? null);
  const dclose = $derived(withQ(pathOf(), { dep: '' }));
  const cnt = (f: (d: ContractModel['deps'][number]) => boolean) => m.deps.filter(f).length;
  const mq = $derived((p.get('mdq') || '').toLowerCase());
  const errs = $derived(m.findings.filter((f) => f.severity === 'error'));
  const steps = $derived((m.history?.groups ?? []).flatMap((g) => g.steps ?? []));
  // a held revision breaks what its targets run and nothing runs it: the history says so, with why in the tooltip
  const held = $derived(steps.find((h) => h.version === m.version && h.class === 'held'));
  const SEC: Record<string, string> = { readiness: 'c-readiness', interfaces: 'c-ifaces', dependencies: 'c-deps', configuration: 'c-config' };
  const secName = (k: string) => (k === 'runtime' ? 'workload' : k);
  const sigTone = $derived(m.prov.sig?.status === 'verified' ? 'ok' : m.prov.sig?.status === 'unverified' ? 'err' : 'unknown');
  const nSecret = $derived(m.keys.filter((k) => k.secretRef).length);
  // the keys list: a search over the key names and the required or secret-ref filter
  const cfq = $derived((p.get('cfq') || '').toLowerCase()), cff = $derived(p.get('cff') || '');
  const keysF = $derived(m.props.filter((k) => (!cfq || k.key.toLowerCase().includes(cfq)) && (!cff || (cff === 'required' ? k.required : cff === 'secret' ? !!k.secretRef : true))));
  const envf = $derived(p.get('envf') || '');
  const envsF = $derived(m.envs.filter((e) => !envf || (envf === 'expired' ? e.expired : e.lifetime === envf)));
  const mk = $derived(pageParam('mkp', Infinity, p)), me = $derived(pageParam('mep', Infinity, p));
  const keys20 = $derived(m.keys.slice((mk - 1) * 20, mk * 20)), env10 = $derived(m.envs.slice((me - 1) * 10, me * 10));
  const P = $derived(m.prov);
  const lic8 = $derived(P.sbom?.licenses.slice(0, 8) ?? []), licMax = $derived(Math.max(1, ...lic8.map((l) => l.n)));
  const PROVS = ['declared', 'accepted', 'attested', 'inferred'] as const;
  const fpv = $derived(p.get('fpv') || '');
  const srcFile = $derived(m.code.files.find((f) => f.kind === 'contract'));
  const lines = $derived((srcFile?.text ?? '').replace(/\n$/, '').split('\n'));
  const slp = $derived(pageParam('slp', Infinity, p)), SL = 120;
  // the delete menu belongs to the service's current contract; an earlier revision is history
  const dels = $derived(m.current ? svcDelItems(m.name, m.version, m.consumers, m.deps.filter((d) => d.offering && !d.unresolved).map((d) => ({ offering: d.offering!, dep: d.name }))) : []);
</script>

<Crumb parts={[[m.name, detailHref('svc', m.name)], [`contract ${m.version}`]]} />
<PageHeader title={m.name} asOf={m.meta.asOf} code={m.code}>
  {#snippet heading()}{' '}<span class="ver2">{m.version}</span>{/snippet}
  {#snippet status()}{#if m.current}<span class="tag">current</span>{:else if held}<span class="tag err" title={held.reason}>held, nothing runs it</span>{:else}<span class="tag dash">earlier revision</span>{/if}<span class="tag"><Sw status={sigTone} word="signature {m.prov.sig?.status ?? 'unknown'}" /></span>{/snippet}
  {#snippet mid()}<a class="tag" href="#c-validation"><Sw status={m.valid ? 'ok' : 'err'} word={m.valid ? 'valid' : 'invalid'} /></a>{/snippet}
  {#snippet actions()}{#if m.team}<a class="btn" href={detailHref('team', m.team)}>{m.team}</a>{/if}{#if m.current}<OwnerEdit name={m.name} team={m.team} contacts={m.contacts} truncated={m.contactsTruncated} />{/if}<DelMenu items={dels} />{/snippet}
</PageHeader>
<Strip4 name={m.name} status={m.status} />
<div class="hchips">{#if m.digest}<Copyable full={m.digest} shown={m.digest.slice(0, 23) + '…'} />{/if}{#if m.prov.sig?.signer}<span class="more">signed by</span><Copyable full={m.prov.sig.signer} shown={m.prov.sig.signer.length > 48 ? m.prov.sig.signer.slice(0, 46) + '…' : m.prov.sig.signer} />{/if}{#if m.pactoVersion}<span class="more">pactoVersion {m.pactoVersion}</span>{/if}</div>
{#if !m.valid && errs.length}<div class="banner err"><Sw status="err" word="invalid" /> {plural(errs.length, 'error')}. <a href="{withQ(pathOf(), { vfp: '' })}#c-validation">First finding: {errs[0].message}</a></div>{/if}
{#if m.cmp}<AggDiff name={m.name} cmp={m.cmp} page={pageParam('page', Infinity, p)} />{:else if m.cmpErr}<div class="empty" role="alert"><b>Pacto could not compare {m.cmpErr.a} with {m.cmpErr.b}</b>{m.cmpErr.why}. Pick two versions from the history below, or type one in Compare two revisions.</div>{/if}
<Fig question="What does {m.name} {m.version} offer, and what does it need?" {answer} iso={iso}>
  <Focus {spec} />
  {#snippet aside()}<div class="ringwrap"><Ring parts={m.completeness} /></div><ul class="rlist">{#each m.completeness as [k, s] (k)}<li><span class="g g-{s === 'missing' ? 'warn' : s === 'declared' ? 'ok' : 'unknown'}" data-drill={s === 'missing' && k === firstGap ? `gap:${m.name}` : undefined}>{s === 'missing' ? '▲' : s === 'declared' ? '✓' : '?'}</span><a href="#{SEC[k] ?? 'c-fields'}">{secName(k)}</a> <Pmk prov={s === 'declared' ? 'declared' : 'inferred'} worded={false} /><span class="more">{s}</span></li>{/each}</ul><p class="more">{declared} of {plural(m.completeness.length, 'section')} declared. Completeness counts what the contract declares; whether readiness passes is part of Contract valid above.</p>{/snippet}
</Fig>
{#if m.hread}<HistorySection name={m.name} read={m.hread} curVer={m.version} focus={m.current ? [] : [m.version]} />{/if}
<div class="folds">
  <Fold id="c-ifaces" title="Interfaces and operations" summary="{plural(m.ifaces.length, 'interface')} · {plural(nOps, 'operation')}" open={anyQ('opi', 'opq', 'opm', 'opp')}>
    <div class="cards">{#each m.ifaces as i (i.name)}<div class="dcard"><h3><a href={withQ(pathOf(), { opi: opi === i.name ? '' : i.name, opp: '' })}>{i.name}</a> <Pmk prov="declared" /></h3><dl class="kvg"><dt>type</dt><dd>{i.type}</dd><dt>ref</dt><dd><Copyable full={i.ref} /></dd><dt>visibility</dt><dd>{i.visibility}</dd><dt>operations</dt><dd>{#if i.ops == null}<span class="g g-unknown">?</span> document unreadable{:else}{fmt(i.ops)}{/if}</dd></dl></div>{/each}</div>
    <div class="bar"><Filt key="opq" ph="Search {fmt(nOps)} operations" /><Fsegs key="opm" opts={[['GET', 'GET'], ['POST', 'POST'], ['PUT', 'PUT'], ['DELETE', 'DELETE'], ['mutating', '✎ mutating']]} />{#if opi}<a class="fchip" href={withQ(pathOf(), { opi: '' })}>{opi} ×</a>{/if}</div>
    <PagedList items={opsF} key="opp" per={40} label="operations">{#snippet row(o)}<li><span class="k" title={o.path}><span class="mth">{o.method}</span> {o.path}</span><span title={o.summary}>{o.summary}</span><span>{o.mutating ? '✎ mutating' : 'read only'}</span><span class="more" title={o.iface}>{o.iface}</span></li>{/snippet}</PagedList>
    {#if m.operations.length < nOps}<p class="more">{fmt(nOps - m.operations.length)} more operations are not in this answer: <span class="mono">pacto fleet get revision:{m.name}@{m.version}</span> lists them all.</p>{/if}
  </Fold>
  <Fold id="c-deps" title="Dependencies" summary="{m.deps.length} · {cnt((d) => !d.required)} optional · {cnt((d) => !!d.unresolved)} unresolved{m.hiddenDeps ? ` · ${m.hiddenDeps} hidden` : ''}" open={anyQ('dpf', 'dpfp', 'dep')}>
    <Fsegs key="dpf" opts={[['in-range', '✓ in range', cnt((d) => d.rangeStatus === 'in-range')], ['out-of-range', '✕ out of range', cnt((d) => d.rangeStatus === 'out-of-range')], ['unknown', '? unknown', cnt((d) => d.rangeStatus === 'unknown')], ['unresolved', '✕ unresolved', cnt((d) => !!d.unresolved)], ['optional', 'optional', cnt((d) => !d.required)]]} />
    {#if m.hiddenDeps}<p class="more">{m.hiddenDeps} more dependencies are hidden by your permissions.</p>{/if}
    <PagedList items={m.deps.filter((d) => !dpf || (dpf === 'optional' ? !d.required : dpf === 'unresolved' ? d.unresolved : d.rangeStatus === dpf))} key="dpfp" per={12} label="dependencies">{#snippet row(d)}<li class="dep {d.name === p.get('dep') ? 'hl' : ''}" data-dep={d.name} aria-current={d.name === p.get('dep') ? 'true' : undefined}><span class="k"><a href={detailHref(d.ext ? 'ext' : 'svc', d.name)} data-ent="{d.ext ? 'ext' : 'svc'}:{d.name}">{d.name}</a> <Pmk prov={d.recon === 'observed' ? 'observed' : 'declared'} tip={d.recon === 'observed' ? 'Observed, not declared' : d.recon === 'both' ? 'Declared and observed' : 'Declared, not observed'} /></span><span>{d.compatibility ? `accepts ${d.compatibility}` : ''}</span><span><Sw status={d.rangeStatus} word={d.rangeStatus.replace(/-/g, ' ')} /></span><span>{d.required ? 'required' : 'optional'}</span><span class="sub">{#if d.claim?.identity}identity <Copyable full={d.claim.identity} shown={d.claim.identity.length > 40 ? d.claim.identity.slice(0, 38) + '…' : d.claim.identity} />{' · '}{/if}<a href={withQ(pathOf(), { dep: d.name })}>Details</a></span></li>{/snippet}</PagedList>
  </Fold>
  <Fold id="c-config" title="Configuration and policies" summary="{plural(m.configs.length, 'block')} · {plural(m.keys.length, 'key')} · {plural(nSecret, 'secret ref')} · {plural(m.policies.length, 'policy', 'policies')}" open={anyQ('cfp', 'cfq', 'cff')}>
    <div class="cards">{#each m.configs as c (c.name)}<div class="dcard"><h3>{c.name} <Pmk prov="declared" /></h3><dl class="kvg"><dt>required</dt><dd>{c.required ? 'required' : 'optional'}</dd>{#if c.schema}<dt>schema</dt><dd><Copyable full={c.schema} /></dd>{/if}{#if c.ref}<dt>ref</dt><dd><Copyable full={c.ref} /></dd>{/if}</dl></div>{/each}</div>
    {#if m.props.length}<div class="bar"><Filt key="cfq" ph="Search {fmt(m.props.length)} keys" /><Fsegs key="cff" opts={[['required', 'required', m.props.filter((k) => k.required).length], ['secret', '🔒 secret refs', m.props.filter((k) => k.secretRef).length]]} /></div>
    <PagedList items={keysF} key="cfp" per={50} label="configuration keys">{#snippet row(k)}<li><span class="k"><Copyable full={k.key} shown={k.key.length > 48 ? k.key.slice(0, 46) + '…' : k.key} /></span><span>{k.type || 'untyped'}{k.def ? ` · default ${k.def}` : ''}</span><span>{k.required ? 'required' : 'optional'}</span><span class="more">{k.block}</span>{#if k.secretRef || k.description}<span class="sub">{#if k.secretRef}🔒 secret ref (metadata only) <Copyable full={k.secretRef} shown={k.secretRef.length > 50 ? k.secretRef.slice(0, 48) + '…' : k.secretRef} />{/if}{k.description ? ' ' + k.description : ''}</span>{/if}</li>{/snippet}</PagedList>{/if}
    {#if !m.configs.length && !m.policies.length}<p class="more">The contract declares no configuration and no policy.</p>{/if}
    {#if m.policies.length}<h3 class="h4">Policies <span class="more">{m.policies.length}</span></h3><ul class="rows">{#each m.policies as x (x.name)}<li><span class="t1">{x.name} <Pmk prov="declared" /></span><span class="r">{#if x.ref}<Copyable full={x.ref} />{/if}</span></li>{/each}</ul>{/if}
  </Fold>
  <Fold id="c-envs" title="Environments and values" summary="{m.envTotal} environments · {m.envs.filter((e) => e.lifetime === 'temporary').length} temporary · {m.envs.filter((e) => e.expired).length} expired" open={anyQ('envp', 'envf', 'mkp', 'mep')}>
    <Fsegs key="envf" opts={[['persistent', 'persistent', m.envs.filter((e) => e.lifetime === 'persistent').length], ['temporary', 'temporary', m.envs.filter((e) => e.lifetime === 'temporary').length], ['expired', '▲ expired', m.envs.filter((e) => e.expired).length]]} />
    <PagedList items={envsF} key="envp" per={20} label="environments">{#snippet row(e)}<li><span class="k" title={e.name}><a href={withQ(pathOf(), { env: e.name })}>{e.name}</a></span><span>{#if e.file}<Copyable full={e.file} />{:else}no values file{/if}</span><span>{e.lifetime}{#if e.expires}{' · '}{#if e.expired}<span class="g g-warn">▲</span> expired {:else}expires {/if}{e.expires}{/if}{#if e.expired} <AgentPrompt spec={promptOf(envSpec({ name: m.name, team: m.team }, e))} />{/if}</span><span><Sw status={e.status} word={e.status === 'ok' ? 'valid' : e.status === 'err' ? plural(e.findings, 'finding') : e.status === 'warn' ? 'unverified' : 'skipped'} /></span><span class="sub">owner {#if e.owner.team}<a href={detailHref('team', e.owner.team)}>{e.owner.team}</a>{:else}none{/if}{e.owner.dri ? ` · dri ${e.owner.dri}` : ''}</span></li>{/snippet}</PagedList>
    {#if m.envTotal > m.envs.length}<p class="more">{m.envTotal - m.envs.length} more environments are not in this answer.</p>{/if}
    <h3 class="h4">Values by key and environment</h3>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scroll region takes focus so the keyboard can scroll it) -->
    <div class="mtx" tabindex="0" role="region" aria-label="Values by key and environment"><table><thead><tr><th>key</th>{#each env10 as e (e.name)}<th title={e.name}>{e.name.length > 18 ? e.name.slice(0, 16) + '…' : e.name}</th>{/each}</tr></thead><tbody>{#each keys20 as k (k.block + '/' + k.key)}<tr><th title={k.key}>{k.key.length > 30 ? k.key.slice(0, 28) + '…' : k.key}</th>{#each env10 as e (e.name)}{@const set = e.sets.includes(`${k.block}/${k.key}`)}<td title={k.secretRef ? 'secret ref: the value is never shown' : !e.file ? 'no values file: default' : set ? 'set by ' + e.file : 'default'}>{#if k.secretRef}🔒 ref{:else if set}F set{:else}<span class="more">default</span>{/if}</td>{/each}</tr>{/each}</tbody></table></div>
    <div class="pager"><span>keys {(mk - 1) * 20 + 1}–{Math.min(m.keys.length, mk * 20)} of {m.keys.length} · environments {(me - 1) * 10 + 1}–{Math.min(m.envs.length, me * 10)} of {m.envs.length}</span><span class="sp"><a class="btn" href={withQ(pathOf(), { mkp: Math.max(1, mk - 1) })}>‹ keys</a><a class="btn" href={withQ(pathOf(), { mkp: Math.min(Math.max(1, Math.ceil(m.keys.length / 20)), mk + 1) })}>keys ›</a><a class="btn" href={withQ(pathOf(), { mep: Math.max(1, me - 1) })}>‹ environments</a><a class="btn" href={withQ(pathOf(), { mep: Math.min(Math.max(1, Math.ceil(m.envs.length / 10)), me + 1) })}>environments ›</a></span></div><p class="more">F: value set by the environment's file · default: the schema default · 🔒 ref: a secret reference; its value is never read or shown.</p>
  </Fold>
  <Fold id="c-readiness" title="Readiness" summary={m.readiness ? `score ${m.readiness.score} of min ${m.readiness.minScore} · ${m.readiness.score >= m.readiness.minScore ? 'passing' : 'below minimum'}` : 'not declared'}>
    {#if m.readiness}{@const R = m.readiness}<div class="rbar"><div class="meter" role="img" aria-label="Score {R.score} against minimum {R.minScore}"><i class={R.score >= R.minScore ? '' : 'low'} style="inline-size:{R.score}%"></i><b style="left:{R.minScore}%" data-l="min {R.minScore}"></b></div><span><Sw status={R.score >= R.minScore ? 'ok' : 'err'} word={R.score >= R.minScore ? 'passing' : 'below minimum'} /> score <b>{R.score}</b> of 100 · min {R.minScore} · {#if R.expired}<span class="g g-warn">▲</span> expired {R.expires}{:else}expires {R.expires}{/if}</span>{#if R.score < R.minScore || R.expired}<AgentPrompt spec={promptOf(readinessSpec({ name: m.name, team: m.team }, R))} />{/if}</div>
    {:else}<p><Sw status="warn" word="not declared" /> <a href={withQ(pathOf(), { drill: 'gap:' + m.name })}>See what it blocks</a> <AgentPrompt spec={promptOf(readinessSpec({ name: m.name, team: m.team }, null))} /></p>{/if}
  </Fold>
  <Fold id="c-runtime" title="Workload, state and capabilities" summary="{m.workload || 'no workload'} declared · {m.observed.join(', ') || 'no target'} observed · state {m.state?.type ?? 'not declared'}">
    <dl class="kvg"><dt>workload <Pmk prov="declared" /></dt><dd>{m.workload || 'not declared'} <span class="more">declared</span> · {m.observed.join(', ') || 'no target reports it'} <span class="more">observed</span></dd>
    <dt>state <Pmk prov="declared" /></dt><dd>{#if m.state}{m.state.type}{m.state.scope || m.state.durability ? ` · persistence ${[m.state.scope, m.state.durability].filter(Boolean).join(', ')}` : ''}{m.state.criticality ? ` · data criticality ${m.state.criticality}` : ''}{:else}not declared{/if}</dd></dl>
    <h3 class="h4">Capabilities</h3>{#if m.capabilities.length}<ul class="rows">{#each m.capabilities as c, i (i)}<li><span class="t1">{c.type}{c.ref ? ' ' + c.ref : ''}</span><span class="more">{c.binding ? `binding ${c.binding}` : c.producer ? 'checked by ' + c.producer : 'no producer reports it'}</span><span class="r"><Sw status={c.check === 'covered' ? 'ok' : c.check === 'failing' ? 'err' : 'unknown'} word={c.check === 'covered' ? 'covered' : c.check === 'failing' ? 'reported absent' : 'unknown'} /></span></li>{/each}</ul>{:else}<p class="more">The contract declares no capability.</p>{/if}
  </Fold>
  <Fold id="c-prov" title="Provenance, signature and software inventory" summary="{P.sig?.status ?? 'unknown'} · {P.referrers ? plural(P.referrers.length, 'referrer') : 'referrers unavailable'} · {P.sbom ? fmt(P.sbom.packages) + ' packages' : 'no software inventory'}" open={anyQ('lcp')}>
    <div class="flow"><Station name="signature" sub="{P.sig?.status ?? 'unknown'}{P.sig?.source ? ' · source ' + P.sig.source : ''}" state={P.sig?.status === 'verified' ? 'ok' : P.sig?.status === 'unverified' ? 'err' : 'unknown'} /><span class="arrow"></span><Station name="owner right" sub={P.ownerRight ? (P.ownerRight.allowed ? 'the signer may publish for this owner' : P.ownerRight.message || 'signer lacks the owner right') : 'not checked'} state={P.ownerRight ? (P.ownerRight.allowed ? 'ok' : 'err') : 'unknown'} /></div>
    <dl class="kvg">{#if m.digest}<dt>digest</dt><dd><Copyable full={m.digest} /></dd>{/if}<dt>status</dt><dd><Sw status={P.sig?.status ?? 'unknown'} /></dd>{#if P.sig?.signer}<dt>signer</dt><dd><Copyable full={P.sig.signer} /></dd>{/if}{#if P.sig?.issuer}<dt>issuer</dt><dd><Copyable full={P.sig.issuer} /></dd>{/if}{#if P.sig?.signerRepository}<dt>repository</dt><dd>{P.sig.signerRepository}</dd>{/if}{#if P.sig?.signerCommit}<dt>commit</dt><dd><Copyable full={P.sig.signerCommit} shown={P.sig.signerCommit.slice(0, 12)} /></dd>{/if}{#if P.sig?.expectedSigner}<dt>expected signer</dt><dd><Sw status="err" word="mismatch" /> <Copyable full={P.sig.expectedSigner} /></dd>{/if}{#if P.sig?.reason}<dt>reason</dt><dd>{P.sig.reason}</dd>{/if}{#if m.publish}<dt>publish.bundle</dt><dd><Copyable full={m.publish.bundle} /></dd>{#if m.publish.deploy}<dt>publish.deploy</dt><dd><Copyable full={m.publish.deploy} /></dd>{/if}{/if}<dt>read from</dt><dd>{P.source || 'unknown'}{P.checkedAt ? ' · checked ' + asOfText(P.checkedAt) : ''}</dd></dl>
    <h3 class="h4">OCI referrers</h3>{#if P.referrers}{#if P.referrers.length}<ul class="rows">{#each P.referrers as x (x.digest)}<li><span class="t1">{kindWord(x.type)}</span><span class="more mono">{x.type}</span><span class="r"><Copyable full={x.digest} /></span></li>{/each}</ul>{:else}<p class="more">No referrer is attached.</p>{/if}{:else}<p><Sw status="unknown" word="referrers unavailable" /> <span class="more">{P.referrersWhy}</span></p>{/if}
    <h3 class="h4">Software inventory {#if P.sbom}<span class="more">{P.sbom.format} · {fmt(P.sbom.packages)} packages · {plural(P.sbom.licenses.length, 'licence')}</span>{/if}</h3>
    {#if P.sbom}<ol class="bars hb">{#each lic8 as l (l.id)}<li><span>{l.id}</span><span class="bar"><i style="inline-size:{(l.n / licMax) * 100}%"></i></span><span class="v">{l.n}</span></li>{/each}{#if P.sbom.other}<li><span>other licences</span><span class="bar"><i style="inline-size:{Math.min(100, (P.sbom.other / licMax) * 100)}%;--bg:var(--c-text-3)"></i></span><span class="v">{P.sbom.other}</span></li>{/if}</ol>
      {#if P.sbom.licenses.length > 8}<PagedList items={P.sbom.licenses.slice(8)} key="lcp" per={16} label="other licences">{#snippet row(l)}<li><span class="k" title={l.id}>{l.id}</span><span>{l.n} packages</span><span></span><span></span></li>{/snippet}</PagedList>{/if}
    {:else}<p class="more">The bundle carries no software inventory Pacto can read.</p>{/if}
  </Fold>
  <Fold id="c-breaks" title="Announced breaks" summary={String(m.breaks.length)}>
    {#if m.breaks.length}<PagedList items={m.breaks} key="bkp" per={20} label="announced breaks">{#snippet row(b)}<li><span class="k" title={b.reason}>{b.reason}</span><span><a href={detailHref('svc', b.consumer)}>{b.consumer}</a></span><span>{b.expires ? 'expires ' + b.expires : 'no expiry'}</span><span></span></li>{/snippet}</PagedList>{:else}<p class="more">No break is announced.</p>{/if}
    {#if m.breaksHidden}<p class="more">{m.breaksHidden} more breaks are hidden by your permissions.</p>{/if}
  </Fold>
  <Fold id="c-acc" title="Accepted ranges and breaks" summary="{plural(m.accepted.length, 'range')} · {m.acceptedBreaks ? `${plural(m.acceptedBreaks.length, 'break')}` : 'breaks unknown'}" open={anyQ('acp')}>
    {#if m.accepted.length}<PagedList items={m.accepted} key="acp" per={20} label="acceptance records">{#snippet row(a)}<li><span class="k" title={a.field}>{a.field}</span><span><Pmk prov="accepted" tip="Accepted by {a.signer}" worded={false} />{a.signer}</span><span><Sw status={a.state === 'verified' || a.state === 'counted' ? 'ok' : 'err'} word={a.state} /></span><span></span></li>{/snippet}</PagedList>{:else}<p class="more">Nobody accepted an inferred field into this revision.</p>{/if}
    {#if m.acceptedBreaks?.length}<h3 class="h4">Accepted breaks</h3><ul class="rows">{#each m.acceptedBreaks as b, i (i)}<li><span class="t1">{b.provider} {b.version}</span><span class="r" title={b.reason}><Sw status={b.state === 'counted' ? 'ok' : 'err'} word={b.state} /> by {b.signer}</span></li>{/each}</ul>{/if}
    {#if !m.acceptedBreaks}<p class="more">No source read the acceptance records attached to this revision, so its accepted breaks are unknown.</p>{:else if m.acceptedWhy}<p class="more">{m.acceptedWhy}</p>{/if}
    {#if m.acceptedBreaksHidden}<p class="more">{m.acceptedBreaksHidden} more accepted breaks are hidden by your permissions.</p>{/if}
  </Fold>
  <Fold id="c-validation" title="Validation and checks" summary="{m.valid ? 'valid' : 'invalid'} · {plural(m.checks.length, 'check')} · {plural(m.findings.length, 'finding')}" open={anyQ('vfp') || !m.valid}>
    <div class="flow">{#each m.stages as s, i (s.name)}{#if i}<span class="arrow"></span>{/if}<Station name={s.name} sub={s.status === 'pass' ? 'passed' : s.status === 'skip' ? 'skipped' : 'failed'} state={s.status === 'pass' ? 'ok' : s.status === 'skip' ? 'unknown' : 'err'} />{/each}</div>
    <h3 class="h4">Custom checks</h3>{#if m.checks.length}<ul class="rows">{#each m.checks as c (c.name)}<li><span class="t1">{c.name}</span><span class="r"><Copyable full={c.file} /></span></li>{/each}</ul>{:else}<p class="more">The contract declares no custom check.</p>{/if}
    <h3 class="h4">Findings <span class="more">{m.findings.length}</span></h3>{#if m.findings.length}<PagedList items={m.findings} key="vfp" per={10} label="findings">{#snippet row(f, k)}<li id="vf-{k}"><span class="k"><Sw status={f.severity} word={f.severity} /> {f.code}</span><span title={f.path}>{f.path}</span><span></span><span></span><span class="sub">{f.message}</span></li>{/snippet}</PagedList>{:else}<p class="more">No finding.</p>{/if}
  </Fold>
  <Fold id="c-fields" title="Field provenance" summary={m.fields ? `${plural(m.fields.length, 'field')} · ${PROVS.map((k) => `${m.fields!.filter((f) => f.prov === k).length} ${k}`).join(' · ')}` : 'unknown for this revision'} open={anyQ('fpv', 'fdp')}>
    {#if m.fields}<Fsegs key="fpv" opts={PROVS.map((k): [string, string, number] => [k, k, m.fields!.filter((f) => f.prov === k).length])} />{#if m.fieldsHidden}<p class="more">{m.fieldsHidden} fields are hidden by your permissions.</p>{/if}
      <PagedList items={m.fields.filter((f) => !fpv || f.prov === fpv)} key="fdp" per={50} label="fields">{#snippet row(f)}<li><span class="k" title={f.path}>{f.path}</span><span><Pmk prov={f.prov} />{f.prov}</span><span title={f.by}>{f.by}</span><span>{f.asOf ? asOfText(f.asOf) : ''}</span></li>{/snippet}</PagedList>
    {:else}<p class="more">Pacto reports where each field comes from for a service's current revision only.</p>{/if}
  </Fold>
  <Fold id="c-meta" title="Metadata and extensions" summary={plural(m.metadata.length, 'key')} open={anyQ('mdq', 'mdp')}>
    <div class="bar"><Filt key="mdq" ph="Search {plural(m.metadata.length, 'key')}" /></div><PagedList items={m.metadata.filter((x) => !mq || (x.key + x.value).toLowerCase().includes(mq))} key="mdp" per={50} label="metadata keys">{#snippet row(x)}<li><span class="k" title={x.key}>{x.key}</span><span style="grid-column:span 3"><Copyable full={x.value || '""'} shown={(x.value || '""').length > 64 ? x.value.slice(0, 62) + '…' : x.value || '""'} /></span></li>{/snippet}</PagedList>
  </Fold>
  <Fold id="c-lim" title="What Pacto cannot see" summary={plural(m.limitationsTotal, 'limitation')}>
    {#if m.limitations.length}<ul class="rows">{#each m.limitations as l, i (i)}<li><span class="t1 mono">{l.code}</span><span class="more">{l.source}</span><span class="s">{l.message}</span></li>{/each}</ul>{#if m.limitationsTotal > m.limitations.length}<p class="more">{m.limitationsTotal - m.limitations.length} more limitations are not in this answer.</p>{/if}{:else}<p class="more">Pacto reports no limitation for this revision.</p>{/if}
  </Fold>
  <Fold id="c-src" title="Source" summary="{srcFile?.name ?? 'pacto.yaml'} · {plural(lines.length, 'line')}" open={anyQ('slp')}>
    <pre class="code srcv">{#each lines.slice((slp - 1) * SL, slp * SL) as l, i (i)}{#if i}{'\n'}{/if}<span class="ln">{(slp - 1) * SL + i + 1}</span>{l}{/each}</pre><Pager k="slp" n={lines.length} per={SL} p={slp} label="lines" /><p class="more">The {srcFile?.name ?? 'pacto.yaml'} of this revision, read from the bundle ({plural(lines.length, 'line')}).</p>
  </Fold>
</div>
{#if dsel}{@const c = dsel.claim}<Drawer title="Dependency {dsel.name}" closeHref={dclose}>{#snippet foot()}<a class="btn" href={dclose}>Close</a>{/snippet}
  <dl class="kvg"><dt>ref</dt><dd><Copyable full={c?.requestedRef || dsel.name} /></dd><dt>required</dt><dd>{dsel.required ? 'required' : 'optional'}</dd><dt>compatibility</dt><dd>{dsel.compatibility || '—'} <Sw status={dsel.rangeStatus} word={dsel.rangeStatus.replace(/-/g, ' ')} /></dd>{#if c?.identity}<dt>identity</dt><dd><Copyable full={c.identity} /></dd>{/if}{#if c?.lockedDigest}<dt>pacto.lock</dt><dd>{c.lockedVersion ?? ''} <Copyable full={c.lockedDigest} /></dd>{/if}<dt>reconciliation</dt><dd>{dsel.recon}</dd></dl>
  <h3 class="h4">Behavioural requirements against the provider's guarantees</h3>{#if c?.requires?.length}<ul class="rows">{#each c.requires as rq, i (i)}{#each Object.entries(rq).filter(([k]) => k !== 'interface') as [k, v] (k)}{@const miss = (c.unmet ?? []).find((u) => u.interface === rq.interface && u.guarantee === k)}<li><span class="t1">{rq.interface} · {k}</span><span class="r"><Sw status={miss ? 'err' : c.guaranteeStatus === 'unknown' ? 'unknown' : 'ok'} word={miss ? `requires ${v}, provider guarantees ${miss.offered || 'nothing'}` : `requires ${v}`} /></span></li>{/each}{/each}</ul>{:else}<p class="more">This dependency declares no requirements.</p>{/if}
  {#if !dsel.unresolved}<p><a class="btn" href={detailHref(dsel.ext ? 'ext' : 'svc', dsel.name)}>Open {dsel.name}</a></p>{/if}
</Drawer>{/if}
<Tv n={m.ifaces.length + m.deps.length}><Table cols={[{ l: 'Interface', w: '30%', v: (i) => i.name }, { l: 'Type', w: '20%', v: (i) => i.type }, { l: 'Visibility', w: '20%', v: (i) => i.visibility }, { l: 'Operations', w: '30%', num: true, v: (i) => (i.ops == null ? 'unknown' : i.ops) }]} rows={m.ifaces} label="Interfaces" page={pageParam('page', Infinity, p)} /><Table cols={[{ l: 'Dependency', w: '30%', v: (d) => d.name }, { l: 'Accepts', w: '20%', v: (d) => d.compatibility }, { l: 'Status', w: '25%', v: (d) => d.rangeStatus }, { l: 'Required', w: '25%', v: (d) => (d.required ? 'required' : 'optional') }]} rows={m.deps} label="Dependencies" pageKey="dpage" page={+(p.get('dpage') || 1)} /></Tv>
<Cli s="pacto fleet get revision:{m.name}@{m.version}" mcp="pacto_fleet_get" />
<AuditSection {...m.aud} ref="service/{m.name}@{m.version}" />
