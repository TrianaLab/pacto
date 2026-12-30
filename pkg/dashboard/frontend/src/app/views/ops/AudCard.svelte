<script lang="ts">
  import type { FactRow } from '../../data/fact.svelte.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { referrersOf } from '../../data/ax/events.ts';
import { trustedPublisher, signerSaid } from '../../data/facts.ts';
  import { verifyAudit, readAuditWide, sameDecision } from '../../data/ax/reads.ts';
  // audCard() with audNeighbours() and audZoomRefs(): one event zoomed in, its signature, what it refers to
  // and what refers to it, read from the log. Verify again asks the server to check the signature now.
  import Sw from '../../kit/Sw.svelte';
  import Term from '../../kit/Term.svelte';
  import { withQ, q as addressQuery } from '../../kit/kit.ts';
  import Identifier from '../../kit/Identifier.svelte';
  import { backOf } from '../../kit/drill.ts';
  import { recordHref } from '../../data/ax/events.ts';
  import { audWhen, actorShort, audKind, kindWord, audObjHref, audSigOf, audRetireOf, audSupersededBy, type AuditEvent, audVer } from './ops.ts';
  import { audOutcome } from '../../data/ax/reads.ts';
  import Act from '../../kit/Act.svelte';
  let { e, wide, chainZ }: { e: AuditEvent; wide: AuditEvent[]; chainZ: boolean } = $props();
  // R6-16 (RC33): a record opened from an object's section offers the way back to that object, by its name
  const backTo = $derived(backOf(addressQuery()));
  // the revision a person reads: the server's label (a version, empty when none is named: the object's name alone), never a digest
  const ver = (x: AuditEvent) => x.label;
  const name = (x: AuditEvent) => x.object || x.repository;
  // RC12: the referrers listed are the served registry.referrers rows, the answer the heading counts
  const RF = $derived(fact('registry.referrers', { object: e.digest }));
  // RC12: the chain and the zoomed referrers are pages of the served registry.referrers rows (kit/FactList), each dressed
  // by the wide read's event of that digest
  const refOf = (row: FactRow) => referrersOf([row], wide)[0];
  const subj = $derived(e.subject ? wide.find((x) => x.digest === e.subject) : undefined);
  // the object's revisions (artifacts that refer to nothing) in time order, for the chain zoom's earlier and later
  const revs = $derived(wide.filter((x) => !x.subject && x.repository === e.repository && x.registry === e.registry && x.object === e.object).sort((a, b) => a.time.localeCompare(b.time)));
  const at = $derived(revs.indexOf(subj ?? e));
  let checked = $state<[string, string] | null>(null);
  let busy = $state(false);
  async function verify() {
    busy = true;
    try {
      const v = await verifyAudit(e);
      const s = audSigOf({ ...e, verdict: v.verdict, dangling: !v.present });
      checked = [s[0], `${s[1]} · checked again just now${v.why ? ': ' + v.why : ''}`];
    } catch (err) {
      checked = ['unknown', `Pacto could not check it again: ${(err as Error).message}`];
    } finally {
      busy = false;
    }
  }
  const sig = $derived(checked ?? audSigOf(e));
  const retire = $derived(audRetireOf(e));
  // the newer record about the same subject, from the object's own whole log (below): the chain keeps the page's scope and
  // filters (R8-14), the card still names what superseded this record
  let own = $state<AuditEvent[] | null>(null);
  const newer = $derived(audSupersededBy(e, own ?? wide));
  // the zoom opens where the reader is: the card's heading takes focus and comes into view
  // only a new event moves the reader: a live refresh hands the same event in a new object, and the page stays where it is
  let h: HTMLElement;
  let shown = '';
  $effect(() => {
    if (e.digest === shown) return;
    shown = e.digest;
    h.focus({ preventScroll: true });
    const card = h.closest('.mt-card')!;
    const top = Math.max(0, document.querySelector('header.topbar')?.getBoundingClientRect().bottom || 56) + 12;
    const r = card.getBoundingClientRect();
    if (r.top < top || r.top > innerHeight - 80) scrollTo?.({ top: scrollY + r.top - top, behavior: matchMedia?.('(prefers-reduced-motion: reduce)')?.matches ? 'auto' : 'smooth' });
  });
  // the decision records on the same version, read over the object's whole log so a filter (Action: promoted) never hides
  // the approval behind a promotion (U38)
  let decided = $state<AuditEvent[]>([]);
  $effect(() => {
    const x = e; decided = sameDecision(x, wide); own = null;
    if (!x.object) return;
    readAuditWide({ object: [x.object] }).then((p) => { if (x !== e) return; own = p.events ?? []; if (x.subject && /vnd\.pacto\.decision/.test(x.kind)) decided = sameDecision(x, own); }, () => { /* the filtered page's records stay */ });
  });
  const zoom = (x: AuditEvent) => recordHref(x.digest, undefined, { chain: true });
</script>

