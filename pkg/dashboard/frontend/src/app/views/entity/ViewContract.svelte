<script lang="ts">
  import { W } from '../../kit/words.ts';
  import { rangeKey } from '../../data/shell/home.ts';
  import type { FactRow } from '../../data/fact.svelte.ts';
  import FactList from '../../kit/FactList.svelte';
  import { is, toneOf, wordOf, glyphOf } from '../../data/states.ts';
  import { keyedRow, checkedRow, breakOfRow, rowText } from '../../data/factRows.ts';
  import { words } from '../../data/refusal.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Empty from '../../kit/Empty.svelte';
  import { refuseParam } from '../../data/urlParams.ts';
  import Calm from '../../kit/Calm.svelte';
  import { human, humanText } from '../../kit/human.ts';
  import { actorWord, clip } from '../../../lib/format.ts';
  // viewContract for a service's current contract and for one revision (v/<version>): what it offers and
  // needs with its completeness ring, how it changed over time, then every section folded. The Code view is the
  // revision's own pacto.yaml from the server, byte for byte. Compare two revisions picks A and B from the revisions
  // read and opens the compare; the full history strip arrives with the change history. The Audit log about the
  // revision closes the page.
  import Crumb from '../../kit/Crumb.svelte';
  import Pager from '../../kit/Pager.svelte';
  import Strip4 from '../../kit/Strip4.svelte';
  import Fig from '../../kit/Fig.svelte';
  import FactFig from '../../kit/FactFig.svelte';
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
  import { compareHref } from '../../kit/doors.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import HistorySection from '../changes/HistorySection.svelte';
  import type { HistoryRead } from '../../data/shell/entity.ts';
  import { plural, fmt, detailHref, q, withQ, pathOf, asOfText, pageParam, short } from '../../kit/kit.ts';
  import { kindWord } from '../../data/shell/entity.ts';
  import { promptOf, readinessSpec, envSpec } from '../../kit/prompts.ts';
  import { persistenceSaid } from '../../data/ax/counts.ts';
  import { fact, factSaid, factMore, type Fact } from '../../data/fact.svelte.ts';
