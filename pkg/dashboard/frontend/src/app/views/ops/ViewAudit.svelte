<script lang="ts">
  import { rowText } from '../../data/factRows.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import Empty from '../../kit/Empty.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
import { registryRead, regsDown, regRead } from '../../data/facts.ts';
  import { AUD_SEARCH_COVERS, AUD_PER, AUD_RANGES, AUD_KEYS, exportAudit, auditFilters, auditQuery, scopeLifted } from '../../data/ax/reads.ts';
  // viewAudit(): every artifact and referrer Pacto stored, from get-audit. The server filters, counts the
  // facets and the days and pages the stream; the chain view and a zoomed event read one wide page of the same filters.
  // A registry Pacto cannot read is Unknown: its events are not counted, and missing means unknown, never none.
  import PageHeader from '../../PageHeader.svelte';
  import MenuButton from '../../kit/MenuButton.svelte';
  import Term from '../../kit/Term.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Timeline from '../../kit/Timeline.svelte';
  import TimelineFilters from '../../kit/TimelineFilters.svelte';
  import AudStrip from './AudStrip.svelte';
  import AudCard from './AudCard.svelte';
  import AudChain from './AudChain.svelte';
  import AudSaved from './AudSaved.svelte';
  import ShowChip from '../home/ShowChip.svelte';
  import { withQ, localTime, localStamp, tzLabel, localDay } from '../../kit/kit.ts';
  import { recordHref } from '../../data/ax/events.ts';
  import { ago } from './ops.ts';
  import { toast, openDialog, closeDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { zoomUnder, zoomOutKey, audFile, audIso, kindWord, actionWords, type AuditPage, type AuditEvent } from './ops.ts';
  import type { Route } from '../../router.ts';
  import type { AuditQuery } from '../../../lib/api.ts';

  // nearest: when nothing matches, the newest event with the time window (and then the person) dropped, so the empty state
  // says where the nearest one is ('Nearest: last prod change 3 days ago')
  // teams: the teams Showing offers, the one scope selector every scoped page has (U37)
  // query: the filters the page was read with (area.ts), so its figures count exactly that read
  let { page, wide, ev, route, teams = [], nearest = null, query = null }: { page: AuditPage; wide: AuditPage | null; ev: AuditEvent | null; route: Route; teams?: string[]; nearest?: { e: AuditEvent; what: string } | null; query?: AuditQuery | null } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const p = $derived(route.query);
  const sel = (k: string) => (p.get(k) || '').split(',').filter(Boolean);
  const range = $derived(p.get('range') || '');
  // whether the person narrowed the log at all: every filter of the one filter list, the range and the search
  const filtered = $derived(AUD_KEYS.some(([k]) => sel(k).length) || !!range || !!(p.get('q') || '').trim());
  const chainV = $derived(p.get('view') === 'chain');
  const chainZ = $derived(chainV && !!ev);

  const regs = $derived(page.registries ?? []);
  const down = $derived(regsDown(regs));
  // the registries it could not read are the served audit.registriesUnread rows (RC12); a down registry's read dresses its time
  const UR = $derived(fact('audit.registriesUnread', {}));
  const downOf = $derived(new Map(down.map((d) => [d.registry, d] as const)));
  const unk = $derived(sel('reg').length > 0 && sel('reg').every((r) => down.some((d) => d.registry === r)) ? down.find((d) => d.registry === sel('reg')[0]) : undefined);

  // the time window the filters ask for, else the span of the log's days
  const B = $derived(page.buckets ?? []);
  const span = $derived<[number, number]>(B.length ? [Date.parse(B[0].day), Date.parse(B[B.length - 1].day) + 864e5] : [0, 0]);
  const q2 = $derived(auditQuery(p));
  // the served count of the events the filters select (pkg/facts audit.events): the heading's and the export's one figure
  const filtersQ = $derived(auditFilters(query ?? q2));
  const FE = $derived(fact('audit.events', { object: filtersQ }));
  const lo = $derived(q2.since ? Date.parse(q2.since) : span[0]);
  const hi = $derived(q2.until ? Date.parse(q2.until) : span[1]);
  // every time on the page is on the reader's clock, as each row's (cold test 11 C9)
  const day = localDay; // the one date format (cold test 15 M3)
  const rangeTxt = $derived(!lo ? 'all time' : hi - lo < 864e5 ? `${day(lo)} ${localTime(lo)} – ${q2.until ? localTime(hi) : 'now'}` : `${day(lo)} – ${day(q2.until ? hi : Date.now())}`);

  const ags = (k: string, flag: string) => (sel(k).length ? ` --${flag} ${sel(k).join(',')}` : '');
  const sinceArg = $derived(q2.since ? ` --since ${q2.since.slice(0, 16)}` : '');
  const untilArg = $derived(q2.until ? ` --until ${q2.until.slice(0, 16)}` : '');
  const cmd = $derived(`pacto fleet audit${ags('reg', 'registry')}${ags('type', 'kind')}${ags('act', 'action')}${ags('actor', 'actor')}${ags('obj', 'object')}${ags('env', 'env')}${ags('sig', 'verdict')}${sinceArg}${untilArg}${p.get('q') ? ` --match ${p.get('q')}` : ''} --format ndjson`);
  const spec = promptOf({ kind: 'audit query', name: 'production promotions', goal: 'List every production promotion approved by an agent last week', payoff: 'an auditor sees who promoted what, on whose behalf, with the signature that proves it', ev: ['the audit log of every connected registry', 'referrers: decision and signature per promotion'], codes: [], cmd: 'pacto fleet audit --action promoted --actor agent:* --since 7d --format ndjson', mcp: 'pacto_fleet_audit', steps: ['Search the audit log with pacto_fleet_audit: action promoted, actor agent, last 7 days.', 'For each event, read its decision referrer: who approved it and on whose behalf.', 'Report name@version, digest, approver and signature status; say Unknown for unreachable registries.'] });

  // saved views live in this browser
  const SAVE = 'pacto-audit-views';
  const readSaved = (): { n: string; h: string }[] => { try { return JSON.parse(localStorage.getItem(SAVE) || '[]'); } catch { return []; } };
  let saved = $state(readSaved());
  // the view's name: what the person types, else one made of its filters (unified audit round 1, U38: Save has a name field)
  // R6-40: the name a view is offered names every filter it keeps (the environment, the signature, the search and a group's
  // scope too), so a view saved under it never reads as fewer filters than it applies
  const autoName = $derived([p.get('scope') ?? '', ...sel('act').map(actionWords(page)), ...sel('type').map(kindWord), ...sel('reg'), ...sel('actor'), ...(p.get('scope') ? [] : sel('obj')), ...sel('env'), ...sel('sig').map((s) => `signature ${s}`), (p.get('q') || '').trim() ? `“${(p.get('q') || '').trim()}”` : '', range === 'custom' ? rangeTxt : AUD_RANGES.find((r) => r[0] === range)?.[1]].filter(Boolean).join(' · ') || 'Everything');
  // R10-09: the one empty state reads the filters that are on (a time range only when one is chosen: under Any time it never
  // says to widen the range)
  const emptyWhy = $derived(`No event the registries hold matches ${autoName === 'Everything' ? 'the search' : autoName}${range ? '' : ', at any time'}.${range ? ' Choose Any time to look further back.' : ''}${(p.get('q') || '').trim() ? ` The search looked through each event's ${AUD_SEARCH_COVERS}.` : ''}`);
  const curView = $derived((void route, withQ('#/audit', { focus: '', ap: '' })));
  function save(n: string) {
    const h = withQ('#/audit', { focus: '', ap: '' });
    const was = saved.find((v) => v.n === n);
    const put = () => { keep([{ n, h }].concat(saved.filter((v) => v.n !== n)).slice(0, 6)); toast(was ? `Replaced the saved view "${n}" with these filters` : `Saved the view "${n}"`); };
    // a view of the same name that keeps other filters (a search or a focus) is replaced only once you confirm it
    if (was && was.h !== h) { over = { n, put }; openDialog({ kind: 'custom', label: `Replace the saved view ${n}`, body: overDlg }); } else put();
  }
  let over = $state<{ n: string; put: () => void } | null>(null);
  const keep = (v: typeof saved) => { saved = v; try { localStorage.setItem(SAVE, JSON.stringify(v)); } catch { /* storage off: the views live for this page */ } };
  const rename = (from: string, to: string) => { keep(saved.map((v) => (v.n === from ? { ...v, n: to } : v))); toast(`Renamed the saved view to "${to}"`); };
  const unsave = (n: string) => keep(saved.filter((v) => v.n !== n));
  const restore = (v: { n: string; h: string }, at: number) => { if (saved.some((x) => x.n === v.n)) { toast(`"${v.n}" is a saved view again: nothing to undo`); return; } const l = saved.filter((x) => x.n !== v.n); l.splice(Math.max(0, at), 0, v); keep(l.slice(0, 6)); };
  async function exp(e: MouseEvent, format: 'ndjson' | 'csv') {
    e.preventDefault();
    // an empty view exports nothing: the menu says so instead of writing an empty file
    if (!unk && !page.total) { toast('This view holds zero events: there is nothing to export.'); return; }
    try {
      const { text } = await exportAudit(q2, format);
      const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(new Blob([text], { type: format === 'csv' ? 'text/csv' : 'application/x-ndjson' })), download: audFile(p, format) });
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 1000);
      toast(`Exported the events of this view as ${format === 'csv' ? 'CSV' : 'NDJSON'}`);
    } catch (err) {
      toast((err as Error).message);
    }
  }
  // the Code view: the referrers query the log is, for the zoomed event or the newest one
  const code = $derived.by(() => {
    const e = ev ?? page.events?.[0];
    // no event in this view: the query is the same, over the first registry Pacto reads
    if (!e) { const r = regRead(regs); return r ? { title: 'audit referrers query', ref: r.registry, cmd: 'pacto fleet audit --format ndjson', mcp: 'pacto_fleet_audit', files: [{ name: 'referrers-query.http', kind: 'query', text: `# The audit log is a referrers query over every connected registry (OCI 1.1 referrers API)\n# 1. list the repositories Pacto writes\nGET https://${r.registry}/v2/_catalog\n# 2. for each artifact, list what refers to it\nGET https://${r.registry}/v2/<repository>/referrers/<digest>\n\n# the same with Pacto (all registries, filters as on the page)\n${cmd}` }] } : null; }
    const ref = `${e.registry}/${e.repository}@${e.digest}`;
    const text = `# The audit log is a referrers query over every connected registry (OCI 1.1 referrers API)\n# 1. list the repositories Pacto writes\nGET https://${e.registry}/v2/_catalog\n# 2. for each artifact, list what refers to it\nGET https://${e.registry}/v2/${e.repository}/referrers/${e.digest}\n\n# the same with oras\noras discover --format json ${ref}\n\n# the same with Pacto (all registries, filters as on the page)\n${cmd}`;
    return { title: 'audit referrers query', ref, digest: e.digest, cmd: 'pacto fleet audit --format ndjson', mcp: 'pacto_fleet_audit', files: [{ name: 'referrers-query.http', kind: 'query', text }] };
  });
  // R18-10: the record opened lands in view, never below the fold under the filters
  $effect(() => { void ev; if (ev) requestAnimationFrame(() => { zoomUnder(); document.querySelector('.aud-zoom')?.scrollIntoView?.({ block: 'start' }); }); });
  // each filter written by its own key (RC33: a computed key could be q or focus), clearing the page and the record open
  const setRange = (v: string) => (location.hash = withQ('#/audit', { range: v, ap: '', focus: '' }));
  const setFrom = (v: string) => (location.hash = withQ('#/audit', { from: v, ap: '', focus: '' }));
  const setTo = (v: string) => (location.hash = withQ('#/audit', { to: v, ap: '', focus: '' }));
