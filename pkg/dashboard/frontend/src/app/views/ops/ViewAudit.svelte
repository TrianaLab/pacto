<script lang="ts">
  // viewAudit(): every artifact and referrer Pacto stored, from get-audit. The server filters, counts the
  // facets and the days and pages the stream; the chain view and a zoomed event read one wide page of the same filters.
  // A registry Pacto cannot read is Unknown: its events are not counted, and missing means unknown, never none.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Lbx from '../../kit/Lbx.svelte';
  import LbxChips from '../../kit/LbxChips.svelte';
  import Term from '../../kit/Term.svelte';
  import Cli from '../../kit/Cli.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Sw from '../../kit/Sw.svelte';
  import AudRow from '../../kit/AudRow.svelte';
  import AudStrip from './AudStrip.svelte';
  import AudCard from './AudCard.svelte';
  import AudChain from './AudChain.svelte';
  import AudSaved from './AudSaved.svelte';
  import { fmt, plural, withQ } from '../../kit/kit.ts';
  import { toast, openDialog, closeDialog } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { AUD_PER, AUD_RANGES, exportAudit, auditQuery } from '../../data/api/ops.ts';
  import { zoomUnder, zoomOutKey, AUD_SIGS, audFile, audIso, kindWord, actWord, type AuditPage, type AuditEvent } from './ops.ts';
  import type { Route } from '../../router.ts';

  let { page, wide, ev, route }: { page: AuditPage; wide: AuditPage | null; ev: AuditEvent | null; route: Route } = $props();
  const wq = $derived.by(() => { void route; return (b: string, o: Record<string, string>) => withQ(b, o); });
  const p = $derived(route.query);
  const sel = (k: string) => (p.get(k) || '').split(',').filter(Boolean);
  const range = $derived(p.get('range') || '');
  const chainV = $derived(p.get('view') === 'chain');
  const chainZ = $derived(chainV && !!ev);

  const regs = $derived(page.registries ?? []);
  const down = $derived(regs.filter((r) => r.state === 'unknown'));
  const unk = $derived(sel('reg').length > 0 && sel('reg').every((r) => down.some((d) => d.registry === r)) ? down.find((d) => d.registry === sel('reg')[0]) : undefined);
  const F = $derived(page.facets);
  const cnt = (L: { value: string; count: number }[] | null, v: string) => fmt(L?.find((x) => x.value === v)?.count ?? 0);
  const opts = (L: { value: string; count: number }[] | null, label = (v: string) => v) => (L ?? []).map((x): [string, string, string] => [x.value, label(x.value), fmt(x.count)]);
  const actorGroup = (a: string) => (a.startsWith('agent:') ? 'Agents' : /^(repo|project_path):/.test(a) ? 'CI identities' : a.includes('@') ? 'People' : 'Other identities');
  const actors = $derived(['People', 'Agents', 'CI identities', 'Other identities'].map((g): [string, [string, string, string][]] => [g, opts((F.actors ?? []).filter((x) => actorGroup(x.value) === g))]));
  const regOpts = $derived<[string, string, string][]>([...opts(F.registries), ...down.filter((d) => !F.registries?.some((x) => x.value === d.registry)).map((d): [string, string, string] => [d.registry, d.registry, 'Unknown'])]);
  const sigOpts = $derived(AUD_SIGS.map(([v, l]): [string, string, string] => [v, l, v === 'unknown' && down.length ? 'Unknown' : cnt(F.verdicts, v)]));

  // the time window the filters ask for, else the span of the log's days
  const B = $derived(page.buckets ?? []);
  const span = $derived<[number, number]>(B.length ? [Date.parse(B[0].day), Date.parse(B[B.length - 1].day) + 864e5] : [0, 0]);
  const q2 = $derived(auditQuery(p));
  const lo = $derived(q2.since ? Date.parse(q2.since) : span[0]);
  const hi = $derived(q2.until ? Date.parse(q2.until) : span[1]);
  const day = (t: number) => new Date(t).toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' });
  const rangeTxt = $derived(!lo ? 'all time' : hi - lo < 864e5 ? `${day(lo)} ${new Date(lo).toISOString().slice(11, 16)} – ${q2.until ? new Date(hi).toISOString().slice(11, 16) : 'now'}` : `${day(lo)} – ${day(q2.until ? hi : Date.now())}`);

  const ags = (k: string, flag: string) => (sel(k).length ? ` --${flag} ${sel(k).join(',')}` : '');
  const sinceArg = $derived(q2.since ? ` --since ${q2.since.slice(0, 16)}` : '');
  const untilArg = $derived(q2.until ? ` --until ${q2.until.slice(0, 16)}` : '');
  const cmd = $derived(`pacto fleet audit${ags('reg', 'registry')}${ags('type', 'kind')}${ags('act', 'action')}${ags('actor', 'actor')}${ags('obj', 'object')}${ags('env', 'env')}${ags('sig', 'verdict')}${sinceArg}${untilArg}${p.get('q') ? ` --match ${p.get('q')}` : ''} --format ndjson`);
  const spec = promptOf({ kind: 'audit query', name: 'production promotions', goal: 'List every production promotion approved by an agent last week', payoff: 'an auditor sees who promoted what, on whose behalf, with the signature that proves it', ev: ['the audit log of every connected registry', 'referrers: decision and signature per promotion'], codes: [], cmd: 'pacto fleet audit --action promoted --actor agent:* --since 7d --format ndjson', mcp: 'pacto_fleet_audit', steps: ['Search the audit log with pacto_fleet_audit: action promoted, actor agent, last 7 days.', 'For each event, read its decision referrer: who approved it and on whose behalf.', 'Report name@version, digest, approver and signature status; say Unknown for unreachable registries.'] });

  // saved views live in this browser
  const SAVE = 'pacto-audit-views';
  const readSaved = (): { n: string; h: string }[] => { try { return JSON.parse(localStorage.getItem(SAVE) || '[]'); } catch { return []; } };
  let saved = $state(readSaved());
  function save() {
    const R = AUD_RANGES.find((r) => r[0] === range);
    const n = [...sel('act').map(actWord), ...sel('type').map(kindWord), ...sel('reg'), ...sel('actor'), ...sel('obj'), range === 'custom' ? rangeTxt : R?.[1]].filter(Boolean).join(' · ') || 'Everything';
    const h = withQ('#/audit', { focus: '', ap: '' });
    const was = saved.find((v) => v.n === n);
    const put = () => { keep([{ n, h }].concat(saved.filter((v) => v.n !== n)).slice(0, 6)); toast(was ? `Replaced the saved view "${n}" with these filters` : `Saved the view "${n}"`); };
    // a view of the same name that keeps other filters (a search or a focus) is replaced only once you confirm it
    if (was && was.h !== h) { over = { n, put }; openDialog({ kind: 'custom', label: `Replace the saved view ${n}`, body: overDlg }); } else put();
  }
  let over = $state<{ n: string; put: () => void } | null>(null);
  const keep = (v: typeof saved) => { saved = v; try { localStorage.setItem(SAVE, JSON.stringify(v)); } catch { /* storage off: the views live for this page */ } };
  const rename = (from: string, to: string) => { keep(saved.map((v) => (v.n === from ? { ...v, n: to } : v))); toast(`Renamed the saved view to "${to}"`); };
  const unsave = (n: string) => { keep(saved.filter((v) => v.n !== n)); toast(`Removed the saved view "${n}"`); };
  async function exp(e: MouseEvent, format: 'ndjson' | 'csv') {
    e.preventDefault();
    try {
      const { text, rows } = await exportAudit(q2, format);
      const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(new Blob([text], { type: format === 'csv' ? 'text/csv' : 'application/x-ndjson' })), download: audFile(p, format) });
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 1000);
      toast(`Exported ${fmt(rows)} events as ${format === 'csv' ? 'CSV' : 'NDJSON'}`);
    } catch (err) {
      toast((err as Error).message);
    }
  }
  // the Code view: the referrers query the log is, for the zoomed event or the newest one
  const code = $derived.by(() => {
    const e = ev ?? page.events?.[0];
    // no event in this view: the query is the same, over the first registry Pacto reads
    if (!e) { const r = regs.find((x) => x.state === 'read'); return r ? { title: 'audit referrers query', ref: r.registry, cmd: 'pacto fleet audit --format ndjson', mcp: 'pacto_fleet_audit', files: [{ name: 'referrers-query.http', kind: 'query', text: `# The audit log is a referrers query over every connected registry (OCI 1.1 referrers API)\n# 1. list the repositories Pacto writes\nGET https://${r.registry}/v2/_catalog\n# 2. for each artifact, list what refers to it\nGET https://${r.registry}/v2/<repository>/referrers/<digest>\n\n# the same with Pacto (all registries, filters as on the page)\n${cmd}` }] } : null; }
    const ref = `${e.registry}/${e.repository}@${e.digest}`;
    const text = `# The audit log is a referrers query over every connected registry (OCI 1.1 referrers API)\n# 1. list the repositories Pacto writes\nGET https://${e.registry}/v2/_catalog\n# 2. for each artifact, list what refers to it\nGET https://${e.registry}/v2/${e.repository}/referrers/${e.digest}\n\n# the same with oras\noras discover --format json ${ref}\n\n# the same with Pacto (all registries, filters as on the page)\n${cmd}`;
    return { title: 'audit referrers query', ref, digest: e.digest, cmd: 'pacto fleet audit --format ndjson', mcp: 'pacto_fleet_audit', files: [{ name: 'referrers-query.http', kind: 'query', text }] };
  });
  $effect(() => { void ev; if (ev) requestAnimationFrame(zoomUnder); });
  const setF = (k: string, v: string) => (location.hash = withQ('#/audit', { [k]: v, ap: '', focus: '' }));
