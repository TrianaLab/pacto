<script lang="ts">
  // The mockup's homeNow(): what moves right now (the delivery in-flight tally) and the three newest changes of the
  // feed. A host without delivery or a feed says so; it never reads as nothing moving.
  import type { HomeExtra } from '../../data/api/home.ts';
  import { localStamp } from '../../kit/kit.ts';
  let { inflight, now }: Pick<HomeExtra, 'inflight' | 'now'> = $props();
</script>

<section class="card home-now" id="home-now" aria-labelledby="hn-h"><h2 class="h4" id="hn-h">Now <span class="more">live</span></h2>{#if inflight}<p class="lm-sum"><span><span class="g g-run" aria-hidden="true">→</span>{inflight.moving} moving</span><span><span class="g g-wait" aria-hidden="true">⧗</span>{inflight.atGate} at a gate</span><span><span class="g g-warn" aria-hidden="true">▲</span>{inflight.held} held</span><a href="#/delivery" data-jump="me-queue wfy"><b>{inflight.needYou} need you</b></a>{#if !inflight.complete}<span class="more">Pacto's delivery view is partial, so more may be moving.</span>{/if}</p>{:else}<p class="lm-sum more">Pacto reads no delivery engine here, so what is moving is unknown.</p>{/if}{#if now?.length}<ul class="rows hn-feed">{#each now as h, i (i)}<li><span class="t1"><a href={h.href}>{h.text}</a></span><span class="r more"><time datetime={h.at}>{localStamp(h.at).slice(11)}</time></span></li>{/each}</ul>{:else if now}<p class="more">Nothing changed in the last 24 hours.</p>{:else}<p class="more">The change feed did not answer, so recent changes are unknown.</p>{/if}<a class="more" href="#/delivery">Open Delivery</a></section>
