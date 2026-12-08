<script lang="ts">
  // The mockup's audCard() with audNeighbours() and audZoomRefs(): one event zoomed in, its signature, what it refers to
  // and what refers to it, read from the log. Verify again asks the server to check the signature now.
  import Sw from '../../kit/Sw.svelte';
  import Term from '../../kit/Term.svelte';
  import { withQ } from '../../kit/kit.ts';
  import { verifyAudit } from '../../data/api/ops.ts';
  import { audWhen, actorShort, kindWord, audObjHref, audSigOf, audRetireOf, audSupersededBy, type AuditEvent, actWord } from './ops.ts';
  let { e, wide, chainZ }: { e: AuditEvent; wide: AuditEvent[]; chainZ: boolean } = $props();
  const ver = (x: AuditEvent) => x.tags?.[0] ?? x.digest.slice(7, 19);
  const name = (x: AuditEvent) => x.object || x.repository;
  const refs = $derived(wide.filter((x) => x.subject === e.digest));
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
  const newer = $derived(audSupersededBy(e, wide));
  // the zoom opens where the reader is: the card's heading takes focus and comes into view (the mockup's postRender)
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
  const zoom = (x: AuditEvent) => withQ('#/audit', { view: 'chain', focus: x.digest });
</script>

<section class="mt-card" aria-labelledby="mtc-h"><a class="btn sm mt-close" href={withQ('#/audit', { focus: '' })} data-mup="1" aria-label="Back to the {chainZ ? 'chain' : 'log'}">← {chainZ ? 'Chain' : 'Log'}</a>{#if chainZ}<div class="ch-nbs">{#if at > 0}<button type="button" class="ch-nb prev" data-chz={(revs[at - 1]).digest} onclick={() => (location.hash = zoom(revs[at - 1]))} aria-label="Earlier revision {name(revs[at - 1])}@{ver(revs[at - 1])}">← {ver(revs[at - 1])}</button>{/if}{#if subj}<button type="button" class="ch-nb up" data-chz={subj.digest} onclick={() => (location.hash = zoom(subj!))}>↑ {name(subj)}@{ver(subj)}</button>{/if}{#if at >= 0 && at < revs.length - 1}<button type="button" class="ch-nb next" data-chz={(revs[at + 1]).digest} onclick={() => (location.hash = zoom(revs[at + 1]))} aria-label="Later revision {name(revs[at + 1])}@{ver(revs[at + 1])}">{ver(revs[at + 1])} →</button>{/if}</div>{/if}<h2 bind:this={h} class="h4 mt-ch" id="mtc-h" tabindex="-1">{name(e)}@{ver(e)} <span class="more">{actWord(e.action)} · {audWhen(e.time)}</span></h2>
  <p class="aud-vs" id="aud-vs" role="status"><Sw status={sig[0]} word={sig[1]} /></p>
  <ol class="aud-chain" aria-label="Referrer chain"><li><b>{kindWord(e.kind)}</b> <span class="more">{name(e)}@{ver(e)}</span><span class="mono more">{e.kind}</span><span class="mono aud-dig">{e.digest}</span></li>{#each refs as r (r.digest)}<li><b>{kindWord(r.kind)}</b> <span class="more">{actWord(r.action)} by {r.actor || 'unknown'}</span><span class="mono more">{r.kind}</span><span class="mono aud-dig">{r.digest}</span></li>{/each}</ol>
  {#if chainZ && refs.length}<h3 class="h4">Referrers <span class="more">{refs.length}</span></h3><ul class="ch-refs ch-zrefs">{#each refs.slice(0, 8) as r (r.digest)}<li><button type="button" class="ch-ref" data-chz={(r).digest} onclick={() => (location.hash = zoom(r))}><span class="tag">{actWord(r.action)}</span><span class="more">{actorShort(r.actor)}</span><span class="mono more">{r.digest.slice(7, 19)}</span></button></li>{/each}</ul>{/if}<dl class="kv aud-kv"><dt><Term k="digest" text="digest" /></dt><dd class="mono aud-dig">{e.digest}</dd>{#if newer}<dt>superseded by</dt><dd><a class="mono aud-dig" data-audnewer={newer.digest} href={zoom(newer)}>{newer.digest}</a> <span class="more">newer {kindWord(newer.kind)} about the same subject, {audWhen(newer.time)} UTC; both stay in the registry</span></dd>{/if}{#if e.subject}<dt>refers to</dt><dd class="mono aud-dig">{e.subject}{#if e.dangling}{' '}<span class="ch-br">missing: not in this registry</span>{/if}</dd>{/if}<dt>actor</dt><dd>{e.actor || 'Unknown'}</dd><dt>time</dt><dd>{audWhen(e.time)} UTC</dd><dt>signer</dt><dd>{#if e.verdict === 'unsigned'}none: no signature referrer{:else if e.verdict === 'verified' || e.verdict === 'untrusted'}<span class="mono">{actorShort(e.actor).replace(/^agent:/, '')}</span>{:else}Unknown{/if}</dd><dt>trusted publisher</dt><dd>{e.verdict === 'verified' ? 'yes' : e.verdict === 'untrusted' ? 'no: this signer is not in the trusted publishers (Settings)' : e.verdict === 'unsigned' ? 'not applicable' : 'Unknown'}</dd><dt>registry</dt><dd>{e.registry}/{e.repository}</dd></dl>
  <div class="actions"><button type="button" class="btn primary" data-aud-verify={e.digest} disabled={busy} onclick={verify}>Verify again</button><a class="btn" href={audObjHref(e)}>Open {name(e)}</a>{#if retire}<a class="btn" data-audretire={e.digest} href={retire[1]}>{retire[0]}</a>{/if}</div></section>