</script>

{#snippet actions()}<button type="button" class="btn" data-aud-save="1" onclick={save}>Save this view</button><AgentPrompt {spec} />{/snippet}
{#snippet overDlg()}{#if over}{@const o = over}<h2 tabindex="-1">Replace the saved view <span class="more">{o.n}</span></h2><p class="more">A saved view with this name keeps other filters. Replacing it keeps these filters instead.</p><div class="actions"><button type="button" class="btn primary" data-savedover="1" onclick={() => { o.put(); closeDialog(); }}>Replace</button><button type="button" class="btn" data-dclose="1">Cancel</button></div>{/if}{/snippet}
{#snippet timeSum()}Time: <b>{rangeTxt}</b>{/snippet}
{#snippet stream()}
  <section class="sec" aria-labelledby="aud-h"><h2 class="h4" id="aud-h">{unk ? 'Unknown' : plural(page.total, 'event')} <span class="more">newest first{#if page.hidden}{' · '}{plural(page.hidden, 'event')} outside your view{/if}</span></h2>
    {#if unk}<p class="callout warn" role="status"><b>Unknown</b> {sel('reg').join(', ')} has been unreachable{unk.asOf ? ` since ${unk.asOf.slice(11, 16)}` : ''}; its events cannot be listed. Missing here means unknown, not none.</p>
    {:else if page.events?.length}{#snippet row(e: AuditEvent)}<AudRow {e} />{/snippet}<PagedList items={page.events} {row} key="ap" per={AUD_PER} total={page.total} label="events" cls="aud-list" />
    {:else}<p class="empty">No event matches these filters.</p>{/if}
  </section>
{/snippet}
{#snippet shown()}{#if chainV && !unk}<AudChain events={wide?.events ?? []} more={!!wide?.next} {route} />{:else}{@render stream()}{/if}{/snippet}

<svelte:window onresize={zoomUnder} onkeydown={(e) => zoomOutKey(e, !!ev)} />
<PageHeader title="Audit log" n="every artifact and referrer Pacto stored" asOf={page.asOf} {code} purpose="History of contracts, blocks, settings, producers and catalogs in OCI, with their signatures, decisions, holds, promotions and evidence." {actions} /><AudSaved views={saved} onrename={rename} onremove={unsave} />
<ul class="aud-comp" aria-label="Completeness by registry">{#each regs as r (r.registry)}<li>{#if r.state === 'read'}<Sw status="ok" word="{r.registry}{r.asOf ? ' · as of ' + r.asOf.slice(11, 16) : ''}" />{:else}<Sw status="unknown" word="{r.registry} · Unknown{r.asOf ? ': unreachable since ' + r.asOf.slice(11, 16) : ''}" />{/if}<span class="more">{r.state === 'read' ? `${fmt(r.events)} events` : 'its events are not counted; missing means unknown'}</span></li>{/each}</ul>
<AudStrip {page} {lo} {hi} {rangeTxt} />
<div class="aud-f" role="search" aria-label="Filter the audit log">
  <Lbx id="af-reg" key="reg" label="Registry" multi ph="Find a registry" groups={[['', regOpts]]} />
  <Lbx id="af-type" key="type" label="Object" multi ph="Find an object type" groups={[['', opts(F.kinds, kindWord)]]} />
  <Lbx id="af-act" key="act" label="Action" multi ph="Find an action" groups={[['', opts(F.actions, actWord)]]} />
  <Lbx id="af-actor" key="actor" label="Actor" multi ph="Find a person, agent or CI identity" groups={actors} />
  <Lbx id="af-obj" key="obj" label="Service or block" multi ph="Find a service or block" groups={[['', opts(F.objects)]]} />
  <Lbx id="af-sig" key="sig" label="Signature" multi ph="Find a signature state" groups={[['', sigOpts]]} />
  <Lbx id="af-time" key="range" label="Time" all="All" ph="Find a range" sel={range ? [range] : []} sum={timeSum} groups={[['', AUD_RANGES.map(([v, l]): [string, string] => [v, l])]]} />
  {#if range === 'custom'}<span class="aud-cust"><label class="fld"><span>From</span><input type="datetime-local" data-f="from" value={audIso(new Date(lo))} onchange={(e) => setF('from', e.currentTarget.value)}></label><label class="fld"><span>To</span><input type="datetime-local" data-f="to" value={audIso(new Date(Math.min(hi, Date.now())))} onchange={(e) => setF('to', e.currentTarget.value)}></label></span>{/if}
  <label class="fld aud-q"><span><Term k="digest" /> or name@version</span><input type="search" data-f="q" value={p.get('q') || ''} placeholder="sha256:…" autocomplete="off" spellcheck="false" onchange={(e) => setF('q', e.currentTarget.value.trim())}></label></div><LbxChips items={[['reg', 'registry'], ['type', 'object', kindWord], ['act', 'action', actWord], ['actor', 'actor'], ['obj', 'service or block'], ['sig', 'signature'], ['env', 'environment']]} />
<div class="aud-x"><span class="aud-xb"><b>Export {unk ? 'Unknown' : plural(page.total, 'row')}</b> <a class="btn sm" href="#/audit" data-aud-export="ndjson" download={audFile(p, 'ndjson')} onclick={(e) => exp(e, 'ndjson')}>NDJSON</a><a class="btn sm" href="#/audit" data-aud-export="csv" download={audFile(p, 'csv')} onclick={(e) => exp(e, 'csv')}>CSV</a></span><span class="more">Exactly the filters above. Each row carries its <Term k="digest" text="digest" /> and signature status; <span class="mono">pacto fleet audit verify &lt;file&gt;</span> re-checks it against the registries.</span></div><nav class="tabs aud-v" aria-label="Show the events as"><a href={wq('#/audit', { view: '', focus: '', cp: '' })} aria-current={chainV ? undefined : 'page'}>Stream</a><a href={wq('#/audit', { view: 'chain', focus: '', ap: '' })} aria-current={chainV ? 'page' : undefined}>Chain</a></nav>{#if ev}<div class="mt-wrap zoomed aud-zoom"><div class="mt-zoomc"><div class="aud-under" aria-hidden="true" data-vqa-overlay="1" inert>{@render shown()}</div><AudCard e={ev} wide={wide?.events ?? []} {chainZ} /></div></div>{:else}{@render shown()}{/if}
<Cli s={cmd} mcp="pacto_fleet_audit" />
