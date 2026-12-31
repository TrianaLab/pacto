<script lang="ts">
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { checkedRow, keyedRow, rowText } from '../../data/factRows.ts';
  import { figAttrs } from '../../data/figures.ts';
  // viewTarget: one running workload against the revision it runs. Findings name the contract path they
  // contradict; coverage says how many checks ran, and unknown never counts as compliant.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import Fold from '../../kit/Fold.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Identifier from '../../kit/Identifier.svelte';
  import { humanText } from '../../kit/human.ts';
  import Pmk from './Pmk.svelte';
  import { detailHref, asOfText, complianceTone as TT, complianceWord } from '../../kit/kit.ts';
  import { fact, factSaid } from '../../data/fact.svelte.ts';
  import { type TargetModel } from '../../data/shell/entity.ts';
  import { words } from '../../data/refusal.ts';
  // R6-15 (RC21): each conformance finding names its concrete fix, the one rule the drill's checks read (data/fix.ts)
  import { checkStepOf, stepFirst } from '../../data/fix.ts';
  // a finding's code in words, for a label (flow audit B6: the code itself stays on data-code)
  const said = (code: string) => { const w = words(code); return w[0].toUpperCase() + w.slice(1); };
  let { m }: { m: TargetModel } = $props();
  // every count here is served (pkg/facts target.*): the findings, their kinds, the errors and warnings, the limitations
  const o = $derived({ object: m.key });
  const NF = $derived(fact('target.findings', o)), NK = $derived(fact('target.findingKinds', o)), NL = $derived(fact('target.limitations', o));
  const NE = $derived(fact('target.errors', o)), NW = $derived(fact('target.warnings', o));

  const exact = $derived(m.revisionMatch === 'exact');
  const replicas = $derived(m.runtime.find((r) => r.key === 'replicas')?.value);
  // the image's digest mismatch is the served finding count of that code on this target (RC06): unread or unknown is unknown,
  // never fine, whatever the findings the page holds
  const DM = $derived(fact('target.findingsCode', { object: `${m.key}|IMAGE_DIGEST_MISMATCH` }));
  const imageTone = $derived(DM.state === 'known' ? (DM.total ? 'err' : 'ok') : 'unknown');
  const spec = $derived({
    center: { label: m.name, sub: `${m.tkind} · ${complianceWord(m.comp)}`, tone: TT(m.comp) },
    lt: 'Declared', rt: 'Observed',
    left: m.service ? [{ label: `${m.service} ${m.version}`.trim(), sub: `revision match ${m.revisionMatch}`, tone: exact ? 'ok' : 'unknown', href: m.version ? `#/services/${encodeURIComponent(m.service)}/v/${m.version}` : detailHref('svc', m.service), edge: { label: 'declares' } }] : [],
    right: m.runtime.map((r): FocusNode => ({ label: `${r.key} ${r.value.split('@')[0].split('/').pop()}`, sub: r.value, tone: r.key === 'image' ? imageTone : 'ok', edge: { label: 'runs' } })).concat(
      // the drawing never reads all fine beside a target that is not (flow audit B4): its findings stand as one node, in the
      // worst finding's tone, that opens the list
      m.findings.length ? [{ label: factSaid(NF), sub: factSaid(NK), tone: NE.state === 'known' && NE.total ? 'err' : NW.state === 'known' && NW.total ? 'warn' : 'unknown', href: '#t-find', edge: { label: 'contradicts' } }] : []),
  });
  const answer = $derived(`${m.version ? `Revision ${m.version} ` : 'The revision '}${exact ? 'matched exactly: the running image digest is the published one' : 'matched by its contract annotation, not by digest'}. ${m.findings.length ? 'Each finding below names the contract path it contradicts.' : 'Zero findings.'}`);
</script>

