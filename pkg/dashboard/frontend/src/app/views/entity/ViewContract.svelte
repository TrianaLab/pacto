<script lang="ts">
  import Empty from '../../kit/Empty.svelte';
  import { refuseParam } from '../../data/urlParams.ts';
  import Calm from '../../kit/Calm.svelte';
  import { human, humanText } from '../../kit/human.ts';
  import { actorWord } from '../../../lib/format.ts';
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
  import Station from '../../kit/Station.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Fsegs from './Fsegs.svelte';
  import Filt from './Filt.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import Pmk from './Pmk.svelte';
  import Drawer from '../../kit/Drawer.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import AggDiff from '../changes/AggDiff.svelte';
  import HistorySection from '../changes/HistorySection.svelte';
  import type { RevisionCompare } from '../../data/shell/types.ts';
  import type { HistoryRead } from '../../data/shell/entity.ts';
  import OwnerEdit from './OwnerEdit.svelte';
  import { plural, fmt, detailHref, q, withQ, pathOf, asOfText, pageParam, short } from '../../kit/kit.ts';
  import { kindWord } from '../../data/shell/entity.ts';
  import { promptOf, readinessSpec, envSpec } from '../../kit/prompts.ts';
  import { countOf, countWhere, sumOf } from '../../data/facts.registry.ts';
