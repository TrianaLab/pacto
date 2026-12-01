<script lang="ts">
  // The mockup's audChain() and audChainOne(): per object, its revisions left to right, each addressed by its digest and
  // pointing to the one before; referrers hang below their subject, and a break says why. j and k jump between breaks.
  import PagedList from './PagedList.svelte';
  import Term from '../../kit/Term.svelte';
  import { plural, withQ } from '../../kit/kit.ts';
  import { audWhen, actorShort, kindWord, type AuditEvent } from './ops.ts';
  import type { Route } from '../../router.ts';
  let { events, more, route }: { events: AuditEvent[]; more: boolean; route: Route } = $props();
  const ROW = 4, MAX = 8;
  const short = (d?: string) => (d || '').replace('sha256:', '').slice(0, 12);
  const ver = (x: AuditEvent) => x.tags?.[0] ?? short(x.digest);
  const onlyP = $derived(route.query.get('problems') === '1');
  const isP = (e: AuditEvent) => !!e.dangling || e.verdict === 'invalid' || e.verdict === 'untrusted' || (!e.subject && e.verdict === 'unsigned');
  type Obj = { k: string; name: string; reg: string; kind: string; subj: AuditEvent[]; refs: AuditEvent[]; last: string };
  const objs = $derived.by(() => {
    const by = new Map<string, Obj>();
    for (const e of [...events].sort((a, b) => a.time.localeCompare(b.time))) {
      const k = `${e.registry}/${e.repository}|${e.object || ''}`;
      const o = by.get(k) ?? by.set(k, { k, name: e.object || e.repository, reg: `${e.registry}/${e.repository}`, kind: '', subj: [], refs: [], last: '' }).get(k)!;
      (e.subject ? o.refs : o.subj).push(e);
      if (!e.subject && !o.kind) o.kind = kindWord(e.kind);
      o.last = e.time;
    }
    return [...by.values()].filter((o) => !onlyP || [...o.subj, ...o.refs].some(isP)).sort((a, b) => b.last.localeCompare(a.last));
  });
  const nP = $derived(events.filter(isP).length);
  const of = (o: Obj, r: AuditEvent) => (r.dangling ? null : o.subj.find((x) => x.digest === r.subject) ?? null);
  const zoom = (e: AuditEvent) => withQ('#/audit', { view: 'chain', focus: e.digest });
  const rowsOf = (o: Obj) => { const shown = o.subj.slice(-MAX); const out: AuditEvent[][] = []; for (let i = 0; i < shown.length; i += ROW) out.push(shown.slice(i, i + ROW)); return { shown, off: o.subj.length - shown.length, rows: out }; };
  function jump(key: string) {
    const B = [...document.querySelectorAll<HTMLElement>('#app .ch-prob')];
    if (!B.length) return;
    const i = B.findIndex((x) => x === document.activeElement || x.contains(document.activeElement));
    const n = B[(i + (key === 'j' ? 1 : B.length - 1)) % B.length] || B[0];
    n.focus();
    n.scrollIntoView({ block: 'center' });
  }
  const onkey = (e: KeyboardEvent) => { if ((e.key === 'j' || e.key === 'k') && !(e.target as Element).closest?.('input, textarea, select')) { e.preventDefault(); jump(e.key); } };
</script>

