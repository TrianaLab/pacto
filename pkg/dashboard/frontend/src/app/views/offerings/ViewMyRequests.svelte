<script lang="ts">
  import Empty from '../../kit/Empty.svelte';
  // #/offerings/requests (round 3 W19, RC49): the one page of the goal "follow what I requested": every offering the
  // reader's services asked for, where it stands, each opening its request's page. Offerings, the palette and a data box
  // link here (data/goals.ts).
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import { toneGlyph } from '../../kit/kit.ts';
  import type { MyRequest } from '../../data/api/offerings.ts';
  let { list }: { list: MyRequest[] | null } = $props();
</script>

<Crumb parts={[['Offerings', '#/offerings'], ['Your requests']]} />
<PageHeader title="Your requests" />
<p class="purpose">Everything your services asked for, and where each one stands.</p>
{#if list === null}<p class="callout warn" role="status">Pacto could not read your services, so your requests are unknown. <a href="#/build/path/sources">See which sources did not answer</a></p>
{:else if !list.length}<Empty title="No request yet" why="Pick an offering to add to one of your services." act={{ label: 'Browse offerings', href: '#/offerings' }} />
{:else}<ul class="rows" data-my-requests={list.length}>{#each list as r (r.svc + r.name)}<li><span class="g g-{r.tone}" aria-hidden="true">{toneGlyph(r.tone)}</span> <a class="t1" href={r.href}>{r.svc}: {r.name}</a> <span class="more" data-state-of="request:{r.svc}/{r.offering}" data-state-word={r.status.split(', step ')[0]}>{r.offering} · {r.status}</span></li>{/each}</ul>{/if}