import { signatureTone, envCheckWord, acceptanceTone, checkStage } from '../../data/facts.ts';
  import type { ContractModel } from '../../data/shell/entity.ts';
  import { toneSt } from '../../iso/scenes.ts';
  import type { St } from '../../iso/geo.ts';
  import FleetMap from '../../map/FleetMap.svelte';
  import { scopeQuery } from '../../data/shell/home.ts';
  let { m }: { m: ContractModel & { cmp?: RevisionCompare; cmpErr?: { a: string; b: string; why: string }; hread?: HistoryRead | null } } = $props();

  const p = $derived(q());
  // the revision in its neighbourhood, drawn in isometric: the running version takes the service's state, an older one
  // that still runs somewhere needs attention, one that runs nowhere is unknown
  const rev = $derived.by(() => { const v = m.svc; if (!v) return null; const ver = m.version;
    const run = v.targets.filter((t) => t.version && t.version.replace(/^v/, '') === ver.replace(/^v/, ''));
    const state: St = ver === v.version ? toneSt(v.state) : run.length ? 'attention' : 'unknown';
    return { ver, state, targets: run.length ? run : ver === v.version ? v.targets : [], note: `Revision ${ver} of ${v.name}: ${ver === v.version ? 'the running version' : run.length ? 'still runs on some targets' : 'not running anywhere'}. Providers on the right, consumers on the left, the offerings it declares behind, its Stages and targets in front.` }; });
  const anyQ = (...ks: string[]) => ks.some((k) => p.get(k));
  const declared = $derived(countWhere(m.completeness, ([, s]) => s === 'declared'));
  // one drill per cause: every gap opens the same story, so only the first gap's glyph carries it (two 24 px marks in a row overlap)
  const firstGap = $derived(m.completeness.find(([, s]) => s === 'missing')?.[0]);
  const nOps = $derived(sumOf(m.ifaces, (i) => i.ops));
  const opi = $derived(p.get('opi') || ''), opq = $derived((p.get('opq') || '').toLowerCase()), opm = $derived(p.get('opm') || '');
  const opsF = $derived(m.operations.filter((o) => (!opi || o.iface === opi) && (!opm || (opm === 'mutating' ? o.mutating : o.method === opm)) && (!opq || `${o.method} ${o.path} ${o.summary}`.toLowerCase().includes(opq))));
  // the lead names the services it needs; an offering it claims is infrastructure, not a provider to select
  const svcDeps = $derived(m.deps.filter((d) => !d.offering));
  const spec = $derived({
    center: { label: `${m.name} ${m.version}`, sub: `${declared} of ${plural(countOf(m.completeness), 'section')} · ${m.valid ? 'valid' : 'invalid'}`, tone: m.status?.wd ? 'warn' : 'accent' },
    lt: 'Offers', rt: 'Needs',
    // Focus caps each side itself: +N more opens the rest in the drawing's own panel
    left: m.ifaces.map((i) => ({ label: i.name, sub: `${i.type} · ${i.ops == null ? 'operations unknown' : plural(i.ops, 'operation')}`, tone: i.ops == null ? 'unknown' : 'ok', edge: { label: i.visibility } })),
    right: svcDeps.map((d): FocusNode => d.ext ? { label: d.name, sub: 'external system', tone: 'reference', ent: 'ext:' + d.name, edge: { label: `${d.required ? 'required' : 'optional'} · external`, style: d.required ? 'solid' : 'dash' } } : { label: d.name, sub: d.rangeStatus.replace(/-/g, ' '), tone: d.rangeStatus === 'out-of-range' ? 'warn' : d.rangeStatus === 'in-range' ? 'ok' : 'unknown', ent: 'svc:' + d.name, href: detailHref('svc', d.name), edge: { label: `${d.required ? '' : 'optional · '}${d.compatibility ? 'accepts ' + d.compatibility : 'declared'}`, style: d.required ? 'solid' : 'dash', tone: d.rangeStatus === 'out-of-range' ? 'warn' : d.rangeStatus === 'unknown' ? 'unknown' : 'none', pk: d.rangeStatus === 'out-of-range' ? `range:${m.name}:${d.name}` : undefined } }),
  });
  const answer = $derived(`${plural(countOf(m.ifaces), 'interface')}${m.ifaces.length ? ` (${[...new Set(m.ifaces.map((i) => i.type))].join(', ')})` : ''} with ${fmt(nOps)} known ${nOps === 1 ? 'operation' : 'operations'}; ${plural(countOf(svcDeps), 'dependency', 'dependencies')}, ${countWhere(svcDeps, (d) => !d.required)} optional${m.hiddenDeps ? `, ${m.hiddenDeps} hidden by your permissions` : ''}.`);
  const dpf = $derived(p.get('dpf') || '');
  // the dependency drawer (?dep=): what the contract declares for it, its pin and its requirements
  const dsel = $derived(m.deps.find((d) => d.name === p.get('dep')) ?? null);
  // R9-34 (RC52): a ?dep= that names no dependency of this contract is said through the one notice (RenderView), never ignored
  $effect(() => { const d = p.get('dep'); if (d && !dsel) refuseParam('dep', `${m.name} has no dependency called ${d}, so no dependency is selected`); });
  const dclose = $derived(withQ(pathOf(), { dep: '' }));
  const cnt = (f: (d: ContractModel['deps'][number]) => boolean) => countWhere(m.deps, f);
  const mq = $derived((p.get('mdq') || '').toLowerCase());
  const metaF = $derived(m.metadata.filter((x) => !mq || (x.key + x.value).toLowerCase().includes(mq)));
  const errs = $derived(m.findings.filter((f) => f.severity === 'error'));
  const steps = $derived((m.history?.groups ?? []).flatMap((g) => g.steps ?? []));
  // a held revision breaks what its targets run and nothing runs it: the history says so, with why in the tooltip
  const held = $derived(steps.find((h) => h.version === m.version && h.class === 'held'));
  const SEC: Record<string, string> = { readiness: 'c-readiness', interfaces: 'c-ifaces', dependencies: 'c-deps', configuration: 'c-config' };
  const secName = (k: string) => (k === 'runtime' ? 'workload' : k);
  const sigTone = $derived(signatureTone(m.prov.sig?.status));
  const nSecret = $derived(countWhere(m.keys, (k) => k.secretRef));
  // the keys list: a search over the key names and the required or secret-ref filter
  const cfq = $derived((p.get('cfq') || '').toLowerCase()), cff = $derived(p.get('cff') || '');
  const keysF = $derived(m.props.filter((k) => (!cfq || k.key.toLowerCase().includes(cfq)) && (!cff || (cff === 'required' ? k.required : cff === 'secret' ? !!k.secretRef : true))));
  const envf = $derived(p.get('envf') || '');
  const envsF = $derived(m.envs.filter((e) => !envf || (envf === 'expired' ? e.expired : e.lifetime === envf)));
  const mk = $derived(pageParam('mkp', Infinity, p)), me = $derived(pageParam('mep', Infinity, p));
  const keys20 = $derived(m.keys.slice((mk - 1) * 20, mk * 20)), env10 = $derived(m.envs.slice((me - 1) * 10, me * 10));
  const P = $derived(m.prov);
  const PROVS = ['declared', 'accepted', 'attested', 'inferred'] as const;
  const fpv = $derived(p.get('fpv') || '');
  const srcFile = $derived(m.code.files.find((f) => f.kind === 'contract'));
  const lines = $derived((srcFile?.text ?? '').replace(/\n$/, '').split('\n'));
  const slp = $derived(pageParam('slp', Infinity, p)), SL = 120;
  // retire, deprecate and remove live on the service page alone (one path per action, cold test 5 f)
  // one compare view (flow audit C2): a compare names the two versions it compares in its title, never the newest alone
  const pair = $derived((m.cmp || m.cmpErr) && /^[^.]+\S*\.\.\S+$/.test(p.get('compare') ?? '') ? (p.get('compare')!.split('..') as [string, string]) : null);
</script>

