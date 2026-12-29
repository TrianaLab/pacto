<script lang="ts">
  import Ago from './Ago.svelte';
  import { draftOfRow } from '../data/factRows.ts';
  import { objRef, actMay, when } from './acting.ts';
  import FactFig from './FactFig.svelte';
  import FactList from './FactList.svelte';
  import Act from './Act.svelte';
  // Pending drafts (#600 M15l, services P8): the drafts an agent planned for this object, beside it, with the same Review
  // and publish and Withdraw that Delivery's Needs you offers (the acting kit's draft-publish: and draft-withdraw:). A draft
  // row in Needs you opens this page, so the page names it. kind and name pick the object's drafts; build lists every kind
  // no entity page has (Build's); page lists the kinds a page with no object of its own owns (Settings, Data sources). Nothing pending draws nothing; a read that fails draws nothing either (the drafts are
  // then unknown, never "none pending"), and only Needs you lists what a view hides, as a count.
  import { readPending, pendingAt, localAt, draftObject, draftTitle, draftCredit, draftChanges, type PendingDraft } from '../data/builder/drafts.ts';
  import { draftDue } from '../data/draftWords.ts';
  import { watch as watchDrafts } from '../data/draftStore.ts';
  import { openDialog } from '../ui.svelte.ts';
  import Deltas from './Deltas.svelte';
  import type { Delta } from '../data/changeFlow.ts';
  import { live } from '../../lib/live.svelte.ts';
  import { actorWord } from '../../lib/format.ts';
  import { localStamp, localStampAt, plural } from './kit.ts';
  import { W, sentenceOf } from './words.ts';
  import { figAttrs } from '../data/figures.ts';
  import { fact } from '../data/facts.registry.ts';
  import { removeDraft } from '../data/facts.ts';
  // cold test 13 C26: a draft is named by its title alone, never by its id, which the person has no use for
  // cold test 15 M13: a draft the person may not publish offers no Review and publish at all, never a disabled one: the line
  // under it says who decides it and why
  const up = (x: string) => x[0].toUpperCase() + x.slice(1);
  let { kind = '', name = '', build = false, page = '' }: { kind?: string; name?: string; build?: boolean; page?: string } = $props();
  let ans = $state<Awaited<ReturnType<typeof readPending>>>(null);
  $effect(() => { void live.tick; let on = true; void readPending().then((a) => { if (on) ans = a; }); return () => { on = false; }; });
  // R7-09 (RC46): which drafts this page lists and how many, from the one selector (Build lists every build-area proposal)
  // R8-06 (RC46): the drafts in this browser not sent yet, for this object (or Build's new services), read again on every
  // change of the one draft store: leaving the builder with changes shows them here, and a send takes them away
  let gen = $state(0);
  $effect(() => watchDrafts(() => gen++));
  const local = $derived.by(() => { void gen; void live.tick; return localAt({ kind, name, build, page }); });
  // R9-10 (RC46): the one pending fact: its count is its rows, local drafts included, and what it does not list is named
  const at = $derived.by(() => { void gen; return pendingAt(ans, { kind, name, build, page }, local); });
  // R14-08 (RC46): the figure heads exactly the rows the served drafts.pending counts (the server's drafts); this tab's
  // sends the server holds no draft for yet (filed) are named apart, on their way, never under a figure that leaves them out
  // RC12: the list under the figure is the served drafts.pending rows ('<id> <kind> <name>'); the drafts read dresses
  // each row it holds (its author, its expiry, its actions)
  const mine = $derived(at?.rows ?? []);
  const sent = $derived(at?.filed ?? []);
  // R14-03 (RC02): Withdraw is asked of the draft's author (by), and a person who may not withdraw it is offered none at
  // all, never a disabled control: the line under the row says whose it is
  const withdrawOf = (d: PendingDraft) => ({ act: `draft-withdraw:${d.id}`, ref: objRef(d.kind, d.name ?? ''), by: d.author });
  // RC85: loading is said as loading (never a Withdraw offered before the answer lands, never a refusal)
  const withdrawMay = (d: PendingDraft) => actMay(`draft-withdraw:${d.id}`, objRef(d.kind, d.name ?? ''), { by: d.author });
  // RC46: the heading is the served drafts.pending over this page's scope, the answer every other draft figure reads
  const SFat = $derived({ object: draftObject({ kind, name, build, page }) });
  const SF = $derived(fact('drafts.pending', SFat));
  const hid = $derived(kind || (build ? 'build' : page.replace(/\W/g, '')));
  // cold test 14 B1: See the changes opens what the draft changes against the published revision, field by field, the same
  // planDeltas the review dialog shows, for the person who proposed it and the one who reviews it alike
  let open = $state<{ title: string; deltas: Delta[] | null; code: string; refused: string }>({ title: '', deltas: null, code: '', refused: '' });
  function see(d: PendingDraft) {
    open = { title: draftTitle(d), deltas: null, code: '', refused: '' };
    openDialog({ kind: 'custom', label: open.title, body: changes });
    void draftChanges(d.id).then((c) => { if (open.title === draftTitle(d)) open = { ...open, ...c }; });
  }
</script>

