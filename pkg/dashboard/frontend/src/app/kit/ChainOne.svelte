<script lang="ts">
  import { heldFigure, heldSaid } from '../data/facts.registry.ts';
import { unsignedBlock, untrustedSigner, badSignature, chainBadge } from '../data/facts.ts';
  import { audWhen, actorShort, kindWord, type AuditEvent, type ChainObj, actWord, audVer } from '../data/ax/reads.ts';
  // audChainOne(): one object's chain, its last revisions left to right, each addressed by its digest and
  // pointing to the one before; referrers hang below their subject, and a break says why. Every block and referrer opens
  // its record. The Audit log's Chain view draws one per object; an entity's Audit log draws its newest object's (max 3).
  // A referrer whose subject is not in the events read is drawn as a ghost: dangling (the server found no subject), else
  // hidden by the filters, or outside the view when the read stopped before the oldest events (window).
  import { plural, withQ, short } from './kit.ts';
  // mini: inside an entity's Audit log section, as audSection turns every data-ev into data-aev there, a block
  // or referrer opens its zoom card in the chain view, as one in the Chain view does
  // filtered: the read is narrowed by a filter (an entity's Audit log by its object), so a missing subject is first hidden
  // by the filters, which the reader can clear, before it is outside the window the read stopped at
  let { o, max = 8, window = false, mini = false, filtered = false }: { o: ChainObj; max?: number; window?: boolean; mini?: boolean; filtered?: boolean } = $props();
  const outside = $derived(window && !filtered);
  const ROW = 4;
  const ver = (x: AuditEvent) => audVer(x) || short(x.digest);
  const of = (r: AuditEvent) => (r.dangling ? null : o.subj.find((x) => x.digest === r.subject) ?? null);
  // every click on an event opens its zoom card, from a chain in the chain view (#600 M15l): a section's mini chain too
  const zoom = (e: AuditEvent) => withQ('#/audit', { view: 'chain', focus: e.digest });
  const R = $derived.by(() => { const shown = o.subj.slice(-max); const rows: AuditEvent[][] = []; for (let i = 0; i < shown.length; i += ROW) rows.push(shown.slice(i, i + ROW)); return { shown, off: o.subj.length - shown.length, rows }; });
  const orphans = $derived(o.refs.filter((r) => !of(r)));
  // Dangling is the server's real-break check only, the one the problem count reads (flow audit B13): a subject a filter
  // hides or the read stopped before is not shown, never dangling
  const ghosts = $derived<[AuditEvent[], string, string][]>([[orphans.filter((r) => r.dangling), 'Dangling', 'Dangling referrers'], [orphans.filter((r) => !r.dangling), 'Subject not shown', 'Referrers whose subject is not shown']]);
</script>

{#snippet ref(r: AuditEvent)}<li><button type="button" class="ch-ref{untrustedSigner(r.verdict) || r.dangling ? ' ch-prob' : ''}" data-chref="1" data-chz={(r).digest} onclick={() => (location.hash = zoom(r))} data-ev={r.digest}><span class="tag">{r.action ? actWord(r.action) : kindWord(r.kind)}</span><span class="more" title={r.actor}>{actorShort(r.actor)}</span><code class="mono more">{short(r.digest)}</code>{#if untrustedSigner(r.verdict)}<span class="more"><span class="g g-warn" aria-hidden="true">▲</span> signer not trusted</span>{/if}</button></li>{/snippet}
<section class="ch-o" aria-labelledby="cho-{o.k}"><h3 class="h4" id="cho-{o.k}">{o.name} <span class="more">{o.kind || 'referrers'} · {o.reg} · {heldSaid(heldFigure('chain.subjects', o.subj))}, {heldSaid(heldFigure('chain.referrers', o.refs))}</span></h3>
  {#if R.off}<p class="more">{R.off} earlier revisions; open the object to see them all.</p>{/if}{#each R.rows as row, ri (ri)}<ol class="ch-row">{#if ri}<li class="ch-cont more" aria-hidden="true">↳ continued</li>{/if}{#each row as e, j (e.digest)}{@const gi = ri * ROW + j}{@const prev = gi ? R.shown[gi - 1] : o.subj[R.off - 1]}{@const bad = badSignature(e.verdict)}{@const cb = chainBadge(e.verdict)}<li class="ch-b{bad ? ' broken' : ''}">{#if prev}<span class="ch-link" title="refers to {prev.digest}"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1"/><path d="M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1"/></svg><code class="mono">{short(prev.digest)}</code></span>{/if}
    <button type="button" class="ch-blk{bad || unsignedBlock(e.verdict) ? ' ch-prob' : ''}" data-chz={(e).digest} onclick={() => (location.hash = zoom(e))} data-ev={e.digest}><b>{o.name}@{ver(e)}</b><span class="more">{actWord(e.action)} · {audWhen(e.time)}</span><span class="more ch-who" title={e.actor}>{actorShort(e.actor)}</span><code class="mono ch-d" title={e.digest}>{short(e.digest)}</code>{#if !prev}<span class="tag ch-gen">first revision</span>{/if}{#if cb.tag}<span class="tag {cb.tag.tone}" data-ch-verified={cb.tag.signedOk ? '' : undefined}>{cb.tag.word}</span>{/if}{#if cb.brk}<span class="ch-br"><span class="g g-{cb.brk.tone}" aria-hidden="true">{cb.brk.glyph}</span> {cb.brk.word}</span>{/if}</button>
    <ul class="ch-refs" aria-label="Referrers of {o.name}@{ver(e)}">{#each o.refs.filter((r) => of(r) === e).filter((r, i, A) => untrustedSigner(r.verdict) || i >= A.length - 3) as r (r.digest)}{@render ref(r)}{/each}</ul></li>{/each}{#if ri < R.rows.length - 1}<li class="ch-cont more" aria-hidden="true">continues ↵</li>{/if}</ol>{/each}{#each ghosts as [rs, lbl, aria] (lbl)}{#if rs.length}<ol class="ch-row{lbl === 'Dangling' ? ' ch-dangling' : ' ch-unseen'}" aria-label={aria}><li class="ch-cont more">{lbl}</li>{#each rs as r (r.digest)}<li class="ch-b ghost{r.dangling ? '' : ' hid'}"><span class="ch-link ghost-l" aria-hidden="true">┄</span><button type="button" class="ch-blk ch-ghost{r.dangling ? ' ch-prob' : ''}" data-chz={(r).digest} onclick={() => (location.hash = zoom(r))} data-ev={r.digest}><b>{r.dangling ? 'missing subject' : outside ? 'subject outside this view' : 'subject hidden by the filters'}</b><code class="mono ch-d" title={r.subject}>{short(r.subject ?? '')}</code>{#if r.dangling}<span class="ch-br"><span class="g g-err" aria-hidden="true">✕</span> the subject is not in its repository (deleted or never pushed)</span>{:else if outside}<span class="more">it exists; this view reads only the newest events</span>{:else}<span class="more">it exists; clear a filter to see it</span>{/if}</button><ul class="ch-refs">{@render ref(r)}</ul></li>{/each}</ol>{/if}{/each}</section>
