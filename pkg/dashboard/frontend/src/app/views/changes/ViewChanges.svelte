<script lang="ts">
  import { wordOf } from '../../data/states.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Empty from '../../kit/Empty.svelte';
  import { evidenceAbout } from '../../data/ax/events.ts';
  import { tallyOf, verdictOf, type Svc, type Rev, type Consumer, type EventKind } from '../../data/ax/reads.ts';
  import Refusal from '../../kit/Refusal.svelte';
  import { words } from '../../data/refusal.ts';
  // a server sentence names its keys in words outside Details (flow audit B6: "before asOf")
  const keyWords = (t: string) => t.replace(/\b[a-z][a-z0-9]*[A-Z][A-Za-z0-9]*\b/g, words);
  import Prose from '../../kit/Prose.svelte';
  import PortLines from './PortLines.svelte';
  // viewChanges() for a service: who a change would break, before it ships, in every cluster. Two revisions
  // (or "if it becomes unavailable") go to fleet-impact; the gate, the sankey, the verdict lanes and the consumers table
  // all read that one answer. A consumer on a cluster Pacto cannot see counts as unknown, never as compatible.
  import Crumb from '../../kit/Crumb.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Stamp from '../../kit/Stamp.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Sankey, { type SkNode, type SkFlow } from './Sankey.svelte';
  import { detailHref, plural, withQ, pathOf, classWords, asOfText, limitWords } from '../../kit/kit.ts';
  import Identifier from '../../kit/Identifier.svelte';
  import { digest } from '../../kit/human.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  import type { ProductImpact, RevisionCompare } from '../../../lib/api.ts';
  import AggDiff from './AggDiff.svelte';
  import { changesLine, changeText, isBreaking, gateOf, svcTabs } from './changes.ts';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import Act from '../../kit/Act.svelte';
  import { compareHref } from '../../kit/doors.ts';
  import { may, editDoor } from '../../kit/acting.ts';
  import { pasteContract, pastedContract, comparable, nextOf } from '../../data/shell/entity.ts';
  import { keptFold } from '../../kit/keep.ts';
  import { untrack } from 'svelte';

  // mode: compare two revisions (''), or what happens if the service (with offering, every provider of a platform offering)
  // becomes unavailable, is removed or regressed; rev is the revision a regression names (a version or an artifact digest)
  // proposal: the reference of a proposed contract no fleet source names yet, compared with what runs (pair[1] is it)
  // cmp: what changed between the pair, from the one compare component's read (R6-26): the tab leads with it
  type Props = { svc: Svc; revs: (Rev & { state?: string })[] | null; pasted?: boolean; pair: [Rev, Rev] | null; mode: EventKind | ''; rev?: string; offering?: boolean; imp: ProductImpact | null; landed: { key: string; label: string; svc?: string; href: string; at: string }[]; code: CodeSpec | null; page: number; refs?: string[]; proposal?: string; cmp?: RevisionCompare | null; miss?: { a: string; b: string } | null };
  let { svc, revs: all, pasted = false, pair, mode, rev = '', offering = false, imp, landed, code, page, refs = [], proposal = '', cmp = null, miss = null }: Props = $props();
  // the catalog refusals a blocked change gets, the ones pacto ci gives (at most 50 of refusalsTotal)
  const refusals = $derived(imp?.refusals ?? []);
  const ev = $derived(!!mode);
  const EVW: Record<EventKind, [opt: string, reach: string, gate: string]> = { unavailable: ['If it becomes unavailable', 'reach if it goes away', 'becomes unavailable'], removed: ['If it is removed', 'reach if it is removed', 'is removed'], regressed: ['If a revision regressed', 'reach if a revision regressed', 'regressed'] };
  const modes = $derived((offering ? ['unavailable', 'removed'] : ['unavailable', 'removed', 'regressed']) as EventKind[]);
  // R6-16 (RC33): the evidence about this service only; a notice that names another service's revision is that service's
  const limits = $derived(evidenceAbout(svc.key, imp?.limitations.items ?? []));
  // the publishes that landed of this service only (cold test minor 5)
  const mine = $derived(landed.filter((l) => !l.svc || l.svc === svc.name || l.svc === svc.key));
  const evidence = $derived(imp?.regression ?? []);

  const fr = $derived(pair?.[0].v ?? ''), to = $derived(pair?.[1].v ?? '');
  const n = $derived(imp ? tallyOf(imp) : { inc: 0, unk: 0, ok: 0 });
  const total = $derived(imp?.consumers.total ?? 0);
  const items = $derived(imp?.consumers.items ?? []);
  // a lane draws eight consumers; Show all opens the rest of the lane in place, never a table
  let wide = $state<Record<string, boolean>>({});
  // what each consumer holds on a removed service: the named resources it asked for (an unnamed, unknown one names nothing)
  const named = (c: Consumer) => (c.resources ?? []).filter((x) => x.entry || x.externalRef);
  const held = $derived(mode === 'removed' ? items.filter((c) => (c.resources ?? []).some((x) => x.entry || x.externalRef)) : []);
  const clusterName = $derived(Object.fromEntries((imp?.meta.clusters ?? []).map((c) => [c.id, c.name])));
  const clusterOf = (c: Consumer) => (c.clusters?.[0] ? clusterName[c.clusters[0]] || '' : '');
  const changes = $derived(imp?.changes.items ?? []);
  const brk = $derived(changes.filter(isBreaking)), add = $derived(changes.filter((c) => !isBreaking(c)));
  const gate = $derived(gateOf(imp?.gate ?? '', n));
  // callers counted for real: the services that call it directly and those the change breaks, both counted by the server
  // over every page (pkg/impact: consumers.direct, consumers.directIncompatible); the services that only reach it through
  // them are counted apart, never added to its callers
  const callers = $derived(imp && !ev && imp.consumers.direct ? { inc: imp.consumers.directIncompatible, n: imp.consumers.direct } : null);
  // the gate's sentence in words: its counts are the Sankey's and the lanes' (one figure, one place), so it says some,
  // every or none, never a number of its own
  const some = (k: number, of: number, what: string, verb: [string, string]) => (!k ? `No ${what} ${verb[0]}` : k === of ? `Every ${what} ${verb[0]}` : `Some ${what}s ${verb[1]}`);
  // the server's reason for the verdict is quoted as it is (data-served-text); the rest is the page's own words
  const gateWhy = $derived(!imp || mode ? '' : classWords(imp.gateReason || imp.classification || ''));
  const gateLine = $derived(!imp ? '' : (mode ? `${total ? 'Its consumers lose a dependency' : 'It reaches no consumer'}` : callers ? `${some(callers.inc, callers.n, 'caller', ['is incompatible', 'are incompatible'])}${total > callers.n ? ', and more services depend on it through them' : ''}` : some(n.inc, total, 'consumer', ['is incompatible', 'are incompatible'])) + (imp.consumers.unseen ? '; consumers on a cluster Pacto cannot see right now count as unknown' : '') + '.');
  // a service's Changes tab (#600 M16 phase 7): what runs now, the next version (one not running yet), the older ones and
  // the compare; an offering's or an event's page keeps its own header
  const tabbed = $derived(!offering);
  const enc = $derived(encodeURIComponent(svc.name));
  const editD = $derived(svc.owner || svc.version ? editDoor(svc.name, may({ owner: svc.owner || '\u0000', verb: 'edit' })) : null);
  // B7: the versions a compare can name are the published rows of the one version list (data/api/changes.ts); the next
  // candidate is the one it calls next. null: Pacto cannot tell its versions (said, never read as none)
  const revs = $derived(comparable(all));
  const next = $derived(nextOf(all));
  // #706 4.1: an unpublished contract, pasted or uploaded, is compared with what runs as a published one would be
  // what was pasted stays with the page (data/api/changes.ts), so a page drawn again keeps it
  let yaml = $state(untrack(() => pastedContract(svc.name)));
  function onPaste(e: SubmitEvent) { e.preventDefault(); if (!yaml.trim()) return; pasteContract(svc.name, yaml); location.hash = withQ(pathOf(), { contract: '1', proposal: '', compare: '', event: '', rev: '', page: '' }); }
  async function onFile(e: Event) { const f = (e.currentTarget as HTMLInputElement).files?.[0]; if (f) yaml = await f.text(); }
  // the compare's two pickers start on the pair shown, else on the two newest
  // R14-35 (RC94): the pickers show the pair the page reports on: a pair Pacto could not compare stays picked (a version it
  // finds no revision for reads "not found"), so the selectors never show 1.3.0 → 2.0.0 under a message about 9.0.0 and 1.2.0
  const cf = $derived(miss?.a ?? pair?.[0].v ?? revs?.[1]?.v), ct = $derived(miss?.b ?? pair?.[1].v ?? revs?.[0]?.v);
  const picks = $derived<{ key: string; v: string; tag?: string; gone?: boolean }[] | null>(revs === null ? null : [...(miss ? [...new Set([miss.a, miss.b])].filter((x) => !revs.some((r) => r.v === x)).map((v) => ({ key: `miss:${v}`, v, tag: 'not found', gone: true })) : []), ...revs]);
  // the question the page answers first: what the next version (one not running yet) would break, or that there is none
  const isNext = $derived(!ev && !proposal && (!pair || (!!next && pair[1].key === next.key)));

  // the change's two sides (what breaks, what it adds) feed the verdicts; an event removes every interface
  const sk = $derived.by((): { mids: SkNode[]; flows: SkFlow[] } => {
    if (ev) return { mids: [{ k: 'x', label: mode === 'regressed' ? `${rev || 'a revision'} regressed` : 'every interface gone', tone: 'err' }], flows: [{ from: 'x', to: 'inc', n: n.inc }, { from: 'x', to: 'unk', n: n.unk }] };
    const mids: SkNode[] = [];
    if (brk.length) mids.push({ k: 'b', label: changesLine(brk, imp!.changes.breaking + imp!.changes.potential), tone: 'err' });
    if (add.length || !brk.length) mids.push({ k: 'a', label: add.length ? changesLine(add, imp!.changes.nonBreaking) : 'no contract change', tone: 'ok' });
    const b = brk.length ? 'b' : 'a', a = add.length || !brk.length ? 'a' : 'b';
    return { mids, flows: [{ from: b, to: 'inc', n: n.inc }, { from: b, to: 'unk', n: n.unk }, { from: a, to: 'ok', n: n.ok }] };
  });
  const lanes: [k: 'inc' | 'unk' | 'ok', l: string, t: string, g: string][] = [['inc', 'Incompatible', 'err', '✕'], ['unk', 'Unknown', 'unknown', '?'], ['ok', 'Compatible', 'ok', '✓']];

  const cols: Col<Consumer & { _muted?: boolean }>[] = [
    { l: 'Consumer', w: '45%', v: (c) => c.service.label },
    { l: 'Owner', w: '35%', v: (c) => c.owner || 'none named' },
    { l: 'Confidence', w: '20%', v: (c) => c.confidence },
  ];

  function onMode(e: Event) { location.hash = withQ(pathOf(), { event: (e.currentTarget as HTMLSelectElement).value, compare: '', rev: '', page: '' }); }
  function onRev(e: SubmitEvent) { e.preventDefault(); const v = new FormData(e.currentTarget as HTMLFormElement).get('rev'); location.hash = withQ(pathOf(), { rev: String(v ?? '').trim(), page: '' }); }
  function onPair(e: Event) {
    const box = (e.currentTarget as HTMLElement).closest('.filters')!;
    const v = (k: string) => box.querySelector<HTMLSelectElement>(`[data-chg="${k}"]`)!.value;
    location.hash = withQ(pathOf(), { compare: `${v('from')}..${v('to')}`, page: '' });
  }