</script>

{#snippet actions()}<MenuButton label="Export" cls="aud-x" list="aud-xm"><span class="aud-xb"><b>{#if unk}Unknown{:else}<FactFig f={FE} />{/if}</b> <a class="btn sm" href="#/audit" data-aud-export="ndjson" download={audFile(p, 'ndjson')} onclick={(e) => exp(e, 'ndjson')}>NDJSON</a><a class="btn sm" href="#/audit" data-aud-export="csv" download={audFile(p, 'csv')} onclick={(e) => exp(e, 'csv')}>CSV</a></span><span class="more">Exactly the filters on the page. Times are on your clock, {tzLabel()}, each with its offset. Each row carries its <Term k="digest" text="digest" /> and signature status; <span class="mono">pacto fleet audit verify &lt;file&gt;</span> re-checks it against the registries.</span></MenuButton>{/snippet}
{#snippet overDlg()}{#if over}{@const o = over}<h2 tabindex="-1">Replace the saved view <span class="more">{o.n}</span></h2><p class="more">A saved view with this name keeps other filters. Replacing it keeps these filters instead.</p><div class="actions"><button type="button" class="btn primary" data-savedover="1" onclick={() => { o.put(); closeDialog(); }}>Replace</button><button type="button" class="btn" data-dclose="1">Cancel</button></div>{/if}{/snippet}
{#snippet stream()}
  <section class="sec" aria-labelledby="aud-h"><h2 class="h4" id="aud-h">Events <span class="more">newest first{#if page.hidden}{' · '}some outside your view{/if}</span></h2><!-- the count the filters match is the served audit.events; the list is the log's own page under its pager (the
     log is paged by a cursor), so the heading names the list and the figure stands apart, never a count over another read -->
    <p class="more" data-aud-count {...figAttrs('audit.events')}>{#if unk}How many events match is unknown.{:else}<FactFig f={FE} /> match these filters.{/if}</p>
    {#if unk}<p class="callout warn" role="status"><b>Unknown</b> {sel('reg').join(', ')} has been unreachable{unk.asOf ? ` since ${localStamp(unk.asOf).slice(11, 16)}` : ''}; its events cannot be listed. Missing here means unknown, not none. <a href="#/build/path/sources">See its data source</a></p>
    {:else if page.events?.length}<Timeline events={page.events} total={page.total} per={AUD_PER} pageKey="ap" />
    <!-- R5-13 (RC60): with no filter set, an empty log says the log is empty and why, never that filters match nothing -->
    {:else if !filtered}<Empty data-aud-empty="log" title="No event in the Audit log yet" why="The connected registries hold no Pacto record you may read yet: a publish, an approval or an operation adds the first." act={{ label: 'See the connected registries', href: '#/build/path/sources' }} />
    {:else}<Empty data-aud-empty="1" title="No event matches these filters" why={emptyWhy} act={null}><a class="btn primary" href="#/audit" data-aud-clear="1">Clear filters</a>{#if range}{' '}<button type="button" class="btn" data-aud-anytime="1" onclick={() => setRange('')}>Any time</button>{/if}{#if nearest}<span class="more" data-aud-nearest="1">Nearest: {nearest.what} {ago(nearest.e.time)} <a href={recordHref(nearest.e.digest)}>show</a></span>{/if}</Empty>{/if}
  </section>
{/snippet}
{#snippet shown()}{#if chainV && !unk}<AudChain events={wide?.events ?? []} more={!!wide?.next} {route} chains={wide?.chains ?? null} />{:else}{@render stream()}{/if}{/snippet}

<svelte:window onresize={zoomUnder} onkeydown={(e) => zoomOutKey(e, !!ev)} />
<!-- R6-16 (RC33): a group's log (a domain's 33 services) is one chip naming the group, never one per member -->
{#snippet mid()}{#if p.get('scope')}<span class="tag" data-aud-scope>{p.get('scope')}</span>{:else if scopeLifted(p)}<span class="more" data-aud-scope-lifted>Every team's events about {(p.get('obj') ?? '').split(',').join(', ')}</span>{:else}<ShowChip {teams} row={false} />{/if}{/snippet}
<PageHeader title="Audit log" n="Who changed what, where and when." asOf={page.asOf} {code} {actions} {mid} ask={spec} />
{#if page.buckets?.length}<AudStrip {page} {lo} {hi} {rangeTxt} filters={filtersQ} />{/if}
<TimelineFilters {page} q={p} events={page.events ?? []}>{#snippet extra()}<p class="more aud-chainl"><a href={wq('#/audit', { view: chainV ? '' : 'chain', focus: '', ap: '', cp: '' })} data-aud-chain="1">{chainV ? 'Back to the list' : 'Chain view'}</a> {chainV ? '' : 'the signature chain of every object, for auditors'}</p>{/snippet}</TimelineFilters>
<!-- R8-36: Save this view sits below the filters it saves -->
<AudSaved views={saved} cur={curView} auto={autoName} filtered={autoName !== 'Everything' || !!p.get('q') || !!p.get('env') || !!p.get('sig')} onsave={save} onrename={rename} onremove={unsave} onrestore={restore} />{#if range === 'custom'}<div class="aud-f"><span class="aud-cust"><label class="fld"><span>From</span><input type="datetime-local" data-f="from" value={audIso(new Date(lo))} onchange={(e) => setFrom(e.currentTarget.value)}></label><label class="fld"><span>To</span><input type="datetime-local" data-f="to" value={audIso(new Date(Math.min(hi, Date.now())))} onchange={(e) => setTo(e.currentTarget.value)}></label></span></div>{/if}
<!-- the unread count and the list of its rows are drawn under one condition: the list sits beside its own figure, never beside a line that left the count out -->
{#snippet reading()}Reading <FactFig f={fact('audit.registriesRead', {})} bare /> of <FactFig f={fact('audit.registries', {})} />{/snippet}
<div class="aud-regs" role="group" aria-label="The registries Pacto reads">{#if UR.state !== 'known' || UR.total}<p class="more aud-comp" title={regs.map(registryRead).join('\n')}>{@render reading()} · <FactFig f={UR} bare /> unknown, their events not counted</p>
<FactList k="audit.registriesUnread" at={{}} per={8} page="aurp" label="the registries Pacto could not read" cls="more aud-down">{#snippet row(x)}{@const r = rowText(x)}{@const d = downOf.get(r)}<li>{r} · Unknown{#if d}{d.asOf ? `: unreachable since ${localStamp(d.asOf).slice(11, 16)}` : ''}{:else}: open Data sources for since when{/if}</li>{/snippet}</FactList>{:else}<p class="more aud-comp" title={regs.map(registryRead).join('\n')}>{@render reading()}</p>{/if}</div>
<!-- Back to the list is the filters' one chain toggle (aud-chainl) -->{#if ev}<div class="mt-wrap zoomed aud-zoom"><div class="mt-zoomc"><div class="aud-under" aria-hidden="true" data-vqa-overlay="1" inert>{@render shown()}</div><AudCard e={ev} wide={wide?.events ?? []} {chainZ} /></div></div>{:else}{@render shown()}{/if}
<Cli s={cmd} mcp="pacto_fleet_audit" />