<Crumb parts={m.service ? [[m.service, detailHref('svc', m.service)], [`${m.cluster} / ${m.name}`]] : [[`${m.cluster} / ${m.name}`]]} />
<PageHeader title={m.name.length > 48 ? m.name.slice(0, 46) + '…' : m.name} bdi asOf={m.meta.asOf}>{#snippet status()}<span data-ent={m.service && m.comp !== 'Compliant' ? 'svc:' + m.service : undefined}><Sw status={TT(m.comp)} word={complianceWord(m.comp)} /></span>{/snippet}{#snippet sub()}{m.tkind} in {m.cluster}/{m.ns}{/snippet}</PageHeader>
<div class="hchips"><Identifier full={m.key} shown={m.key.length > 70 ? m.key.slice(0, 68) + '…' : m.key} /></div>
{#if m.stale}<div class="banner"><Sw status="unknown" word="stale" /> Cluster {m.cluster} has not answered since {asOfText(m.evidenceAt)}; what follows is the last snapshot.</div>{/if}
{#if m.quarantined}<div class="banner err"><Sw status="err" word="quarantined" /> Pacto stopped evaluating this target after repeated contradictory evidence.</div>{/if}
<Fig fig="target" question="Does what runs match what the contract declares?" {answer}><Focus {spec} /></Fig>
<div class="folds">
  <Fold id="t-find" title="Conformance findings" summary={!m.findings.length ? 'none' : NF.state === 'loading' || NK.state === 'loading' ? 'reading…' : `${factSaid(NF)} of ${factSaid(NK)}`} open>
    <!-- RC12: the kinds and the findings are pages of the served target.findingKinds and target.findings rows (kit/FactList) -->
    <FactList k="target.findingKinds" at={o} page="tkp" label="the kinds of finding of {m.name}" tag="div" cls="chips">{#snippet row(r)}{@const c = rowText(r)}<span class="chipl" data-code={c}>{said(c)} <FactFig f={fact('target.findingsCode', { object: `${m.key}|${c}` })} bare /></span>{/snippet}</FactList>
    <FactList k="target.findings" at={o} per={10} page="tfp" label="findings">{#snippet row(r)}{@const c = checkedRow(r)}{@const f = m.findings.find((y) => y.severity === c.severity && y.code === c.code && y.message === c.message)}<li data-code={c.code} title={f ? humanText(f.path) : 'field not listed here'}><span class="k"><Sw status={c.severity} word={c.severity} /> {said(c.code)}</span><span class="visually-hidden">{c.message}</span>{#if m.service}{@const st = checkStepOf({ code: c.code, env: m.ns, ...(f ? { subject: f.subject } : {}) }, m.service)}<a style="grid-column:span 2" href={st.href} data-fix={st.flow} title={stepFirst(st.label) === st.label ? undefined : st.label}>{stepFirst(st.label)}</a>{/if}</li>{/snippet}</FactList>
  </Fold>
  {#if m.coverage}<Fold id="t-cov" title="Coverage" summary={m.coverage.evaluated === m.coverage.required ? 'every check evaluated' : 'some checks not evaluated'}><div class="meter" role="img" aria-label="{m.coverage.evaluated} of {m.coverage.required} evaluated"><i class={m.coverage.evaluated < m.coverage.required ? 'low' : ''} style="inline-size:{(m.coverage.evaluated / Math.max(1, m.coverage.required)) * 100}%"></i></div><p class="more">Some checks could not run: no source reports them. Unknown never counts as compliant.</p></Fold>{/if}
  <Fold id="t-rt" title="Observed runtime" summary="{m.tkind}{replicas != null ? ` · ${replicas} replicas` : ''}"><dl class="kvg">{#each m.runtime as r (r.key)}<dt>{r.key}{#if r.key === 'image'}{' '}<Pmk prov="observed" />{/if}</dt><dd>{#if r.key === 'image'}<Identifier full={r.value} />{:else}{r.value}{/if}</dd>{/each}<dt>observed</dt><dd>{asOfText(m.evidenceAt)}{m.source ? ` by ${m.source}` : ''}</dd></dl></Fold>
  <Fold id="t-lab" title="Workload labels"><dl class="kvg">{#each m.labels as l (l.key)}<dt title={l.key}>{l.key.length > 40 ? l.key.slice(0, 38) + '…' : l.key}</dt><dd><Identifier full={l.value} shown={l.value.length > 60 ? l.value.slice(0, 58) + '…' : l.value} /></dd>{/each}</dl></Fold>
  <Fold id="t-lim" title="What Pacto cannot see" summary={factSaid(NL)}><FactList k="target.limitations" at={o} page="tlp" label="what Pacto cannot see of {m.name}">{#snippet row(r)}{@const l = keyedRow(r)}<li data-code={l.key}><span class="t1">{said(l.key)}</span><span class="s">{l.rest}</span></li>{/snippet}</FactList></Fold>
</div>