import { signatureTone, envCheck, acceptanceTone, checkStage } from '../../data/facts.ts';
  import type { ContractModel } from '../../data/shell/entity.ts';
  import { toneSt } from '../../iso/scenes.ts';
  import type { St } from '../../iso/geo.ts';
  import FleetMap from '../../map/FleetMap.svelte';
  import { scopeQuery } from '../../data/shell/home.ts';
  let { m }: { m: ContractModel & { hread?: HistoryRead | null } } = $props();

  const p = $derived(q());
  // the revision in its neighbourhood, drawn in isometric: the running version takes the service's state, an older one
  // that still runs somewhere needs attention, one that runs nowhere is unknown
  const rev = $derived.by(() => { const v = m.svc; if (!v) return null; const ver = m.version;
    const run = v.targets.filter((t) => t.version && t.version.replace(/^v/, '') === ver.replace(/^v/, ''));
    const state: St = ver === v.version ? toneSt(v.state) : run.length ? 'attention' : 'unknown';
    return { ver, state, targets: run.length ? run : ver === v.version ? v.targets : [], note: `Revision ${ver} of ${v.name}: ${ver === v.version ? 'the running version' : run.length ? 'still runs on some targets' : 'not running anywhere'}. Providers on the right, consumers on the left, the offerings it declares behind, its Stages and targets in front.` }; });
  const anyQ = (...ks: string[]) => ks.some((k) => p.get(k));
  // one drill per cause: every gap opens the same story, so only the first gap's glyph carries it (two 24 px marks in a row overlap)
  const firstGap = $derived(m.completeness.find(([, s]) => is('completeness.section', s, 'gap'))?.[0]);
  const opi = $derived(p.get('opi') || ''), opq = $derived((p.get('opq') || '').toLowerCase()), opm = $derived(p.get('opm') || '');
  const opsF = $derived(m.operations.filter((o) => (!opi || o.iface === opi) && (!opm || (opm === 'mutating' ? o.mutating : o.method === opm)) && (!opq || `${o.method} ${o.path} ${o.summary}`.toLowerCase().includes(opq))));
  // the lead names the services it needs; an offering it claims is infrastructure, not a provider to select
  const svcDeps = $derived(m.deps.filter((d) => !d.offering));
  const PROVS = ['declared', 'accepted', 'attested', 'inferred'] as const;
  const PROV_KEY = { declared: 'fieldsDeclared', accepted: 'fieldsAccepted', attested: 'fieldsAttested', inferred: 'fieldsInferred' } as const;
  // every count of this page is served (pkg/facts contract.*, over the revision detail it renders): C(part) is its fact
  const o = $derived({ object: m.revKey });
  const C = (k: string) => fact(`contract.${k}`, o);
  // the figures a list sits under, read by their own key so the list (kit/FactList) pages that very answer (RC12)
  const PF = $derived(fact('contract.policies', o)), VF = $derived(fact('contract.findings', o)), RF = $derived(fact('registry.referrers', { object: m.digest }));
  // a served total as a bare number in words around it ('unknown' while Pacto cannot tell, '…' while read)
  const N = (k: string) => { const f = C(k); return f.state === 'loading' ? '…' : f.state !== 'known' ? 'unknown' : String(f.total); };
  // a segment's number when Pacto knows it; none while read or unknown (never a 0)
  const n = (k: string) => { const f = C(k); return f.state === 'known' ? f.total : undefined; };
  const OPS = $derived(C('operations'));
  const spec = $derived({
    center: { label: `${m.name} ${m.version}`, sub: `${N('sectionsDeclared')} of ${factSaid(C('sections'))} · ${m.valid ? 'valid' : 'invalid'}`, tone: m.status == null ? 'unknown' : m.status.wd ? 'warn' : 'accent' },
    lt: 'Offers', rt: 'Needs',
    // Focus caps each side itself: +N more opens the rest in the drawing's own panel
    left: m.ifaces.map((i) => ({ label: i.name, sub: `${i.type} · ${i.ops == null ? 'operations unknown' : plural(i.ops, 'operation')}`, tone: i.ops == null ? 'unknown' : 'ok', edge: { label: i.visibility } })),
    right: svcDeps.map((d): FocusNode => d.ext ? { label: d.name, sub: 'external system', tone: 'reference', ent: 'ext:' + d.name, edge: { label: `${d.required ? 'required' : 'optional'} · external`, style: d.required ? 'solid' : 'dash' } } : { label: d.name, sub: d.rangeStatus.replace(/-/g, ' '), tone: toneOf('range.status', d.rangeStatus), ent: 'svc:' + d.name, href: detailHref('svc', d.name), edge: { label: `${d.required ? '' : 'optional · '}${d.compatibility ? 'accepts ' + d.compatibility : 'declared'}`, style: d.required ? 'solid' : 'dash', tone: toneOf('range.edge', d.rangeStatus), pk: d.rangeStatus === 'out-of-range' ? rangeKey(m.name, d.name) : undefined } }),
  });
  // RC12 (lane factunion): a caption counts only what the body under it lists. These folds list the revision's own read
  // (client-filtered), so their captions name what they hold in words and each count stands with the list that pages it
  const answer = $derived(`Its interfaces on the left and what it needs on the right, as its contract declares them${m.hiddenDeps ? `; ${m.hiddenDeps} dependencies are hidden by your permissions` : ''}.`);
  const dpf = $derived(p.get('dpf') || '');
  // the dependency drawer (?dep=): what the contract declares for it, its pin and its requirements
  const dsel = $derived(m.deps.find((d) => d.name === p.get('dep')) ?? null);
  // R9-34 (RC52): a ?dep= that names no dependency of this contract is said through the one notice (RenderView), never ignored
  $effect(() => { const d = p.get('dep'); if (d && !dsel) refuseParam('dep', `${m.name} has no dependency called ${d}, so no dependency is selected`); });
  const dclose = $derived(withQ(pathOf(), { dep: '' }));
  const errs = $derived(m.findings.filter((f) => f.severity === 'error'));
  const steps = $derived((m.history?.groups ?? []).flatMap((g) => g.steps ?? []));
  // a held revision breaks what its targets run and nothing runs it: the history says so, with why in the tooltip
  const held = $derived(steps.find((h) => h.version === m.version && h.class === 'held'));
  // R17-09 (RC21): ?focus=<readiness check> opens the readiness section on that claim and focuses it
  const rdFocus = $derived(m.readiness?.checks.some((c) => c.id === p.get('focus')) ? p.get('focus')! : '');
  $effect(() => { const f = rdFocus; if (!f) return; requestAnimationFrame(() => { const el = document.getElementById(`c-rd-${f}`); el?.closest('details')?.setAttribute('open', ''); el?.focus({ preventScroll: false }); }); });
  const SEC: Record<string, string> = { readiness: 'c-readiness', interfaces: 'c-ifaces', dependencies: 'c-deps', configuration: 'c-config' };
  const secName = (k: string) => (k === 'runtime' ? 'workload' : k);
  const sigTone = $derived(signatureTone(m.prov.sig?.status));
  // the keys list: a search over the key names and the required or secret-ref filter
  // RC12: each list under a facet bar is the rows of the fact its facet counts, paged on the server; the revision's read only
  // dresses a row it holds (by name), and a row it does not hold says where to read it
  const cff = $derived(p.get('cff') || '');
  const propOf = $derived(new Map<string, (typeof m.props)[number]>(m.props.map((k) => [`${k.block}.${k.key}`, k] as const)));
  const envf = $derived(p.get('envf') || '');
  const envOf = $derived(new Map(m.envs.map((e) => [e.name, e] as const)));
  const depKey = $derived(dpf === 'optional' ? 'contract.dependenciesOptional' : dpf === 'unresolved' ? 'contract.dependenciesUnresolved' : dpf === 'in-range' ? 'contract.dependenciesInRange' : dpf === 'out-of-range' ? 'contract.dependenciesOutOfRange' : dpf === 'unknown' ? 'contract.dependenciesRangeUnknown' : 'contract.dependencies');
  const depOf = $derived(new Map(m.deps.map((d) => [d.name, d] as const)));
  // a served dependency row in the table's words: the revision read's dress of it, else its name and the words that open it
  const depRowsOf = (rows: readonly FactRow[]) => rows.map(rowText).map((n): { _muted?: boolean; name: string; compatibility: string; rangeStatus: string; required: string } => { const d = depOf.get(n); return d ? { name: d.name, compatibility: d.compatibility ?? '', rangeStatus: d.rangeStatus ?? '', required: d.required ? 'required' : 'optional' } : { name: n, compatibility: 'open it for its range', rangeStatus: '', required: '' }; });
  const metaOf = $derived(new Map(m.metadata.map((x) => [x.key, x] as const)));
  const sectionOf = $derived(new Map(m.completeness));
  const mk = $derived(pageParam('mkp', Infinity, p)), me = $derived(pageParam('mep', Infinity, p));
  // the matrix pages the served keys and environments (contract.keys, contract.environments), 20 keys by 10 environments:
  // its bounds and its totals are those two answers, never the revision read's own lists
  const KP = $derived(fact('contract.keys', { ...o, offset: (mk - 1) * 20, rows: 20 })), EP = $derived(fact('contract.environments', { ...o, offset: (me - 1) * 10, rows: 10 }));
  const keyOf = $derived(new Map<string, (typeof m.keys)[number]>(m.keys.map((k) => [`${k.block}.${k.key}`, k] as const)));
  const P = $derived(m.prov);
  const fpv = $derived(p.get('fpv') || '');
  const srcFile = $derived(m.code.files.find((f) => f.kind === 'contract'));
  const lines = $derived((srcFile?.text ?? '').replace(/\n$/, '').split('\n'));
  const slp = $derived(pageParam('slp', Infinity, p)), SL = 120;
  // retire, deprecate and remove live on the service page alone (one path per action, cold test 5 f)
  // R13-28 (RC94): a service's one version-diff view is its Changes tab (kit/doors compareHref); an old contract?compare= address
  // opens it on the same pair, so no second diff of the same two revisions is drawn here
  $effect(() => { const c = p.get('compare') ?? '', [a, b] = c.split('..'); if (a && b) location.replace(compareHref(m.name, a, b)); });