<Crumb parts={[[m.name, detailHref('svc', m.name)], [pair ? pair.join(' → ') : `contract ${m.version}`]]} />
<PageHeader title={m.name} asOf={m.meta.asOf} code={m.code} owner={m.team || undefined}>
  {#snippet heading()}{' '}<span class="ver2" data-compare={pair ? pair.join('..') : undefined}>{pair ? pair.join(' → ') : m.version}</span>{/snippet}
  <!-- a compare Pacto could not make states no revision's validity or signature (U06, RC06): neither side of it was read -->
  {#snippet status()}{#if pair && m.cmpErr}<span class="tag dash" data-cmp-none>not compared</span>{:else}{#if m.current}<span class="tag">current</span>{:else if held}<span class="tag err" title={held.reason}>breaking, nothing runs it</span>{:else}<span class="tag dash">earlier revision</span>{/if}<span class="tag"><Sw status={sigTone} word="signature {m.prov.sig?.status ?? 'unknown'}" /></span>{/if}{/snippet}
  {#snippet mid()}{#if !(pair && m.cmpErr)}<a class="tag" href="#c-validation"><Sw status={m.valid ? 'ok' : 'err'} word={m.valid ? 'valid' : 'invalid'} /></a>{/if}{/snippet}
  {#snippet more()}{#if m.current}<OwnerEdit name={m.name} team={m.team} contacts={m.contacts} truncated={m.contactsTruncated} menu />{/if}{/snippet}
</PageHeader>
<Strip4 name={m.name} status={m.status} />
{#if m.digest || m.prov.sig?.signer || m.pactoVersion}<Fold title="Details" summary={m.prov.sig?.signer ? `signed by ${actorWord(m.prov.sig.signer)}` : m.digest ? 'digest' : 'contract format'}><dl class="kvg">{#if m.pactoVersion}<dt>contract format</dt><dd>Pacto {m.pactoVersion}</dd>{/if}{#if m.digest}<dt>digest</dt><dd><Copyable full={m.digest} /></dd>{/if}{#if m.prov.sig?.signer}<dt>signer</dt><dd><Copyable full={m.prov.sig.signer} /></dd>{/if}</dl></Fold>{/if}
{#if !m.valid && errs.length}<div class="banner err"><Sw status="err" word="invalid" /> {plural(countOf(errs), 'error')}. <a href="{withQ(pathOf(), { vfp: '' })}#c-validation">First finding: {errs[0].message}</a></div>{/if}
{#if m.cmp}<AggDiff name={m.name} cmp={m.cmp} page={pageParam('page', Infinity, p)} />{:else if m.cmpErr}<Empty title="Pacto could not compare {m.cmpErr.a} with {m.cmpErr.b}" why="{humanText(m.cmpErr.why)}. Pick two versions from the history below, or type one in Compare two revisions." act={null} />{/if}
<Fig question="What does {m.name} {m.version} offer, and what does it need?" {answer}>
  <Focus {spec} />
  {#snippet aside()}<ul class="rlist">{#each m.completeness as [k, s] (k)}<li><span class="g g-{s === 'missing' ? 'warn' : s === 'declared' ? 'ok' : 'unknown'}" data-drill={s === 'missing' && k === firstGap ? `gap:${m.name}` : undefined}>{s === 'missing' ? '▲' : s === 'declared' ? '✓' : '?'}</span><a href="#{SEC[k] ?? 'c-fields'}">{secName(k)}</a> <span class="more">{s}</span></li>{/each}</ul><p class="more">{declared} of {plural(countOf(m.completeness), 'section')} declared. Completeness counts what the contract declares; whether readiness passes is part of Contract valid above.</p>{/snippet}
</Fig>
{#if m.svc && rev}<Fig cls="fig-fleet" question="What is around {m.name} {m.version}?" answer="The services that call it and the ones it calls, with this revision at the centre."><FleetMap svc={m.svc} revision={rev} scope={scopeQuery()} /></Fig>{/if}
{#if m.hread}<HistorySection name={m.name} read={m.hread} curVer={m.version} focus={m.current ? [] : [m.version]} />{/if}
<div class="folds">
  <Fold id="c-ifaces" title="Interfaces and operations" summary="{plural(countOf(m.ifaces), 'interface')} · {plural(nOps, 'operation')}" open={anyQ('opi', 'opq', 'opm', 'opp')}>
    <div class="cards">{#each m.ifaces as i (i.name)}<div class="dcard"><h3><a href={withQ(pathOf(), { opi: opi === i.name ? '' : i.name, opp: '' })}>{i.name}</a> <Pmk prov="declared" /></h3><dl class="kvg"><dt>type</dt><dd>{i.type}</dd><dt>ref</dt><dd><Copyable full={i.ref} /></dd><dt>visibility</dt><dd>{i.visibility}</dd><dt>operations</dt><dd>{#if i.ops == null}<span class="g g-unknown">?</span> document unreadable{:else}{fmt(i.ops)}{/if}</dd></dl></div>{/each}</div>
    <div class="bar"><Filt key="opq" ph="Search {fmt(nOps)} operations" /><Fsegs key="opm" opts={[['GET', 'GET'], ['POST', 'POST'], ['PUT', 'PUT'], ['DELETE', 'DELETE'], ['mutating', '✎ mutating']]} />{#if opi}<a class="fchip" href={withQ(pathOf(), { opi: '' })}>{opi} ×</a>{/if}</div>
    <PagedList items={opsF} key="opp" per={40} label="operations">{#snippet row(o)}<li><span class="k" title={o.path}><span class="mth">{o.method}</span> {o.path}</span><span title={o.summary}>{o.summary}</span><span>{o.mutating ? '✎ mutating' : 'read only'}</span><span class="more" title={o.iface}>{o.iface}</span></li>{/snippet}</PagedList>
    {#if m.operations.length < nOps}<p class="more">{fmt(nOps - m.operations.length)} more operations are not in this answer: <span class="mono">pacto fleet get revision:{m.name}@{m.version}</span> lists them all.</p>{/if}
  </Fold>
  <Fold id="c-deps" title="Dependencies" summary="{countOf(m.deps)} · {cnt((d) => !d.required)} optional · {cnt((d) => !!d.unresolved)} unresolved{m.hiddenDeps ? ` · ${m.hiddenDeps} hidden` : ''}" open={anyQ('dpf', 'dpfp', 'dep')}>
    <Fsegs key="dpf" opts={[['in-range', '✓ in range', cnt((d) => d.rangeStatus === 'in-range')], ['out-of-range', '✕ out of range', cnt((d) => d.rangeStatus === 'out-of-range')], ['unknown', '? unknown', cnt((d) => d.rangeStatus === 'unknown')], ['unresolved', '✕ unresolved', cnt((d) => !!d.unresolved)], ['optional', 'optional', cnt((d) => !d.required)]]} />
    {#if m.hiddenDeps}<p class="more">{m.hiddenDeps} more dependencies are hidden by your permissions.</p>{/if}
    <PagedList items={m.deps.filter((d) => !dpf || (dpf === 'optional' ? !d.required : dpf === 'unresolved' ? d.unresolved : d.rangeStatus === dpf))} key="dpfp" per={12} label="dependencies">{#snippet row(d)}<li class="dep {d.name === p.get('dep') ? 'hl' : ''}" data-dep={d.name} aria-current={d.name === p.get('dep') ? 'true' : undefined}><span class="k"><a href={detailHref(d.ext ? 'ext' : 'svc', d.name)} data-ent="{d.ext ? 'ext' : 'svc'}:{d.name}">{d.name}</a> <Pmk prov={d.recon === 'observed' ? 'observed' : 'declared'} tip={d.recon === 'observed' ? 'Observed, not declared' : d.recon === 'both' ? 'Declared and observed' : 'Declared, not observed'} /></span><span>{d.compatibility ? `accepts ${d.compatibility}` : ''}</span><span><Sw status={d.rangeStatus} word={d.rangeStatus.replace(/-/g, ' ')} /></span><span>{d.required ? 'required' : 'optional'}</span><span class="sub">{#if d.claim?.identity}identity <Copyable full={d.claim.identity} shown={d.claim.identity.length > 40 ? d.claim.identity.slice(0, 38) + '…' : d.claim.identity} />{' · '}{/if}<a href={withQ(pathOf(), { dep: d.name })}>Details</a></span></li>{/snippet}</PagedList>
  </Fold>
  <Fold id="c-config" title="Configuration and policies" summary="{plural(countOf(m.configs), 'block')} · {plural(countOf(m.keys), 'key')} · {plural(nSecret, 'secret ref')} · {plural(countOf(m.policies), 'policy', 'policies')}" open={anyQ('cfp', 'cfq', 'cff')}>
    <div class="cards">{#each m.configs as c (c.name)}<div class="dcard"><h3>{c.name} <Pmk prov="declared" /></h3><dl class="kvg"><dt>required</dt><dd>{c.required ? 'required' : 'optional'}</dd>{#if c.schema}<dt>schema</dt><dd><Copyable full={c.schema} /></dd>{/if}{#if c.ref}<dt>ref</dt><dd><Copyable full={c.ref} /></dd>{/if}</dl></div>{/each}</div>
    {#if m.props.length}<div class="bar"><Filt key="cfq" ph="Search {fmt(m.props.length)} keys" /><Fsegs key="cff" opts={[['required', 'required', countWhere(m.props, (k) => k.required)], ['secret', '🔒 secret refs', countWhere(m.props, (k) => k.secretRef)]]} /></div>
    <PagedList items={keysF} key="cfp" per={50} label="configuration keys">{#snippet row(k)}<li><span class="k"><Copyable full={k.key} shown={k.key.length > 48 ? k.key.slice(0, 46) + '…' : k.key} /></span><span>{k.type || 'untyped'}{k.def ? ` · default ${k.def}` : ''}</span><span>{k.required ? 'required' : 'optional'}</span><span class="more">{k.block}</span>{#if k.secretRef || k.description}<span class="sub">{#if k.secretRef}🔒 secret ref (metadata only) <Copyable full={k.secretRef} shown={k.secretRef.length > 50 ? k.secretRef.slice(0, 48) + '…' : k.secretRef} />{/if}{k.description ? ' ' + k.description : ''}</span>{/if}</li>{/snippet}</PagedList>{/if}
    {#if !m.configs.length && !m.policies.length}<p class="more">The contract declares no configuration and no policy.</p>{/if}
    {#if m.policies.length}<h3 class="h4">Policies <span class="more">{countOf(m.policies)}</span></h3><ul class="rows">{#each m.policies as x (x.name)}<li><span class="t1">{x.name} <Pmk prov="declared" /></span><span class="r">{#if x.ref}<Copyable full={x.ref} />{/if}</span></li>{/each}</ul>{/if}
  </Fold>
  <Fold id="c-envs" title="Environments and values" summary="{m.envTotal} environments · {countWhere(m.envs, (e) => e.lifetime === 'temporary')} temporary · {countWhere(m.envs, (e) => e.expired)} expired" open={anyQ('envp', 'envf', 'mkp', 'mep')}>
    <Fsegs key="envf" opts={[['persistent', 'persistent', countWhere(m.envs, (e) => e.lifetime === 'persistent')], ['temporary', 'temporary', countWhere(m.envs, (e) => e.lifetime === 'temporary')], ['expired', '▲ expired', countWhere(m.envs, (e) => e.expired)]]} />
    <PagedList items={envsF} key="envp" per={20} label="environments">{#snippet row(e)}<li><span class="k" title={e.name}><a href={withQ(pathOf(), { env: e.name })}>{e.name}</a></span><span>{#if e.file}<Copyable full={e.file} />{:else}no values file{/if}</span><span>{e.lifetime}{#if e.expires}{' · '}{#if e.expired}<span class="g g-warn">▲</span> expired {:else}expires {/if}{e.expires}{/if}{#if e.expired}{' '}<AgentPrompt spec={promptOf(envSpec({ name: m.name, team: m.team }, e))} />{/if}</span><span><Sw status={e.status} word={envCheckWord(e.status, e.findings)} /></span><span class="sub">owner {#if e.owner.team}<a href={detailHref('team', e.owner.team)}>{e.owner.team}</a>{:else}none{/if}{e.owner.dri ? ` · dri ${e.owner.dri}` : ''}</span></li>{/snippet}</PagedList>
    {#if m.envTotal > m.envs.length}<p class="more">{m.envTotal - m.envs.length} more environments are not in this answer.</p>{/if}
    <h3 class="h4">Values by key and environment</h3>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scroll region takes focus so the keyboard can scroll it) -->
    <div class="mtx" tabindex="0" role="region" aria-label="Values by key and environment"><table><thead><tr><th>key</th>{#each env10 as e (e.name)}<th title={e.name}>{e.name.length > 18 ? e.name.slice(0, 16) + '…' : e.name}</th>{/each}</tr></thead><tbody>{#each keys20 as k (k.block + '/' + k.key)}<tr><th title={k.key}>{k.key.length > 30 ? k.key.slice(0, 28) + '…' : k.key}</th>{#each env10 as e (e.name)}{@const set = e.sets.includes(`${k.block}/${k.key}`)}<td title={k.secretRef ? 'secret ref: the value is never shown' : !e.file ? 'no values file: default' : set ? 'set by ' + e.file : 'default'}>{#if k.secretRef}🔒 ref{:else if set}F set{:else}<span class="more">default</span>{/if}</td>{/each}</tr>{/each}</tbody></table></div>
    <div class="pager"><span>keys {(mk - 1) * 20 + 1}–{Math.min(m.keys.length, mk * 20)} of {countOf(m.keys)} · environments {(me - 1) * 10 + 1}–{Math.min(m.envs.length, me * 10)} of {countOf(m.envs)}</span><span class="sp"><a class="btn" href={withQ(pathOf(), { mkp: Math.max(1, mk - 1) })}>‹ keys</a><a class="btn" href={withQ(pathOf(), { mkp: Math.min(Math.max(1, Math.ceil(m.keys.length / 20)), mk + 1) })}>keys ›</a><a class="btn" href={withQ(pathOf(), { mep: Math.max(1, me - 1) })}>‹ environments</a><a class="btn" href={withQ(pathOf(), { mep: Math.min(Math.max(1, Math.ceil(m.envs.length / 10)), me + 1) })}>environments ›</a></span></div><p class="more">F: value set by the environment's file · default: the schema default · 🔒 ref: a secret reference; its value is never read or shown.</p>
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
  <Fold id="c-prov" title="Provenance, signature and SBOM" summary="{P.sig?.status ?? 'unknown'} · {P.referrers ? plural(countOf(P.referrers), 'referrer') : 'referrers unavailable'} · {P.sbom ? `SBOM ${fmt(P.sbom.packages)} packages` : 'no SBOM'}">
    <div class="flow"><Station name="signature" sub="{P.sig?.status ?? 'unknown'}{P.sig?.source ? ' · source ' + P.sig.source : ''}" state={signatureTone(P.sig?.status)} /><span class="arrow"></span><Station name="owner right" sub={P.ownerRight ? (P.ownerRight.allowed ? 'the signer may publish for this owner' : P.ownerRight.message || 'signer lacks the owner right') : 'not checked'} state={P.ownerRight ? (P.ownerRight.allowed ? 'ok' : 'err') : 'unknown'} /></div>
    <!-- the digest and the signer are copied from Details (one Copy per value on the page) -->
    <dl class="kvg">{#if m.digest}<dt>digest</dt><dd><span class="mono" title={m.digest}>{short(m.digest)}</span> <span class="more">copy it under Details</span></dd>{/if}<dt>status</dt><dd><Sw status={P.sig?.status ?? 'unknown'} /></dd>{#if P.sig?.signer}<dt>signer</dt><dd>{#if P.sig.signer === m.prov.sig?.signer}<span class="mono">{actorWord(P.sig.signer)}</span>{:else}<Copyable full={P.sig.signer} />{/if}</dd>{/if}{#if P.sig?.issuer}<dt>issuer</dt><dd><Copyable full={P.sig.issuer} /></dd>{/if}{#if P.sig?.signerRepository}<dt>repository</dt><dd>{P.sig.signerRepository}</dd>{/if}{#if P.sig?.signerCommit}<dt>commit</dt><dd><Copyable full={P.sig.signerCommit} shown={P.sig.signerCommit.slice(0, 12)} /></dd>{/if}{#if P.sig?.expectedSigner}<dt>expected signer</dt><dd><Sw status="err" word="mismatch" /> <Copyable full={P.sig.expectedSigner} /></dd>{/if}{#if P.sig?.reason}<dt>reason</dt><dd>{P.sig.reason}</dd>{/if}{#if m.publish}<dt>publish.bundle</dt><dd><Copyable full={m.publish.bundle} /></dd>{#if m.publish.deploy}<dt>publish.deploy</dt><dd><Copyable full={m.publish.deploy} /></dd>{/if}{/if}<dt>read from</dt><dd>{P.source || 'unknown'}{P.checkedAt ? ' · checked ' + asOfText(P.checkedAt) : ''}</dd></dl>
    <h3 class="h4">OCI referrers</h3>{#if P.referrers}{#if P.referrers.length}<ul class="rows">{#each P.referrers as x (x.digest)}<li><span class="t1">{kindWord(x.type)}</span><span class="more mono">{x.type}</span><span class="r"><Copyable full={x.digest} /></span></li>{/each}</ul>{:else}<Calm>This revision carries no referrer: no signature, scan or approval is attached.</Calm>{/if}{:else}<p><Sw status="unknown" word="referrers unavailable" /> <span class="more">{P.referrersWhy}</span></p>{/if}
    <h3 class="h4">SBOM {#if P.sbom}<span class="more">{P.sbom.format} · {fmt(P.sbom.packages)} packages · {plural(countOf(P.sbom.licenses), 'licence')}</span>{/if}</h3>
    <p class="more">{P.sbom ? '' : 'The bundle carries no SBOM Pacto can read. '}<a href={withQ(detailHref('svc', m.name), { sec: 'open' })}>Packages, licences and vulnerabilities: the service's Security section</a></p>
  </Fold>
  <Fold id="c-breaks" title="Announced breaks" summary={String(m.breaks.length)}>
    {#if m.breaks.length}<PagedList items={m.breaks} key="bkp" per={20} label="announced breaks">{#snippet row(b)}<li><span class="k" title={b.reason}>{b.reason}</span><span><a href={detailHref('svc', b.consumer)}>{b.consumer}</a></span><span>{b.expires ? 'expires ' + b.expires : 'no expiry'}</span><span></span></li>{/snippet}</PagedList>{:else}<Calm>This contract announces no break.</Calm>{/if}
    {#if m.breaksHidden}<p class="more">{m.breaksHidden} more breaks are hidden by your permissions.</p>{/if}
  </Fold>
  <Fold id="c-acc" title="Accepted ranges and breaks" summary="{plural(countOf(m.accepted), 'range')} · {m.acceptedBreaks ? `${plural(countOf(m.acceptedBreaks), 'break')}` : 'breaks unknown'}" open={anyQ('acp')}>
    {#if m.accepted.length}<PagedList items={m.accepted} key="acp" per={20} label="acceptance records">{#snippet row(a)}<li><span class="k" title={a.field}>{a.field}</span><span><Pmk prov="accepted" tip="Accepted by {a.signer}" worded={false} />{a.signer}</span><span><Sw status={acceptanceTone(a.state)} word={a.state} /></span><span></span></li>{/snippet}</PagedList>{:else}<p class="more">Nobody accepted an inferred field into this revision.</p>{/if}
    {#if m.acceptedBreaks?.length}<h3 class="h4">Accepted breaks</h3><ul class="rows">{#each m.acceptedBreaks as b, i (i)}<li><span class="t1">{b.provider} {b.version}</span><span class="r" title={b.reason}><Sw status={acceptanceTone(b.state, true)} word={b.state} /> by {b.signer}</span></li>{/each}</ul>{/if}
    {#if !m.acceptedBreaks}<p class="more">No source read the acceptance records attached to this revision, so its accepted breaks are unknown.</p>{:else if m.acceptedWhy}<p class="more">{m.acceptedWhy}</p>{/if}
    {#if m.acceptedBreaksHidden}<p class="more">{m.acceptedBreaksHidden} more accepted breaks are hidden by your permissions.</p>{/if}
  </Fold>
  <Fold id="c-validation" title="Validation and checks" summary="{m.valid ? 'valid' : 'invalid'} · {plural(countOf(m.checks), 'check')} · {plural(countOf(m.findings), 'finding')}" open={anyQ('vfp') || !m.valid}>
    <div class="flow">{#each m.stages as s, i (s.name)}{#if i}<span class="arrow"></span>{/if}<Station name={s.name} sub={checkStage(s.status).word} state={checkStage(s.status).tone} />{/each}</div>
    <h3 class="h4">Custom checks</h3>{#if m.checks.length}<ul class="rows">{#each m.checks as c (c.name)}<li><span class="t1">{c.name}</span><span class="r"><Copyable full={c.file} /></span></li>{/each}</ul>{:else}<p class="more">The contract declares no custom check.</p>{/if}
    <h3 class="h4">Findings <span class="more">{countOf(m.findings)}</span></h3>{#if m.findings.length}<PagedList items={m.findings} key="vfp" per={10} label="findings">{#snippet row(f, k)}<li id="vf-{k}"><span class="k"><Sw status={f.severity} word={f.severity} /> {human(f.code)}</span><span title={f.path}>{f.path}</span><span></span><span></span><span class="sub">{f.message}</span></li>{/snippet}</PagedList>{:else}<Calm>Validation found nothing to fix.</Calm>{/if}
  </Fold>
  <Fold id="c-fields" title="Field provenance" summary={m.fields ? `${plural(countOf(m.fields), 'field')} · ${PROVS.map((k) => `${countWhere(m.fields!, (f) => f.prov === k)} ${k}`).join(' · ')}` : 'unknown for this revision'} open={anyQ('fpv', 'fdp')}>
    {#if m.fields}<Fsegs key="fpv" opts={PROVS.map((k): [string, string, number] => [k, k, countWhere(m.fields!, (f) => f.prov === k)])} />{#if m.fieldsHidden}<p class="more">{m.fieldsHidden} fields are hidden by your permissions.</p>{/if}
      <PagedList items={m.fields.filter((f) => !fpv || f.prov === fpv)} key="fdp" per={50} label="fields">{#snippet row(f)}<li><span class="k" title={f.path}>{f.path}</span><span><Pmk prov={f.prov} />{f.prov}</span><span title={f.by}>{f.by}</span><span>{f.asOf ? asOfText(f.asOf) : ''}</span></li>{/snippet}</PagedList>
    {:else}<p class="more">Pacto reports where each field comes from for a service's current revision only.</p>{/if}
  </Fold>
  <Fold id="c-meta" title="Metadata and extensions" summary={plural(countOf(m.metadata), 'key')} open={anyQ('mdq', 'mdp')}>
    <div class="bar"><Filt key="mdq" ph="Search {plural(countOf(m.metadata), 'key')}" /></div><PagedList items={metaF} key="mdp" per={50} label="metadata keys">{#snippet row(x)}<li><span class="k" title={x.key}>{x.key}</span><span style="grid-column:span 3"><Copyable full={x.value || '""'} shown={(x.value || '""').length > 64 ? x.value.slice(0, 62) + '…' : x.value || '""'} /></span></li>{/snippet}</PagedList>
  </Fold>
  <Fold id="c-lim" title="What Pacto cannot see" summary={plural(m.limitationsTotal, 'limitation')}>
    {#if m.limitations.length}<ul class="rows">{#each m.limitations as l, i (i)}<li><span class="t1 mono">{l.code}</span><span class="more">{l.source}</span><span class="s">{l.message}</span></li>{/each}</ul>{#if m.limitationsTotal > m.limitations.length}<p class="more">{m.limitationsTotal - m.limitations.length} more limitations are not in this answer.</p>{/if}{:else}<p class="more">Pacto reports no limitation for this revision.</p>{/if}
  </Fold>
  <Fold id="c-src" title="Source" summary="{srcFile?.name ?? 'pacto.yaml'} · {plural(countOf(lines), 'line')}" open={anyQ('slp')}>
    <pre class="code srcv">{#each lines.slice((slp - 1) * SL, slp * SL) as l, i (i)}{#if i}{'\n'}{/if}<span class="ln">{(slp - 1) * SL + i + 1}</span>{l}{/each}</pre><Pager k="slp" n={lines.length} per={SL} p={slp} label="lines" /><p class="more">The {srcFile?.name ?? 'pacto.yaml'} of this revision, read from the bundle ({plural(countOf(lines), 'line')}).</p>
  </Fold>
</div>
{#if dsel}{@const c = dsel.claim}<Drawer title="Dependency {dsel.name}" closeHref={dclose}>{#snippet foot()}<a class="btn" href={dclose}>Close</a>{/snippet}
  <dl class="kvg"><dt>ref</dt><dd><Copyable full={c?.requestedRef || dsel.name} /></dd><dt>required</dt><dd>{dsel.required ? 'required' : 'optional'}</dd><dt>compatibility</dt><dd>{dsel.compatibility || '—'} <Sw status={dsel.rangeStatus} word={dsel.rangeStatus.replace(/-/g, ' ')} /></dd>{#if c?.identity}<dt>identity</dt><dd><Copyable full={c.identity} /></dd>{/if}{#if c?.lockedDigest}<dt>pacto.lock</dt><dd>{c.lockedVersion ?? ''} <Copyable full={c.lockedDigest} /></dd>{/if}<dt>reconciliation</dt><dd>{dsel.recon}</dd></dl>
  <h3 class="h4">Behavioural requirements against the provider's guarantees</h3>{#if c?.requires?.length}<ul class="rows">{#each c.requires as rq, i (i)}{#each Object.entries(rq).filter(([k]) => k !== 'interface') as [k, v] (k)}{@const miss = (c.unmet ?? []).find((u) => u.interface === rq.interface && u.guarantee === k)}<li><span class="t1">{rq.interface} · {k}</span><span class="r"><Sw status={miss ? 'err' : c.guaranteeStatus === 'unknown' ? 'unknown' : 'ok'} word={miss ? `requires ${v}, provider guarantees ${miss.offered || 'nothing'}` : `requires ${v}`} /></span></li>{/each}{/each}</ul>{:else}<p class="more">This dependency declares no requirements.</p>{/if}
  {#if !dsel.unresolved}<p><a class="btn" href={detailHref(dsel.ext ? 'ext' : 'svc', dsel.name)}>Open {dsel.name}</a></p>{/if}
</Drawer>{/if}
<Tv n={m.ifaces.length + m.deps.length}><Table cols={[{ l: 'Interface', w: '30%', v: (i) => i.name }, { l: 'Type', w: '20%', v: (i) => i.type }, { l: 'Visibility', w: '20%', v: (i) => i.visibility }, { l: 'Operations', w: '30%', num: true, v: (i) => (i.ops == null ? 'unknown' : i.ops) }]} rows={m.ifaces} label="Interfaces" page={pageParam('page', Infinity, p)} /><Table cols={[{ l: 'Dependency', w: '30%', v: (d) => d.name }, { l: 'Accepts', w: '20%', v: (d) => d.compatibility }, { l: 'Status', w: '25%', v: (d) => d.rangeStatus }, { l: 'Required', w: '25%', v: (d) => (d.required ? 'required' : 'optional') }]} rows={m.deps} label="Dependencies" pageKey="dpage" page={+(p.get('dpage') || 1)} /></Tv>

<AuditSection {...m.aud} ref="service/{m.name}@{m.version}" />
