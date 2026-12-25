<script lang="ts">
  import { figAttrs } from '../../data/figures.ts';
  import Empty from '../../kit/Empty.svelte';
  import { fact } from '../../data/fact.svelte.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { compareToken, type HistoryRead } from '../../data/ax/reads.ts';
  // historySection(): a contract's history at any length. The strip shows the whole span and brushes a
  // window; jump, the anchor chips and the filters narrow it; the window's revisions come grouped by major and minor,
  // newest first, a run of compatible patches folded, one page at a time. Then the compare of two revisions. Everything
  // is fleet-history's answer for the address (loadHistory); A and B ride in the address too.
  import Fig from '../../kit/Fig.svelte';
  import { COMPARE_VIEW } from '../../kit/doors.ts';
  import CursorPager from '../../kit/CursorPager.svelte';
  import DrawStrip from './DrawStrip.svelte';
  import { fmt, plural, withQ, pathOf, q, G } from '../../kit/kit.ts';
  import type { HistoryWindow } from '../../../lib/api.ts';
  import { nav } from '../../ui.svelte.ts';

  let { name, read, curVer = '', focus = [] }: { name: string; read: HistoryRead; curVer?: string; focus?: string[] } = $props();
  type Step = NonNullable<NonNullable<HistoryWindow['groups']>[number]['steps']>[number];

  const full = $derived(read.full), win = $derived(read.win);
  // the address's query, read again on every change of the address (the page stays mounted under a new query)
  const p = $derived((void nav.hash, q()));
  const fb = $derived(p.get('fb') === '1'), fs = $derived(p.get('fs') || ''), hl = $derived(p.get('hl') || ''), ca = $derived(p.get('ca') || ''), cb = $derived(p.get('cb') || '');
  const base = $derived(`#/services/${encodeURIComponent(name)}/contract`);
  const day = (iso?: string) => (iso || '').slice(0, 10);
  const bins = $derived(full.bins ?? []);
  // the history's counts are served (pkg/facts history.*, over every revision of the service), never summed from its bins
  const HB = $derived(fact('history.breaking', { object: name })), HH = $derived(fact('history.held', { object: name })), HU = $derived(fact('history.unknown', { object: name }));
  const HG = (k: string, label: string) => fact(`history.${k}`, { object: `${name}@${label}` });
  const an = $derived(full.anchors ?? {});
  const running = $derived(full.running ?? []);
  // what the compare form calls a running revision: running in <environment> when a source names it, else its version
  // (running:<environment> resolves only a named environment); each word once
  const runWord = (r: { environment?: string; version?: string; key: string }) => (r.environment ? `running in ${r.environment}` : r.version || r.key);
  const runWords = $derived([...new Set(running.map(runWord))]);
  // the compare's default A: what runs, unless it is the latest (a compare of a revision with itself draws nothing), then
  // the revision before the latest in the window, else the first version
  const defA = $derived.by(() => {
    if (running[0] && running[0].version !== an.latest?.version) return runWord(running[0]);
    const vs = groups.flatMap((g) => g.steps ?? []).filter((s) => s.class !== 'held').map((s) => s.version || s.key);
    const i = vs.indexOf(an.latest?.version ?? '');
    return (i >= 0 && vs[i + 1]) || 'first version';
  });
  const groups = $derived(win.groups ?? []);
  const gx = $derived(new Set((p.get('gx') || '').split(',').filter(Boolean)));
  // until the address picks groups (gx), the groups holding the page's own revision and the compared pair start open, so
  // their steps and A/B buttons are in view; collapsing one writes gx (none when nothing stays open)
  const pin = $derived(p.has('gx') ? new Set<string>() : new Set([...focus, ...(p.get('compare') || '').split('..')].filter((v) => /^\d/.test(v)).map((v) => v.split('.').slice(0, 2).join('.'))));
  // the window answers only its own signers, not every signer of the history, so the signer picked stays a choice
  // even when the filtered window holds none of its revisions (the select keeps its value and the reader can go back)
  const signers = $derived([...new Set([...(fs ? [fs] : []), ...groups.flatMap((g) => (g.steps ?? []).flatMap((s) => s.signers ?? []))])]);
  // the jump field's suggestions on an empty focus: the window's versions, newest first, then who signed them
  const jumpTo = $derived([...new Map([...groups.flatMap((g) => g.steps ?? []).map((h) => [h.version || h.key, day(h.at) || 'undated'] as [string, string]), ...signers.map((s) => [s, 'signer'] as [string, string])]).entries()]);
  // a chip jumps to its revision: the server pages to it and the group opens; with no breaking revision outside a hold,
  // Last breaking lands on the first version
  const chips = $derived(([['Running now', running[0]?.version], ['Last breaking', (an.lastBreaking ?? an.first)?.version], ['First version', an.first?.version], ['Since my last visit', an.sinceVisit?.version]] as [string, string | undefined][]).filter(([, v]) => v));
  const tone = (s: Step) => (s.class === 'breaking' ? 'err' : s.class === 'held' ? 'warn' : s.class === 'unknown' || s.class === 'potential' ? 'unknown' : 'ok');
  const grp = (v: string) => v.split('.').slice(0, 2).join('.');
  const vHref = (v: string) => `#/services/${encodeURIComponent(name)}/v/${v}`;

  function pick(e: MouseEvent, ver: string) {
    e.preventDefault(); e.stopPropagation();
    if (!ca || (ca && cb)) location.hash = withQ(pathOf(), { ca: ver, cb: '' });
    else if (ver !== ca) location.hash = withQ(base, { compare: `${ca}..${ver}`, ca, cb: ver, hw: p.get('hw') || '', gx: p.get('gx') || '' });
  }
  function stepKey(e: KeyboardEvent) {
    if (!['ArrowRight', 'ArrowLeft'].includes(e.key)) return;
    e.preventDefault();
    const st = e.currentTarget as HTMLElement;
    const all = [...document.querySelectorAll<HTMLElement>('.vstep2')]; const nx = all[all.indexOf(st) + (e.key === 'ArrowRight' ? 1 : -1)]; if (!nx) return;
    if (e.shiftKey) { const a = ca || st.dataset.ver!; location.hash = withQ(base, { ca: a, cb: nx.dataset.ver, compare: `${a}..${nx.dataset.ver}`, hw: p.get('hw') || '', gx: p.get('gx') || '' }); } else nx.focus();
  }
  const filt = (k: string, v: string) => (location.hash = withQ(pathOf(), { [k]: v, hc: '' }));
  function dates() {
    const from = (document.querySelector('[data-hd="from"]') as HTMLInputElement).value, to = (document.querySelector('[data-hd="to"]') as HTMLInputElement).value;
    const i0 = Math.max(0, bins.findIndex((c) => day(c.end) >= from)); let i1 = bins.length - 1; while (i1 > 0 && day(bins[i1].start) > to) i1--;
    location.hash = withQ(pathOf(), { hw: `${i0}-${Math.max(i0, i1)}`, hc: '' });
  }
  function jump(e: SubmitEvent) {
    e.preventDefault();
    const s = String(new FormData(e.currentTarget as HTMLFormElement).get('j') || '').trim();
    if (s) location.hash = withQ(pathOf(), { j: s, hl: s, hw: '', hc: '', gx: grp(s) });
  }
  function compare(e: SubmitEvent) {
    e.preventDefault();
    const f = new FormData(e.currentTarget as HTMLFormElement); const A = compareToken(String(f.get('a') || '')), B = compareToken(String(f.get('b') || ''));
    if (A && B) location.hash = withQ(base, { compare: `${A}..${B}`, ca: A, cb: B, hw: p.get('hw') || '' });
  }