</script>

{#if tabbed}<Crumb parts={[[svc.name, detailHref('svc', svc.name)], ['Changes']]} /><!-- R13-22 (RC63): the service's header keeps its owner line, its Change door (kit/doors editDoor, the one the Overview reads) and its More on this tab too --><PageHeader title={svc.name} bdi asOf={imp?.meta.asOf} {code} owner={svc.owner || undefined} tabs={svcTabs(svc.name, 'changes')}>{#snippet actions()}{#if editD}<Act action={{ owner: svc.owner || '\u0000', verb: 'request', what: `a change to ${svc.name}` }} class="btn" onclick={() => (location.hash = editD!.href)} data-href={editD.href} data-svc-change="1">{editD.label}</Act>{/if}{/snippet}{#snippet more()}{#if svc.version}<a class="ovm-i" href="#/services/{enc}/contract">View file</a>{/if}{/snippet}</PageHeader>
<!-- V07 (RC06): the versions list lives on the service's Overview, once -->
<PendingDrafts kind="service" name={svc.name} />
<h2 class="h4" id="chg-next-h">{isNext ? 'What would my next change break?' : 'Who a change would break'}</h2>
{:else}<Crumb parts={[[svc.name, `#/offerings/${encodeURIComponent(svc.name)}`], ['Changes']]} /><PageHeader title="{svc.name} · Changes" asOf={imp?.meta.asOf} purpose="Who a change would break, before it ships." {code} />{/if}
<div class="filters chg-f" data-mode={mode || 'compare'} data-from={fr}><label>Mode<select data-chg="event" onchange={onMode}>{#if !offering}<option value="">Who a new version breaks</option>{/if}{#each modes as m (m)}<option value={m} selected={mode === m}>{EVW[m][0]}</option>{/each}</select></label>{#if mode === 'regressed'}<form class="chg-rev" onsubmit={onRev}><label>Revision<input name="rev" data-chg="rev" value={rev} placeholder="sha256:… or 1.2.3" autocomplete="off" spellcheck="false"></label><button type="submit" class="btn">Ask</button></form>{/if}{#if proposal && pair}<span class="chg-prop">{fr} → {to} <span class="more">{pasted ? 'pasted' : 'proposed'}, not published</span></span>{:else if !ev && revs && picks && revs.length > 1}<label>From<select data-chg="from" onchange={onPair}>{#each picks as v (v.key)}<option value={v.v} selected={v.v === cf} disabled={v.gone}>{v.v}{v.tag ? ' · ' + v.tag : ''}</option>{/each}</select></label><label>To<select data-chg="to" onchange={onPair}>{#each picks as v (v.key)}<option value={v.v} selected={v.v === ct} disabled={v.gone}>{v.v}{v.tag ? ' · ' + v.tag : ''}</option>{/each}</select></label>{/if}{#if !ev && !proposal && revs && revs.length > 1}<button type="button" class="btn" data-chg-another title="Pick two other versions of {svc.name} to compare" onclick={() => document.querySelector<HTMLSelectElement>('[data-chg="from"]')?.focus()}>Check another pair</button>{/if}</div>
{#if tabbed && !ev && revs?.length}<details class="md chg-paste" data-chg-paste use:keptFold={{ key: 'chg-paste', open: pasted }}><summary>Paste or upload a contract</summary><form onsubmit={onPaste}><label>pacto.yaml<textarea name="contract" data-chg="contract" rows="8" bind:value={yaml} oninput={() => pasteContract(svc.name, yaml)} spellcheck="false" autocomplete="off" placeholder="pactoVersion: &quot;2.0&quot;"></textarea></label><label>Or upload<input type="file" accept=".yaml,.yml" data-chg="upload" onchange={onFile}></label><button type="submit" class="btn" disabled={!yaml.trim()}>See who it breaks</button></form></details>{/if}
<div class="landed" data-live="landed">{#if mine.length}<b>Just landed</b> {#each mine.slice(0, 3) as l (l.key)}<span class="chipl" title={l.at}><span class="g g-ok">✓</span>{l.label} · {asOfText(l.at)}</span>{/each}{:else}<span class="more">No change landed in this session yet. New changes appear here as they arrive.</span>{/if}</div>
<!-- R7-06: the compare's own question heads it, once (the section heading repeated it) -->
{#if miss}<div role="alert" class="callout warn" data-cmp-none>Pacto could not compare {miss.a} with {miss.b}: {svc.name} has no revision it can find for {revs?.some((r) => r.v === miss.a) ? miss.b : miss.a}. Pick two of its versions above{#if revs?.[1]}, or <a href={compareHref(svc.name, revs[1].v, revs[0].v)} data-cmp-newest>compare its two newest, {revs[1].v} and {revs[0].v}</a>{/if}.</div>{/if}
{#if imp}
  <Fig question="Who does {mode ? `it ${EVW[mode][1]}` : `${to} break`}, in every cluster?" fig="impact" answer="Bands run from the change to each verdict, sized by consumers. A cluster Pacto cannot see right now counts as unknown, never as compatible.">
    <!-- RC56 (audit r3 W37): what changed between the two revisions is read in the one compare view, linked here; a
         proposal no fleet source names yet has no revision to compare, so its changes are listed here, once -->
    {#snippet aside()}{#if !proposal && !ev && cmp}<p class="more" data-compare-link><a href="#chg-diff">What changed from {fr} to {to}</a></p>{:else}<details class="md"><summary>What changed</summary><pre class="code">{#each changes as c, i (i)}{#if isBreaking(c)}<span class="d">- {changeText(c)}</span>{:else}<span class="a">+ {changeText(c)}</span>{/if}{'\n'}{/each}</pre></details>{/if}{/snippet}
    <div data-live="chg"><div class="gate"><Stamp txt={gate[0]} tone={gate[1]} /><div><b>{#if gateWhy}{to}: <span data-served-text>{gateWhy}</span>.{' '}{/if}{gateLine}</b> <span class="more">{mode === 'regressed' ? 'If this revision regressed.' : ev ? (offering ? 'Every provider of the offering at once.' : 'If it goes away.') : proposal ? 'If this proposal is published.' : `If ${to} rolls out where ${fr} runs.`}{wordOf('impact.completeness', imp.meta.completeness) ? ` ${wordOf('impact.completeness', imp.meta.completeness)}` : ''}</span></div></div>
      {#if refusals.length}<div class="chg-ref" data-refusals={refusals.length}><b>Would it be stopped? Yes{proposal ? `: ${svc.name} ${to}` : ''}, because:</b>{proposal ? ' Pacto applied nothing.' : ''}<ul class="rows">{#each refusals.slice(0, 3) as x, i (i)}<li><Refusal r={{ ...x, subject: `service:${svc.name}` }} /></li>{/each}</ul>{#if (imp.refusalsTotal ?? 0) > 3}<p class="more">More refusals: the command below lists every one.</p>{/if}</div>{/if}
      <div class="vlanes">{#each lanes as [k, l, t, g] (k)}{@const a = items.filter((c) => verdictOf(c, ev) === k)}{@const cap = wide[k] ? a.length : 8}<div class="vlane vl-{t}"><span class="vh"><span class="g g-{t}">{g}</span>{l}</span><span class="chips">{#each a.slice(0, cap) as c (c.service.key)}{@const cl = clusterOf(c)}<a class="chipl" href={detailHref('svc', c.service.key)} data-ent="svc:{c.service.label}" title="{cl || 'no known target'} / {c.service.label}, owner {c.owner || 'none'}, confidence {c.confidence}{c.unseen ? ', on a cluster Pacto cannot see right now' : ''}"><span class="more">{cl || 'no target'} /</span>{' '}{c.service.label}{#if k === 'inc'}{' '}<span class="more" data-owner>· {c.owner || 'no owner'}</span>{/if}</a>{/each}{#if a.length > 8}<button type="button" class="linkb" aria-expanded={!!wide[k]} onclick={() => (wide[k] = !wide[k])}>{wide[k] ? 'Show fewer' : 'Show all'}</button>{/if}{#if n[k] > a.length}<span class="more">more this answer does not list</span>{/if}</span></div>{/each}</div>
      <Sankey left={{ label: mode ? `${svc.name} ${mode}` : `${svc.name} ${to}` }} mids={sk.mids} rights={[{ k: 'inc', label: 'incompatible', tone: 'err', glyph: '✕' }, { k: 'unk', label: 'unknown', tone: 'unknown', glyph: '?' }, { k: 'ok', label: 'compatible', tone: 'ok', glyph: '✓' }]} flows={sk.flows} /></div>
  </Fig>
  {#if cmp && pair && !ev && !proposal}<details class="sec md" id="chg-diff" data-chg-diff><summary class="h4">What changed</summary><AggDiff name={svc.name} {cmp} {page} /></details>{/if}
  {#if held.length}<section class="sec" aria-labelledby="chg-res-h"><h2 id="chg-res-h" class="h4">What they hold <span class="more">resources each consumer asked {svc.name} for</span></h2><ul class="rows">{#each held as c (c.service.key)}<li><a class="t1" href={detailHref('svc', c.service.key)}>{c.service.label}</a><span class="s">{#each named(c) as x, i (i)}{#if i}{' · '}{/if}{x.entry || x.externalRef}{x.environment ? ` in ${x.environment}` : ''}: {x.phase}{/each}{#if (c.resourcesTotal ?? 0) > named(c).length}{' · '}{(c.resourcesTotal ?? 0) - named(c).length} more Pacto cannot name{/if}</span></li>{/each}</ul></section>{/if}
  {#if mode === 'regressed'}<section class="sec" aria-labelledby="chg-ev-h"><h2 id="chg-ev-h" class="h4">Delivery evidence <span class="more">what delivery recorded against {rev}</span></h2>{#if evidence.length}<ul class="rows">{#each evidence as x, i (i)}<li><span class="t1">{x.kind === 'failed' ? 'listed as failed' : x.kind === 'rollback' ? 'rolled back' : 'failed a re-check'}{x.namespace || x.stage ? ` in ${x.namespace || ''}${x.stage ? '/' + x.stage : ''}` : ''}</span><span class="s">{x.message || x.result || ''}{x.operation ? ` · ${x.operation}` : ''}{#if x.record}{' · record '}<Identifier full={x.record} />{/if}</span></li>{/each}</ul>{:else}<p class="more">Delivery recorded nothing Pacto can cite against {rev}; Incomplete evidence says why.</p>{/if}</section>{/if}
  {#if limits.length}<section class="callout warn" role="note" aria-labelledby="chg-lim-h"><b id="chg-lim-h">Incomplete evidence</b><!-- text diet: a limitation row names what is incomplete; the server's explanation and its code open under Why -->
{#snippet lim(l: (typeof limits)[number])}<li><span class="t1">{limitWords(l.code)}</span><details class="md"><summary>Why</summary><span class="s" data-served-text><Prose s={keyWords(digest(l.message))} /></span> <code class="mono">{l.code}</code></details></li>{/snippet}<ul class="rows">{#each limits.slice(0, 2) as l, i (i)}{@render lim(l)}{/each}</ul>{#if limits.length > 2}<details class="md"><summary>More details</summary><ul class="rows">{#each limits.slice(2) as l, i (i)}{@render lim(l)}{/each}</ul></details>{/if}</section>{/if}
  {#if imp.portability}<PortLines p={imp.portability} of={!ev && !proposal && pair ? `${svc.key}|${pair[0].key}|${pair[1].key}` : ''} />{/if}
  <Tv id="consumers"><Table {cols} rows={items} {page} total={imp.consumers.matching ?? total} label="Affected consumers" /></Tv>
{:else if !miss}
  {#if mode === 'regressed'}<Empty title="Name the revision that regressed" why="Type its artifact digest (sha256:…) to read what delivery recorded against it, or its version." act={null} />{:else if revs === null}<Empty title="Pacto cannot tell the versions of {svc.name}" why="Its version list did not answer. Try again in a moment." act={null} />{:else}{#if revs.length > 1}<Empty title="No unpublished change yet" why="{svc.version || revs[0].v} is the newest version. Compare two versions above, or" act={null}>{' '}<a href={withQ(pathOf(), { event: 'unavailable', compare: '', rev: '', page: '' })} data-chg-unavail>see who depends on it if it becomes unavailable</a>.</Empty>{:else}<Empty title="{svc.name} has one revision" why="Compare needs two of its revisions, and it has one so far." act={null}><a href={withQ(pathOf(), { event: 'unavailable', compare: '', rev: '', page: '' })} data-chg-unavail>See who depends on it if it becomes unavailable</a>.</Empty>{/if}{/if}
{/if}