<section class="mt-card" aria-labelledby="mtc-h">{#if backTo}<a class="btn sm mt-close" href={backTo.href} data-mup="1" data-aud-back>Back to {backTo.label}</a>{:else}<a class="btn sm mt-close" href={withQ('#/audit', { focus: '' })} data-mup="1" aria-label="Back to the {chainZ ? 'chain' : 'log'}">← {chainZ ? 'Chain' : 'Log'}</a>{/if}{#if chainZ}<div class="ch-nbs">{#if at > 0}<button type="button" class="ch-nb prev" data-chz={(revs[at - 1]).digest} onclick={() => (location.hash = zoom(revs[at - 1]))} aria-label="Earlier revision {name(revs[at - 1])} {ver(revs[at - 1])}">← {ver(revs[at - 1])}</button>{/if}{#if subj}<button type="button" class="ch-nb up" data-chz={subj.digest} onclick={() => (location.hash = zoom(subj!))}>↑ {name(subj)} {ver(subj)}</button>{/if}{#if at >= 0 && at < revs.length - 1}<button type="button" class="ch-nb next" data-chz={(revs[at + 1]).digest} onclick={() => (location.hash = zoom(revs[at + 1]))} aria-label="Later revision {name(revs[at + 1])} {ver(revs[at + 1])}">{ver(revs[at + 1])} →</button>{/if}</div>{/if}<h2 bind:this={h} class="h4 mt-ch" id="mtc-h" tabindex="-1">{name(e)} {ver(e)} <span class="more">{e.words}{#if e.acceptedSaid}<span data-accepted={e.accepted?.length ?? 0}>{', '}{e.acceptedSaid}</span>{/if}{#if audOutcome(e)}<span data-outcome={e.outcome}>{', then '}{audOutcome(e)}</span>{/if} · {audWhen(e.time)}</span></h2>
  <p class="aud-vs" id="aud-vs" role="status"><Sw status={sig[0]} word={sig[1]} /></p>
  <ol class="aud-chain" aria-label="Chain of attached records"><li><b>{audKind(e)}</b> <span class="more">{name(e)} {ver(e)}</span><span class="mono more">{e.kind}</span><Identifier full={e.digest} cls="aud-dig" /></li></ol><FactList k="registry.referrers" at={{ object: e.digest }} page="acp" label="Referrer chain" tag="ol" cls="aud-chain">{#snippet row(row)}{@const r = refOf(row)}<li><b>{audKind(r)}</b> <span class="more">{r.words || kindWord(r.kind)} by {actorShort(r.actor)}</span><span class="mono more">{r.kind}</span><Identifier full={r.digest} cls="aud-dig" /></li>{/snippet}</FactList>
  {#if chainZ && RF.state === 'known' && RF.total}<h3 class="h4">Attached records <span class="more" {...figAttrs('registry.referrers', e.digest)}><FactFig f={RF} /></span></h3><FactList k="registry.referrers" at={{ object: e.digest }} per={8} page="azp" label="Referrers" cls="ch-refs ch-zrefs">{#snippet row(row)}{@const r = refOf(row)}<li><button type="button" class="ch-ref" data-chz={(r).digest} title="Digest {r.digest}" onclick={() => (location.hash = zoom(r))}><span class="tag">{r.words || kindWord(r.kind)}</span><span class="more">{actorShort(r.actor)}</span></button></li>{/snippet}</FactList>{/if}<dl class="kv aud-kv"><dt><Term k="digest" text="digest" /></dt><dd><Identifier full={e.digest} cls="aud-dig" /></dd>{#if newer}<dt>superseded by</dt><dd><a data-audnewer={newer.digest} href={zoom(newer)} title="Digest {newer.digest}">the newer {kindWord(newer.kind)}</a> <span class="more">about the same subject, {audWhen(newer.time)}; both stay in the registry</span></dd>{/if}{#if e.subject}<dt>refers to</dt><dd><Identifier full={e.subject} cls="aud-dig" />{#if e.dangling}{' '}<span class="ch-br">missing: not in this registry</span>{/if}</dd>{/if}<dt>actor</dt><dd>{e.actor || 'Unknown'}</dd><dt>time</dt><dd>{audWhen(e.time)}</dd><dt>signer</dt><dd>{#if signerSaid(e.verdict) === 'none'}none: no signature attached{:else if signerSaid(e.verdict) === 'named'}<span class="mono">{actorShort(e.actor).replace(/^agent:/, '')}</span>{:else}Unknown{/if}</dd><dt>trusted publisher</dt><dd>{trustedPublisher(e.verdict)}</dd><dt>registry</dt><dd><Identifier full="{e.registry}/{e.repository}" /></dd></dl>
  {#if decided.length}<h3 class="h4">The same decision <span class="more">on {name(e)} {audVer(subj ?? e) || 'this version'}</span></h3><ul class="rows aud-dec">{#each decided as d (d.digest)}<li data-aud-dec={d.action}><a class="t1" href={recordHref(d.digest)}><b>{actorShort(d.actor)}</b> {d.words}{d.environment ? ` into ${d.environment}` : ''}</a><span class="s">{audWhen(d.time)}</span></li>{/each}</ul>{/if}
  <!-- R17-24 (RC33): a promotion says who approved it, or that nobody had to: the Stage took it on its own -->
  {#if /^promot/.test(e.action ?? '') && !e.subject && !decided.some((d) => /^approv/.test(d.action ?? ''))}<p class="more" data-aud-noapproval>No person approved it: the Stage took it on its own, as its level allows.</p>{/if}
  <div class="actions"><Act action="local" class="btn primary" data-aud-verify={e.digest} {busy} onclick={verify}>Verify again</Act><a class="btn" href={audObjHref(e)}>Open {name(e)}</a>{#if retire}<a class="btn" data-audretire={e.digest} href={retire[1]}>{retire[0]}</a>{/if}</div></section>