</script>

<Crumb parts={[[m.name, detailHref('svc', m.name)], [`contract ${m.version}`]]} />
<PageHeader title={m.name} asOf={m.meta.asOf} code={m.code} owner={m.team || undefined}>
  {#snippet heading()}{' '}<span class="ver2">{m.version}</span>{/snippet}
  <!-- a compare Pacto could not make states no revision's validity or signature (U06, RC06): neither side of it was read -->
  {#snippet status()}{#if m.current}<span class="tag">current</span>{:else if held}<span class="tag err" title={held.reason}>breaking, nothing runs it</span>{:else}<span class="tag dash">earlier revision</span>{/if}<span class="tag"><Sw status={sigTone} word="signature {m.prov.sig?.status ?? 'unknown'}" /></span>{/snippet}
  {#snippet mid()}<a class="tag" href="#c-validation"><Sw status={m.valid ? 'ok' : 'err'} word={m.valid ? 'valid' : 'invalid'} /></a>{/snippet}
  {#snippet more()}{#if m.current}<!-- R17-12 (RC101): the owner editor has one home, the service page's More; the contract page links there --><a class="ovm-i" role="menuitem" href="#/services/{encodeURIComponent(m.name)}" data-owner-home>{W.changeOwner} on the service page</a>{/if}{/snippet}
</PageHeader>
<Strip4 name={m.name} status={m.status} />
{#if m.digest || m.prov.sig?.signer || m.pactoVersion}<Fold title="Details" summary={m.prov.sig?.signer ? `signed by ${actorWord(m.prov.sig.signer)}` : m.digest ? 'digest' : 'contract format'}><dl class="kvg">{#if m.pactoVersion}<dt>contract format</dt><dd>Pacto {m.pactoVersion}</dd>{/if}{#if m.digest}<dt>digest</dt><dd><Copyable full={m.digest} /></dd>{/if}{#if m.prov.sig?.signer}<dt>signer</dt><dd><Copyable full={m.prov.sig.signer} /></dd>{/if}</dl></Fold>{/if}
{#if !m.valid && errs.length}<div class="banner err"><Sw status="err" word="invalid" /> <FactFig f={C('errors')} />. <a href="{withQ(pathOf(), { vfp: '' })}#c-validation">First finding: {errs[0].message}</a></div>{/if}
<Fig question="What does {m.name} {m.version} offer, and what does it need?" {answer}>
  <Focus {spec} />
  {#snippet aside()}<FactList k="contract.sections" at={o} per={24} page="csp" label="the sections of the contract" cls="rlist">{#snippet row(k_)}{@const k = rowText(k_)}{@const s = sectionOf.get(k) ?? 'unknown'}<li><span class="g g-{toneOf('completeness.section', s)}" data-drill={is('completeness.section', s, 'gap') && k === firstGap ? `gap:${m.name}` : undefined}>{glyphOf(toneOf('completeness.section', s))}</span><a href="#{SEC[k] ?? 'c-fields'}">{secName(k)}</a> <span class="more">{s}</span></li>{/snippet}</FactList><p class="more">Each section above says whether the contract declares it. Completeness counts what the contract declares; whether readiness passes is part of Contract valid above.</p>{/snippet}
</Fig>
{#if m.svc && rev}<Fig cls="fig-fleet" question="What is around {m.name} {m.version}?" answer="The services that call it and the ones it calls, with this revision at the centre."><FleetMap svc={m.svc} revision={rev} scope={scopeQuery()} /></Fig>{/if}
{#if m.hread}<HistorySection name={m.name} read={m.hread} curVer={m.version} focus={m.current ? [] : [m.version]} />{/if}
<div class="folds">
  <Fold id="c-ifaces" title="Interfaces and operations" summary="its interfaces and their operations" open={anyQ('opi', 'opq', 'opm', 'opp')}>
    <div class="cards">{#each m.ifaces as i (i.name)}<div class="dcard"><h3><a href={withQ(pathOf(), { opi: opi === i.name ? '' : i.name, opp: '' })}>{i.name}</a> <Pmk prov="declared" /></h3><dl class="kvg"><dt>type</dt><dd>{i.type}</dd><dt>ref</dt><dd><Copyable full={i.ref} /></dd><dt>visibility</dt><dd>{i.visibility}</dd><dt>operations</dt><dd>{#if i.ops == null}<span class="g g-unknown">?</span> document unreadable{:else}{fmt(i.ops)}{/if}</dd></dl></div>{/each}</div>
    <div class="bar"><Filt key="opq" ph="Search the operations" /><Fsegs key="opm" opts={[['GET', 'GET'], ['POST', 'POST'], ['PUT', 'PUT'], ['DELETE', 'DELETE'], ['mutating', '✎ mutating']]} />{#if opi}<a class="fchip" href={withQ(pathOf(), { opi: '' })}>{opi} ×</a>{/if}</div>
    <PagedList items={opsF} key="opp" per={40} label="operations">{#snippet row(o)}<li><span class="k" title={o.path}><span class="mth">{o.method}</span> {o.path}</span><span title={o.summary}>{o.summary}</span><span>{o.mutating ? '✎ mutating' : 'read only'}</span><span class="more" title={o.iface}>{o.iface}</span></li>{/snippet}</PagedList>
    {#if OPS.state === 'known' && factMore(OPS, m.operations.length)}<p class="more">{fmt(factMore(OPS, m.operations.length))} more operations are not in this answer: <span class="mono">pacto fleet get revision:{m.name}@{m.version}</span> lists them all.</p>{/if}
  </Fold>
  <Fold id="c-deps" title="Dependencies" summary="what it depends on and whether each range fits{m.hiddenDeps ? `, some hidden` : ''}" open={anyQ('dpf', 'dpfp', 'dep')}>
    <Fsegs key="dpf" opts={[['in-range', '✓ in range', n('dependenciesInRange')], ['out-of-range', '✕ out of range', n('dependenciesOutOfRange')], ['unknown', '? unknown', n('dependenciesRangeUnknown')], ['unresolved', '✕ unresolved', n('dependenciesUnresolved')], ['optional', 'optional', n('dependenciesOptional')]]} />
    {#if m.hiddenDeps}<p class="more">{m.hiddenDeps} more dependencies are hidden by your permissions.</p>{/if}
    <FactList k={depKey} at={o} per={12} page="dpfp" label="dependencies" cls="plist">{#snippet row(dn_)}{@const dn = rowText(dn_)}{@const d = depOf.get(dn)}{#if !d}<li class="dep" data-dep={dn}><span class="k"><a href={detailHref('svc', dn)}>{dn}</a></span><span class="sub">open it for its range and whether it is required</span></li>{:else}<li class="dep {d.name === p.get('dep') ? 'hl' : ''}" data-dep={d.name} aria-current={d.name === p.get('dep') ? 'true' : undefined}><span class="k"><a href={detailHref(d.ext ? 'ext' : 'svc', d.name)} data-ent="{d.ext ? 'ext' : 'svc'}:{d.name}">{d.name}</a> <Pmk prov={d.recon === 'observed' ? 'observed' : 'declared'} tip={d.recon === 'observed' ? 'Observed, not declared' : d.recon === 'both' ? 'Declared and observed' : 'Declared, not observed'} /></span><span>{d.compatibility ? `accepts ${d.compatibility}` : ''}</span><span><Sw status={d.rangeStatus} word={d.rangeStatus.replace(/-/g, ' ')} /></span><span>{d.required ? 'required' : 'optional'}</span><span class="sub">{#if d.claim?.identity}identity <Copyable full={d.claim.identity} shown={d.claim.identity.length > 40 ? d.claim.identity.slice(0, 38) + '…' : d.claim.identity} />{' · '}{/if}<a href={withQ(pathOf(), { dep: d.name })}>Details</a></span></li>{/if}{/snippet}{#snippet none()}<Calm>No dependency matches this filter.</Calm>{/snippet}</FactList>
  </Fold>
  <Fold id="c-config" title="Configuration and policies" summary="its configurations, keys, secrets and policies" open={anyQ('cfp', 'cfq', 'cff')}>
    <div class="cards">{#each m.configs as c (c.name)}<div class="dcard"><h3>{c.name} <Pmk prov="declared" /></h3><dl class="kvg"><dt>required</dt><dd>{c.required ? 'required' : 'optional'}</dd>{#if c.schema}<dt>schema</dt><dd><Copyable full={c.schema} /></dd>{/if}{#if c.ref}<dt>ref</dt><dd><Copyable full={c.ref} /></dd>{/if}</dl></div>{/each}</div>
    {#if m.props.length}<div class="bar"><Fsegs key="cff" opts={[['required', 'required', n('propsRequired')], ['secret', '🔒 secret refs', n('propsSecret')]]} /></div>
    <FactList k={cff === 'required' ? 'contract.propsRequired' : cff === 'secret' ? 'contract.propsSecret' : 'contract.props'} at={o} per={50} page="cfp" label="configuration keys" cls="plist">{#snippet row(kn_)}{@const kn = rowText(kn_)}{@const k = propOf.get(kn)}{#if !k}<li><span class="k"><Copyable full={kn} /></span></li>{:else}<li><span class="k"><Copyable full={k.key} shown={k.key.length > 48 ? k.key.slice(0, 46) + '…' : k.key} /></span><span>{k.type || 'untyped'}{k.def ? ` · default ${k.def}` : ''}</span><span>{k.required ? 'required' : 'optional'}</span><span class="more">{k.block}</span>{#if k.secretRef || k.description}<span class="sub">{#if k.secretRef}🔒 secret ref (metadata only) <Copyable full={k.secretRef} shown={k.secretRef.length > 50 ? k.secretRef.slice(0, 48) + '…' : k.secretRef} />{/if}{k.description ? ' ' + k.description : ''}</span>{/if}</li>{/if}{/snippet}</FactList>{/if}
    {#if !m.configs.length && !m.policies.length}<p class="more">The contract declares no configuration and no policy.</p>{/if}
    {#if m.policies.length}<h3 class="h4">Policies <span class="more"><FactFig f={PF} bare /></span></h3><FactList k="contract.policies" at={o} page="cpp" label="the policies of the contract">{#snippet row(r_)}{@const r = rowText(r_)}{@const x = m.policies.find((y) => y.name === r)}<li><span class="t1">{r} <Pmk prov="declared" /></span><span class="r">{#if x}{#if x.ref}<Copyable full={x.ref} />{/if}{:else}<span class="more">open the contract file for its reference</span>{/if}</span></li>{/snippet}</FactList>{/if}
  </Fold>
  <Fold id="c-envs" title="Environments and values" summary="its environments and the values each sets" open={anyQ('envp', 'envf', 'mkp', 'mep')}>
    <Fsegs key="envf" opts={[['persistent', 'persistent', n('environmentsPersistent')], ['temporary', 'temporary', n('environmentsTemporary')], ['expired', '▲ expired', n('environmentsExpired')]]} />
    <FactList k={envf === 'persistent' ? 'contract.environmentsPersistent' : envf === 'temporary' ? 'contract.environmentsTemporary' : envf === 'expired' ? 'contract.environmentsExpired' : 'contract.environments'} at={o} per={20} page="envp" label="environments" cls="plist">{#snippet row(en_)}{@const en = rowText(en_)}{@const e = envOf.get(en)}{#if !e}<li><span class="k" title={en}><a href={withQ(pathOf(), { env: en })}>{en}</a></span><span class="sub">open it for its values file, lifetime and owner</span></li>{:else}<li><span class="k" title={e.name}><a href={withQ(pathOf(), { env: e.name })}>{e.name}</a></span><span>{#if e.file}<Copyable full={e.file} />{:else}no values file{/if}</span><span>{e.lifetime}{#if e.expires}{' · '}{#if e.expired}<span class="g g-warn">▲</span> expired {:else}expires {/if}{e.expires}{/if}{#if e.expired}{' '}<AgentPrompt spec={promptOf(envSpec({ name: m.name, team: m.team }, e))} />{/if}</span><span><Sw status={envCheck(e.status, e.findings).tone} word={envCheck(e.status, e.findings).word} /></span><span class="sub">owner {#if e.owner.team}<a href={detailHref('team', e.owner.team)}>{e.owner.team}</a>{:else}none{/if}{e.owner.dri ? ` · dri ${e.owner.dri}` : ''}</span></li>{/if}{/snippet}{#snippet none()}<Calm>No environment matches this filter.</Calm>{/snippet}</FactList>
    <h3 class="h4">Values by key and environment</h3>
    <!-- R15-fields: the matrix is drawn from the served keys and environments once both are known; until then it says so -->
    {#if KP.state === 'known' && EP.state === 'known'}{@const ens = EP.rows.map(rowText)}{@const krs = KP.rows.map(rowText)}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scroll region takes focus so the keyboard can scroll it) -->
    <div class="mtx" tabindex="0" role="region" aria-label="Values by key and environment"><table><thead><tr><th>key</th>{#each ens as en (en)}<th title={en}>{clip(en, 18)}</th>{/each}</tr></thead><tbody>{#each krs as kr (kr)}{@const k = keyOf.get(kr)}<tr><th title={k?.key ?? kr}>{clip(k?.key ?? kr, 30)}</th>{#each ens as en (en)}{@const e = envOf.get(en)}{@const set = !!k && !!e && e.sets.includes(`${k.block}/${k.key}`)}<td title={!k || !e ? 'open the environment for its values' : k.secretRef ? 'secret ref: the value is never shown' : !e.file ? 'no values file: default' : set ? 'set by ' + e.file : 'default'}>{#if !k || !e}<span class="more">?</span>{:else if k.secretRef}🔒 ref{:else if set}F set{:else}<span class="more">default</span>{/if}</td>{/each}</tr>{/each}</tbody></table></div>
    <div class="pager"><span>keys {(mk - 1) * 20 + (krs.length ? 1 : 0)}–{(mk - 1) * 20 + krs.length} of <FactFig f={KP} /> · environments {(me - 1) * 10 + (ens.length ? 1 : 0)}–{(me - 1) * 10 + ens.length} of <FactFig f={EP} /></span><span class="sp"><a class="btn" href={withQ(pathOf(), { mkp: Math.max(1, mk - 1) })}>‹ keys</a><a class="btn" href={withQ(pathOf(), { mkp: Math.min(Math.max(1, Math.ceil(KP.total / 20)), mk + 1) })}>keys ›</a><a class="btn" href={withQ(pathOf(), { mep: Math.max(1, me - 1) })}>‹ environments</a><a class="btn" href={withQ(pathOf(), { mep: Math.min(Math.max(1, Math.ceil(EP.total / 10)), me + 1) })}>environments ›</a></span></div>
    {:else}<p class="more" data-c-matrix-unknown>{KP.state === 'loading' || EP.state === 'loading' ? 'Reading the values by key and environment…' : 'Pacto cannot tell the values by key and environment yet.'}</p>{/if}
    <p class="more">F: value set by the environment's file · default: the schema default · 🔒 ref: a secret reference; its value is never read or shown.</p>
  </Fold>
  <Fold id="c-readiness" title="Readiness" summary={m.readiness ? `score ${m.readiness.score} of min ${m.readiness.minScore} · ${m.readiness.score >= m.readiness.minScore ? 'passing' : 'below minimum'}` : 'not declared'}>
    {#if m.readiness}{@const R = m.readiness}<div class="rbar"><div class="meter" role="img" aria-label="Score {R.score} against minimum {R.minScore}"><i class={R.score >= R.minScore ? '' : 'low'} style="inline-size:{R.score}%"></i><b style="left:{R.minScore}%" data-l="min {R.minScore}"></b></div><span><Sw status={R.score >= R.minScore ? 'ok' : 'err'} word={R.score >= R.minScore ? 'passing' : 'below minimum'} /> score <b>{R.score}</b> of 100 · min {R.minScore} · {#if R.expired}<span class="g g-warn">▲</span> expired {R.expires}{:else}expires {R.expires}{/if}</span>{#if R.score < R.minScore || R.expired}<AgentPrompt spec={promptOf(readinessSpec({ name: m.name, team: m.team }, R))} />{/if}</div>
    <!-- R17-09 (RC21): each claim of the assessment, so a next step about one check (?focus=runbook) lands on it -->
    {#if R.checks.length}<ul class="rows" aria-label="Readiness claims">{#each R.checks as c (c.id)}<li id="c-rd-{c.id}" tabindex="-1" data-rd-check={c.id} aria-current={rdFocus === c.id ? 'true' : undefined}><span class="t1">{c.id}</span><span class="more">{c.description}</span><span class="r"><Sw status={toneOf('readiness.claim', c.status)} word={wordOf('readiness.claim', c.status)} /></span>{#if c.evidence}<span class="s mono">{c.evidence}</span>{/if}</li>{/each}</ul>{/if}
    {:else}<p><Sw status="warn" word="not declared" /> <a href={withQ(pathOf(), { drill: 'gap:' + m.name })}>See what it blocks</a> <AgentPrompt spec={promptOf(readinessSpec({ name: m.name, team: m.team }, null))} /></p>{/if}
  </Fold>
  <Fold id="c-runtime" title="Workload, state and capabilities" summary="{m.workload || 'no workload'} declared · {m.observed.join(', ') || 'no target'} observed · state {m.state?.type ?? 'not declared'}">
    <dl class="kvg"><dt>workload <Pmk prov="declared" /></dt><dd>{m.workload || 'not declared'} <span class="more">declared</span> · {m.observed.join(', ') || 'no target reports it'} <span class="more">observed</span></dd>
    <dt>state <Pmk prov="declared" /></dt><dd>{persistenceSaid(m.state)}</dd></dl>
    <h3 class="h4">Capabilities</h3>{#if m.capabilities.length}<ul class="rows">{#each m.capabilities as c, i (i)}<li><span class="t1">{c.type}{c.ref ? ' ' + c.ref : ''}</span><span class="more">{c.binding ? `binding ${c.binding}` : c.producer ? 'checked by ' + c.producer : 'no producer reports it'}</span><span class="r"><Sw status={toneOf('capability.check', c.check)} word={wordOf('capability.check', c.check)} /></span></li>{/each}</ul>{:else}<p class="more">The contract declares no capability.</p>{/if}
  </Fold>
  <Fold id="c-prov" title="Provenance, signature and SBOM" summary="{P.sig?.status ?? 'unknown'} · {P.referrers ? factSaid(RF) : 'attached records unavailable'} · {P.sbom ? `SBOM ${fmt(P.sbom.packages)} packages` : 'no SBOM'}">
    <div class="flow"><Station name="signature" sub="{P.sig?.status ?? 'unknown'}{P.sig?.source ? ' · source ' + P.sig.source : ''}" state={signatureTone(P.sig?.status)} /><span class="arrow"></span><Station name="owner right" sub={P.ownerRight ? (P.ownerRight.allowed ? 'the signer may publish for this owner' : P.ownerRight.message || 'signer lacks the owner right') : 'not checked'} state={P.ownerRight ? (P.ownerRight.allowed ? 'ok' : 'err') : 'unknown'} /></div>
    <!-- the digest and the signer are copied from Details (one Copy per value on the page) -->
    <dl class="kvg">{#if m.digest}<dt>digest</dt><dd><span class="mono" title={m.digest}>{short(m.digest)}</span> <span class="more">copy it under Details</span></dd>{/if}<dt>status</dt><dd><Sw status={P.sig?.status ?? 'unknown'} /></dd>{#if P.sig?.signer}<dt>signer</dt><dd>{#if P.sig.signer === m.prov.sig?.signer}<span class="mono">{actorWord(P.sig.signer)}</span>{:else}<Copyable full={P.sig.signer} />{/if}</dd>{/if}{#if P.sig?.issuer}<dt>issuer</dt><dd><Copyable full={P.sig.issuer} /></dd>{/if}{#if P.sig?.signerRepository}<dt>repository</dt><dd>{P.sig.signerRepository}</dd>{/if}{#if P.sig?.signerCommit}<dt>commit</dt><dd><Copyable full={P.sig.signerCommit} shown={P.sig.signerCommit.slice(0, 12)} /></dd>{/if}{#if P.sig?.expectedSigner}<dt>expected signer</dt><dd><Sw status="err" word="mismatch" /> <Copyable full={P.sig.expectedSigner} /></dd>{/if}{#if P.sig?.reason}<dt>reason</dt><dd>{P.sig.reason}</dd>{/if}{#if m.publish}<dt>publish.bundle</dt><dd><Copyable full={m.publish.bundle} /></dd>{#if m.publish.deploy}<dt>publish.deploy</dt><dd><Copyable full={m.publish.deploy} /></dd>{/if}{/if}<dt>read from</dt><dd>{P.source || 'unknown'}{P.checkedAt ? ' · checked ' + asOfText(P.checkedAt) : ''}</dd></dl>
    <h3 class="h4">Attached records</h3>{#if P.referrers}<FactList k="registry.referrers" at={{ object: m.digest }} page="crp" label="the referrers of this revision">{#snippet row(r_)}{@const r = rowText(r_)}{@const x = keyedRow(r)}<li><span class="t1">{kindWord(x.key)}</span><span class="more mono">{x.key}</span><span class="r"><Copyable full={x.rest} /></span></li>{/snippet}{#snippet none()}<Calm>Nothing is attached to this revision: no signature, scan or approval is attached.</Calm>{/snippet}</FactList>{:else}<p><Sw status="unknown" word="attached records unavailable" /> <span class="more">{P.referrersWhy}</span></p>{/if}
    <h3 class="h4">SBOM</h3>{#if P.sbom}<p class="more">{P.sbom.format} · licences: {(P.sbom.licenses ?? []).slice(0, 3).map((l) => l.id).join(', ') || 'none named'}{P.sbom.licenses?.[3] ? ' and more' : ''}</p>{/if}
    <p class="more">{P.sbom ? '' : 'The bundle carries no SBOM Pacto can read. '}<a href={withQ(detailHref('svc', m.name), { sec: 'open' })}>Packages, licences and vulnerabilities: the service's Security section</a></p>
  </Fold>
  <Fold id="c-breaks" title="Announced breaks" summary={String(m.breaks.length)}>
    {#if m.breaks.length}<PagedList items={m.breaks} key="bkp" per={20} label="announced breaks">{#snippet row(b)}<li><span class="k" title={b.reason}>{b.reason}</span><span><a href={detailHref('svc', b.consumer)}>{b.consumer}</a></span><span>{b.expires ? 'expires ' + b.expires : 'no expiry'}</span><span></span></li>{/snippet}</PagedList>{:else}<Calm>This contract announces no break.</Calm>{/if}
    {#if m.breaksHidden}<p class="more">{m.breaksHidden} more breaks are hidden by your permissions.</p>{/if}
  </Fold>
  <Fold id="c-acc" title="Accepted ranges and breaks" summary="{factSaid(C('accepted'))} · {((f) => (f.state === 'loading' ? factSaid(f) : f.state !== 'known' ? 'breaks unknown' : factSaid(f)))(C('acceptedBreaks'))}" open={anyQ('acp')}>
    <FactList k="contract.accepted" at={o} per={20} page="acp" label="acceptance records">{#snippet row(f_)}{@const f = rowText(f_)}{@const a = m.accepted.find((x) => x.field === f)}<li><span class="k" title={f}>{f}</span>{#if a}<span><Pmk prov="accepted" tip="Accepted by {a.signer}" worded={false} />{a.signer}</span><span><Sw status={acceptanceTone(a.state)} word={a.state} /></span>{:else}<span class="more" style="grid-column:span 2">open the revision for who accepted it</span>{/if}<span></span></li>{/snippet}{#snippet none()}<p class="more">Nobody accepted an inferred field into this revision.</p>{/snippet}</FactList>
    {#if m.acceptedBreaks?.length}<h3 class="h4">Accepted breaks</h3><FactList k="contract.acceptedBreaks" at={o} page="abp" label="accepted breaks">{#snippet row(r_)}{@const r = rowText(r_)}{@const ab = breakOfRow(r)}{@const b = m.acceptedBreaks?.find((x) => ab.version === x.version && ab.who.endsWith(x.provider))}<li><span class="t1">{b ? `${b.provider} ${b.version}` : r}</span>{#if b}<span class="r" title={b.reason}><Sw status={acceptanceTone(b.state, true)} word={b.state} /> by {b.signer}</span>{:else}<span class="r more">open the revision for who accepted it</span>{/if}</li>{/snippet}</FactList>{/if}
    {#if !m.acceptedBreaks}<p class="more">No source read the acceptance records attached to this revision, so its accepted breaks are unknown.</p>{:else if m.acceptedWhy}<p class="more">{m.acceptedWhy}</p>{/if}
    {#if m.acceptedBreaksHidden}<p class="more">{m.acceptedBreaksHidden} more accepted breaks are hidden by your permissions.</p>{/if}
  </Fold>
  <Fold id="c-validation" title="Validation and checks" summary={m.valid ? 'valid' : 'invalid'} open={anyQ('vfp') || !m.valid}>
    <div class="flow">{#each m.stages as s, i (s.name)}{#if i}<span class="arrow"></span>{/if}<Station name={s.name} sub={checkStage(s.status).word} state={checkStage(s.status).tone} />{/each}</div>
    <h3 class="h4">Custom checks</h3>{#if m.checks.length}<ul class="rows">{#each m.checks as c (c.name)}<li><span class="t1">{c.name}</span><span class="r"><Copyable full={c.file} /></span></li>{/each}</ul>{:else}<p class="more">The contract declares no custom check.</p>{/if}
    <h3 class="h4">Findings <span class="more"><FactFig f={VF} bare /></span></h3><FactList k="contract.findings" at={o} per={10} page="vfp" label="findings">{#snippet row(r, k)}{@const c = checkedRow(r)}{@const f = m.findings.find((y) => y.severity === c.severity && y.code === c.code && y.message === c.message)}<li id="vf-{k}"><span class="k"><Sw status={c.severity} word={c.severity} /> {human(c.code)}</span><span>{f ? f.path : 'field not listed here'}</span><span></span><span></span><span class="sub">{c.message}</span></li>{/snippet}{#snippet none()}<Calm>Validation found nothing to fix.</Calm>{/snippet}</FactList>
  </Fold>
  <Fold id="c-fields" title="Field provenance" summary={m.fields ? `${factSaid(C('fields'))} · ${PROVS.map((k) => `${N(PROV_KEY[k])} ${k}`).join(' · ')}` : 'unknown for this revision'} open={anyQ('fpv', 'fdp')}>
    {#if m.fields}<Fsegs key="fpv" opts={PROVS.map((k): [string, string, number | undefined] => [k, k, n(PROV_KEY[k])])} />{#if m.fieldsHidden}<p class="more">{m.fieldsHidden} fields are hidden by your permissions.</p>{/if}
      <FactList k={fpv ? `contract.${PROV_KEY[fpv as keyof typeof PROV_KEY]}` : 'contract.fields'} at={o} per={50} page="fdp" label="fields">{#snippet row(path_)}{@const path = rowText(path_)}{@const f = m.fields?.find((x) => x.path === path)}<li><span class="k" title={path}>{path}</span>{#if f}<span><Pmk prov={f.prov} />{f.prov}</span><span title={actorWord(f.by ?? "")}>{actorWord(f.by ?? '')}</span><span>{f.asOf ? asOfText(f.asOf) : 'as of unknown'}</span>{:else}<span class="more" style="grid-column:span 3">open the revision for where this field comes from</span>{/if}</li>{/snippet}</FactList>
    {:else}<p class="more">Pacto reports where each field comes from for a service's current revision only.</p>{/if}
  </Fold>
  <Fold id="c-meta" title="Metadata and extensions" summary="its metadata keys and extensions" open={anyQ('mdp')}>
    <FactList k="contract.metadata" at={o} per={50} page="mdp" label="metadata keys" cls="plist">{#snippet row(mk_)}{@const mk = rowText(mk_)}{@const x = metaOf.get(mk)}<li><span class="k" title={mk}>{mk}</span><span style="grid-column:span 3">{#if x}<Copyable full={x.value || '""'} shown={(x.value || '""').length > 64 ? x.value.slice(0, 62) + '…' : x.value || '""'} />{:else}<span class="more">open the contract file for its value</span>{/if}</span></li>{/snippet}{#snippet none()}<p class="more">The contract declares no metadata.</p>{/snippet}</FactList>
  </Fold>
  <Fold id="c-lim" title="What Pacto cannot see" summary={factSaid(C('limitations'))}>
    <FactList k="contract.limitations" at={o} page="clp" label="what Pacto cannot see of this revision">{#snippet row(r_)}{@const r = rowText(r_)}{@const c = keyedRow(r)}<li data-code={c.key}><span class="t1">{words(c.key)}</span><span class="s">{c.rest}</span></li>{/snippet}{#snippet none()}<p class="more">Pacto reports no limitation for this revision.</p>{/snippet}</FactList>
  </Fold>
  <Fold id="c-src" title="Source" summary={srcFile?.name ?? 'pacto.yaml'} open={anyQ('slp')}>
    <pre class="code srcv">{#each lines.slice((slp - 1) * SL, slp * SL) as l, i (i)}{#if i}{'\n'}{/if}<span class="ln">{(slp - 1) * SL + i + 1}</span>{l}{/each}</pre><Pager k="slp" n={lines.length} per={SL} p={slp} label="lines" /><p class="more">The {srcFile?.name ?? 'pacto.yaml'} of this revision, read from the bundle.</p>
  </Fold>
</div>
{#if dsel}{@const c = dsel.claim}<Drawer title="Dependency {dsel.name}" closeHref={dclose}>{#snippet foot()}<a class="btn" href={dclose}>Close</a>{/snippet}
  <dl class="kvg"><dt>ref</dt><dd><Copyable full={c?.requestedRef || dsel.name} /></dd><dt>required</dt><dd>{dsel.required ? 'required' : 'optional'}</dd><dt>compatibility</dt><dd>{dsel.compatibility || '—'} <Sw status={dsel.rangeStatus} word={dsel.rangeStatus.replace(/-/g, ' ')} /></dd>{#if c?.identity}<dt>identity</dt><dd><Copyable full={c.identity} /></dd>{/if}{#if c?.lockedDigest}<dt>pacto.lock</dt><dd>{c.lockedVersion ?? ''} <Copyable full={c.lockedDigest} /></dd>{/if}<dt>reconciliation</dt><dd>{dsel.recon}</dd></dl>
  <h3 class="h4">Behavioural requirements against the provider's guarantees</h3>{#if c?.requires?.length}<ul class="rows">{#each c.requires as rq, i (i)}{#each Object.entries(rq).filter(([k]) => k !== 'interface') as [k, v] (k)}{@const miss = (c.unmet ?? []).find((u) => u.interface === rq.interface && u.guarantee === k)}<li><span class="t1">{rq.interface} · {k}</span><span class="r"><Sw status={miss ? 'err' : c.guaranteeStatus === 'unknown' ? 'unknown' : 'ok'} word={miss ? `requires ${v}, provider guarantees ${miss.offered || 'nothing'}` : `requires ${v}`} /></span></li>{/each}{/each}</ul>{:else}<p class="more">This dependency declares no requirements.</p>{/if}
  {#if !dsel.unresolved}<p><a class="btn" href={detailHref(dsel.ext ? 'ext' : 'svc', dsel.name)}>Open {dsel.name}</a></p>{/if}
</Drawer>{/if}
<Tv id="contract"><Table cols={[{ l: 'Interface', w: '30%', v: (i) => i.name }, { l: 'Type', w: '20%', v: (i) => i.type }, { l: 'Visibility', w: '20%', v: (i) => i.visibility }, { l: 'Operations', w: '30%', num: true, v: (i) => (i.ops == null ? 'unknown' : i.ops) }]} rows={m.ifaces} label="Interfaces" page={pageParam('page', Infinity, p)} /><FactList k="contract.dependencies" at={o} per={50} page="dpage" label="the dependencies of the contract" tag="div">{#snippet list(rows)}<Table cols={[{ l: 'Dependency', w: '30%', v: (d) => d.name }, { l: 'Accepts', w: '20%', v: (d) => d.compatibility }, { l: 'Status', w: '25%', v: (d) => d.rangeStatus }, { l: 'Required', w: '25%', v: (d) => d.required }]} rows={depRowsOf(rows)} label="Dependencies" />{/snippet}</FactList></Tv>

<AuditSection {...m.aud} ref="service/{m.name}@{m.version}" />