</script>

{#snippet step(h: Step, prev: boolean)}{@const t = tone(h)}{@const v = h.version || h.key}{@const picked = v === ca ? 'A' : v === cb ? 'B' : ''}<span class="vlink vl2-{t}" aria-hidden={!prev}>{#if prev}<span class="g g-{t}" data-drill={t === 'err' ? `held:${name}` : t === 'unknown' ? `gap:${name}` : undefined} title="{h.class}{h.reason ? ': ' + h.reason : ''}">{G[t]}</span>{/if}</span><span class="vs2 {v === curVer ? 'on' : ''} {v === hl ? 'hl' : ''} {picked ? 'pk' : ''}"><a class="vstep2" data-ver={v} href={vHref(v)} title="{v} · {day(h.at) || 'undated'} · {(h.signers ?? []).join(', ') || 'no verified signature'} · {h.digest || ''}" onclick={(e) => e.shiftKey && pick(e, v)} onkeydown={stepKey}><b>{v}</b><span class="more">{day(h.at) || 'undated'}</span></a><button type="button" class="pick" data-pick={v} aria-pressed={!!picked} aria-label="{picked || 'A/B'}: pick {v} for compare" onclick={(e) => pick(e, v)}>{picked || 'A/B'}</button></span>{/snippet}

{#snippet answer()}<b>{plural(full.revisions, 'revision')}</b> from {day(an.first?.at) || 'an undated first revision'} to {day(an.latest?.at) || 'an undated latest revision'}: {plural((full.ticks ?? []).length, 'major release')}, <FactFig f={HB} bare /> breaking (✕){HH?.total ? ' plus one breaking release waiting before production (▲)' : ''}, <FactFig f={HU} bare /> unknown (?, drawn at most once per 12 px){full.undated ? `; ${plural(full.undated, 'revision')} no source dates sit in no bar` : ''}{full.completeness === 'partial' ? `. Partial: ${full.completenessReason || 'a source did not answer'}` : ''}. Drag across the strip to zoom the steps below.{/snippet}
<Fig question="How has this contract changed over time?" {answer} long>
  <DrawStrip {name} {full} a={read.a} b={read.b} />
  <div class="hnav"><form class="hjump" data-hjump={name} onsubmit={jump}><input name="j" type="search" list="jump-{name}" placeholder="Jump to a version, digest, signer or date" aria-label="Jump to a revision"><datalist id="jump-{name}">{#each jumpTo as [v, t] (v)}<option value={v}>{t}</option>{/each}</datalist></form>{#each chips as [l, v] (l)}<a class="chipl" href={withQ(pathOf(), { j: v, hl: v, gx: grp(v!), hw: '', hc: '' })}>{l}</a>{/each}</div>
  <div class="hnav"><label class="chk"><input type="checkbox" data-hf="fb" checked={fb} onchange={(e) => filt('fb', e.currentTarget.checked ? '1' : '')}> Only breaking and unknown</label><label>Signed by <select data-hf="fs" onchange={(e) => filt('fs', e.currentTarget.value)}><option value="">anyone</option>{#each signers as s (s)}<option selected={s === fs}>{s}</option>{/each}</select></label>{#if bins.length}<label>From <input type="text" inputmode="numeric" placeholder="YYYY-MM-DD" data-hd="from" value={day(bins[read.a]?.start)} onchange={dates}></label><label>to <input type="text" inputmode="numeric" placeholder="YYYY-MM-DD" data-hd="to" value={day(bins[read.b]?.end)} onchange={dates}></label>{/if}<span class="more">{bins.length ? `Window ${day(bins[read.a]?.start)} – ${day(bins[read.b]?.end)}` : 'Undated: no source says when it read these revisions'}</span></div>
  <div class="vgroups" role="list" aria-label="Revisions grouped by major and minor">{#each groups as g (g.label)}{@const S = [...(g.steps ?? [])].reverse()}{@const brk = HG('groupBreaking', g.label)}{@const unk = HG('groupUnknown', g.label)}{@const open = gx.has(g.label) || pin.has(g.label) || groups.length <= 2}<div role="listitem" class="vg {open ? 'open' : ''}"><a class="vgh" href={withQ(pathOf(), { gx: (open ? [...gx, ...pin].filter((x) => x !== g.label) : [...gx, ...pin, g.label]).join(',') || 'none' })} aria-expanded={open}><span class="vgt">{g.label.split('.')[0]}.x › {g.label}</span><span class="more">{S[0]?.at ? `${day(S[0].at)} – ${day(S.at(-1)?.at)}` : 'undated'}</span><span class="pp">{#if brk?.total}<span class="pill e">✕ <FactFig f={brk} bare /></span>{/if}{#if unk?.total}<span class="pill w">? <FactFig f={unk} bare /></span>{/if}</span><span class="vgx">{open ? 'Collapse' : 'Expand'}</span></a>{#if open}<div class="vrow">{#each S as h, i (h.key)}{#if h.folded && h.folded >= 2}<span class="vlink vl2-ok"><span class="g g-ok">✓</span></span><a class="vfold" href={vHref(h.version || h.key)}><b>{h.folded} compatible patches</b><span class="more">{h.version} – {h.through?.version}</span></a>{:else}{@render step(h, i > 0)}{/if}{/each}</div>{/if}</div>{:else}<Empty title="No revision in this window matches" why="The window and the filters leave none of this service's revisions." act={{ label: 'Clear the filters', href: withQ(pathOf(), { hw: '', gx: '', fs: '', fb: '' }) }} />{/each}</div>
  <CursorPager k="hc" text="The groups of this page" label="groups" newer={!!p.get('hc')} older={win.nextCursor || ''} go={(c) => filt('hc', c)} />
</Fig>
{#snippet cmpAnswer()}Pick A and B with the A/B buttons, Shift+click, Shift+arrow keys or the two type-ahead fields, which also accept running in production, latest and last breaking. {#if ca}A is <b>{ca}</b>{#if cb}, B is <b>{cb}</b>{:else}; now pick B{/if}.{/if}{/snippet}
<Fig question={COMPARE_VIEW} answer={cmpAnswer} long>
  <form class="hnav hcmp" data-hcmp={name} onsubmit={compare}><datalist id="vers-{name}">{#each runWords.filter((w) => w.startsWith('running in ')) as w (w)}<option value={w}></option>{/each}<option value="first version"></option><option value="latest"></option>{#if an.lastBreaking}<option value="last breaking"></option>{/if}{#each [...new Map(groups.flatMap((g) => g.steps ?? []).map((h) => [h.version || h.key, h])).values()] as h (h.key)}<option value={h.version || h.key}>{h.class === 'held' ? 'held' : day(h.at)}</option>{/each}</datalist><label>A <input name="a" list="vers-{name}" value={ca || p.get('compare')?.split('..')[0] || defA} aria-label="Revision A: a version or running in production, latest, last breaking"></label><label>B <input name="b" list="vers-{name}" value={cb || p.get('compare')?.split('..')[1] || 'latest'} aria-label="Revision B"></label><button class="btn primary" type="submit">Compare</button>
    {#if running[0] && an.latest}<a class="chipl" href={withQ(base, { compare: `${running[0].version}..${an.latest.version}`, hw: p.get('hw') || '' })}>{running[0].environment ? `Running in ${running[0].environment}` : `Running ${running[0].version}`} vs latest</a>{/if}{#each (full.marks ?? []).filter((m) => m.class === 'held').slice(-1) as m (m.key)}{#if an.latest}<a class="chipl" href={withQ(base, { compare: `${an.latest.version}..${m.version}` })}>Latest vs waiting {m.version}</a>{/if}{/each}</form>
    <!-- the same pair on the Impact page (M15l services P14): what changed here, who it breaks there; each links the other -->
    {#if p.get('compare')}<p class="more"><a data-cmp-impact="1" href="#/services/{encodeURIComponent(name)}/changes?{new URLSearchParams({ compare: p.get('compare') ?? '' })}">Who this change breaks, on the Impact page</a></p>{/if}
</Fig>