<!-- R12-06 (RC46): every figure heads exactly the rows it counts. The served drafts.pending figure heads the proposals the
     server holds (mine); this browser's drafts not sent yet are listed under their own heading with no figure, so a count
     never sits above a row it does not count ("Pending drafts 0" above an unsent draft, "1" above two rows) -->
{#if mine.length || local.length || sent.length}<section class="card pend-drafts" aria-label="{W.pendingDrafts}: {kind} {name}"><!-- named after its object: a list of several (the catalog's interfaces) holds one landmark each, never two alike -->
  {#if local.length}<h2 class="h4" id="pd-l-{hid}" data-pd-local-h>Your changes, not sent yet</h2><ul class="rows" data-pd-local>{#each local as l (l.key)}<li data-draft-local={l.key}><span class="t1">{l.title}</span><span class="r"><a class="btn sm primary" href={l.href} data-draft-continue={l.key}>Continue</a> <button type="button" class="btn sm" data-draft-discard={l.key} onclick={() => removeDraft(l.key, l.title.replace(/, not (sent|published) yet$/, ''))}>{W.discardDraft}</button></span><span class="s">Kept in this browser since {localStampAt(l.at)}: nobody else sees it until you send it</span></li>{/each}</ul>{/if}
  {#if mine.length}<h2 class="h4" id="pd-h-{hid}">{W.pendingDrafts} <span class="more" data-pd-count={SF.state === 'known' ? SF.total : SF.state} {...figAttrs('drafts.pending', at?.scope ?? hid)}><FactFig f={SF} bare /></span></h2>
  <FactList k="drafts.pending" at={SFat} per={8} page="pdp" label="drafts waiting here">{#snippet row(row)}{@const { id: rid, kind: rkind, name: rnm } = draftOfRow(row)}{@const d = mine.find((x) => x.id === rid)}{#if !d}<li data-draft={rid}><span class="t1">{rkind} {rnm}</span><span class="s">a proposal waiting for a person; it is not read back on this page yet</span></li>{:else}{@const wd = when(withdrawMay(d), { loading: (l) => l, allowed: 'withdraw', refused: '' })}<li data-draft={d.id}><span class="t1">{draftTitle(d)}</span><span class="r"><button type="button" class="btn sm" data-draft-see={d.id} onclick={() => see(d)}>See the changes</button> {#if !d.notPublishable}<Act action={{ act: `draft-publish:${d.id}`, ref: objRef(d.kind, d.name ?? '') }} class="btn sm primary" whyId="pd-act-{d.id}">Review and publish</Act> {/if}<!-- R11-16: one reason and one ask per draft row, never "Ask for access" twice -->{#if wd === 'withdraw'}<Act action={withdrawOf(d)} class="btn sm" whyId="pd-act-{d.id}" whyShared={!d.notPublishable}>Withdraw</Act>{:else if wd}<span class="visually-hidden" data-pd-reading>{wd.why}</span>{/if}</span><!-- text diet: who planned it and when it lapses sit in the row's tooltip; the row says only that an agent drafted it -->
<span class="s" title="{up(actorWord(draftCredit(d)))}, not published yet; {draftDue(d, localStamp(d.expiresAt))}">{d.actorClass === 'agent' ? 'an agent\'s draft' : 'a draft'} · lapses <Ago at={d.expiresAt} /></span>{#if d.notPublishable}<span class="s" id="pd-why-{d.id}" data-not-publishable>{sentenceOf(d.notPublishable)}</span>{/if}</li>{/if}{/snippet}</FactList>
  {#if build && SF.state === 'known' && SF.total > 8}<p {...figAttrs('drafts.pending', at?.scope ?? hid)} class="more"><FactFig f={SF} /> waiting here; Needs you lists them too.</p>{/if}{/if}
  {#if sent.length}<h2 class="h4" data-pd-sent-h>Sent, on their way</h2><ul class="rows" data-pd-sent>{#each sent as d (d.id)}<li data-draft-sent={d.id}><span class="t1">{draftTitle(d)}</span><span class="s" data-draft-filed>Sent {localStampAt(Date.parse(d.createdAt))}: a proposal, not published until it is accepted{d.notPublishable ? `; ${d.notPublishable}` : ''}</span></li>{/each}</ul>{/if}
  <!-- R10-07 (RC46): a draft of another object is named and linked, never counted here -->
  {#if at?.elsewhere.length}<p class="more" data-pd-elsewhere>Elsewhere: {#each at.elsewhere.slice(0, 5) as x, i (x.key)}{i ? ', ' : ''}<a href={x.href}>{x.title}</a>{/each}{#if at.elsewhere.length > 5}, and more on their own pages{/if}.</p>{/if}</section>{/if}

{#snippet changes()}<h2 tabindex="-1">{open.title}</h2>
  {#if open.deltas === null && !open.refused}<p class="more" role="status">Pacto is planning the draft against what is published…</p>
  {:else if open.refused}<p class="callout warn" role="status" data-draft-refused>Pacto cannot show what this draft changes: {open.refused}</p>
  {:else if open.deltas?.length}<h3 class="h4">What changes</h3><Deltas d={open.deltas} />
  {:else}<p class="more" role="status">The draft changes nothing against what is published.</p>{/if}
  {#if open.code}<details class="md" data-draft-code><summary>Code</summary><pre class="code">{open.code}</pre></details>{/if}
  <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}