<svelte:document onkeydown={onkey} />
{#snippet ref(r: AuditEvent)}<li><button type="button" class="ch-ref{r.verdict === 'untrusted' || r.dangling ? ' ch-prob' : ''}" data-chz={(r).digest} onclick={() => (location.hash = zoom(r))} data-ev={r.digest}><span class="tag">{r.action || kindWord(r.kind)}</span><span class="more" title={r.actor}>{actorShort(r.actor)}</span><span class="mono more">{short(r.digest)}</span>{#if r.verdict === 'untrusted'}<span class="more"><span class="g g-warn" aria-hidden="true">▲</span> signer not trusted</span>{/if}</button></li>{/snippet}
{#snippet one(o: Obj)}{@const R = rowsOf(o)}{@const orphans = o.refs.filter((r) => !of(o, r))}
  <section class="ch-o" aria-labelledby="cho-{o.k}"><h3 class="h4" id="cho-{o.k}">{o.name} <span class="more">{o.kind || 'referrers'} · {o.reg} · {plural(o.subj.length, 'revision')}, {plural(o.refs.length, 'referrer')}</span></h3>
    {#if R.off}<p class="more">{R.off} earlier revisions; open the object to see them all.</p>{/if}{#each R.rows as row, ri (ri)}<ol class="ch-row">{#if ri}<li class="ch-cont more" aria-hidden="true">↳ continued</li>{/if}{#each row as e, j (e.digest)}{@const gi = ri * ROW + j}{@const prev = gi ? R.shown[gi - 1] : o.subj[R.off - 1]}{@const bad = e.verdict === 'invalid' || e.verdict === 'untrusted'}<li class="ch-b{bad ? ' broken' : ''}">{#if prev}<span class="ch-link" title="refers to {prev.digest}"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1"/><path d="M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1"/></svg><span class="mono">{short(prev.digest)}</span></span>{/if}
      <button type="button" class="ch-blk{bad || e.verdict === 'unsigned' ? ' ch-prob' : ''}" data-chz={(e).digest} onclick={() => (location.hash = zoom(e))} data-ev={e.digest}><b>{o.name}@{ver(e)}</b><span class="more">{e.action || 'stored'} · {audWhen(e.time)}</span><span class="more ch-who" title={e.actor}>{actorShort(e.actor)}</span><span class="mono ch-d" title={e.digest}>{short(e.digest)}</span>{#if !prev}<span class="tag ch-gen">first revision</span>{/if}{#if e.verdict === 'unsigned'}<span class="tag warn">unsigned: no signature referrer</span>{/if}{#if e.verdict === 'invalid'}<span class="ch-br"><span class="g g-err" aria-hidden="true">✕</span> broken link: the signature does not match the content</span>{:else if e.verdict === 'untrusted'}<span class="ch-br"><span class="g g-warn" aria-hidden="true">▲</span> signed by a signer that is not a trusted publisher</span>{/if}</button>
      <ul class="ch-refs" aria-label="Referrers of {o.name}@{ver(e)}">{#each o.refs.filter((r) => of(o, r) === e).filter((r, i, A) => r.verdict === 'untrusted' || i >= A.length - 3) as r (r.digest)}{@render ref(r)}{/each}</ul></li>{/each}{#if ri < R.rows.length - 1}<li class="ch-cont more" aria-hidden="true">continues ↵</li>{/if}</ol>{/each}{#if orphans.length}<ol class="ch-row ch-dangling" aria-label="Dangling referrers"><li class="ch-cont more">Dangling</li>{#each orphans as r (r.digest)}<li class="ch-b ghost{r.dangling ? '' : ' hid'}"><span class="ch-link ghost-l" aria-hidden="true">┄</span><button type="button" class="ch-blk ch-ghost{r.dangling ? ' ch-prob' : ''}" data-chz={(r).digest} onclick={() => (location.hash = zoom(r))} data-ev={r.digest}><b>{r.dangling ? 'missing subject' : 'subject outside this view'}</b><span class="mono ch-d" title={r.subject}>{short(r.subject)}</span>{#if r.dangling}<span class="ch-br"><span class="g g-err" aria-hidden="true">✕</span> the subject is not in its repository (deleted or never pushed)</span>{:else}<span class="more">it may exist; clear a filter or widen the range to see it</span>{/if}</button><ul class="ch-refs">{@render ref(r)}</ul></li>{/each}</ol>{/if}</section>{/snippet}
<section class="sec ch" aria-labelledby="ch-h"><h2 class="h4" id="ch-h">{plural(objs.length, 'chain')}</h2><p class="more">Each block is addressed by its <Term k="digest" text="digest" /> and points to the <Term k="digest" text="digest" /> it refers to; referrers hang below their subject, and a break says why.{#if more} The log holds more events than this view reads; the oldest are not drawn.{/if}</p><p class="more ch-keys"><a class="btn sm" role="button" aria-pressed={onlyP} href={withQ('#/audit', { problems: onlyP ? '' : '1', cp: '', focus: '' })}>Only problems</a> <button type="button" class="btn sm" data-chjump="j" onclick={() => jump('j')}>Next problem (j)</button> <button type="button" class="btn sm" data-chjump="k" onclick={() => jump('k')}>Previous (k)</button> <span>{plural(nP, 'problem')}: dangling referrers, invalid or untrusted signatures, unsigned artifacts</span></p>{#if objs.length}<PagedList items={objs} row={one} key="cp" per={8} label="chains" tag="div" cls="ch-l" />{:else}<p class="empty">No event matches these filters.</p>{/if}</section>
