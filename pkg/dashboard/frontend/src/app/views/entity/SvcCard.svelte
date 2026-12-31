<script lang="ts">
  import { glyphOf, is } from '../../data/states.ts';
  // svcCard: one service of a team as a card, its state glyph, name and domain. The name is the card's link, stretched over
  // the card; the glyph of a service with a problem sits beside it, never inside it, so it is the explain-cause mark that
  // opens its cause (kit/post.ts markProblems; marks.inlink.arch.test.ts)
  import { detailHref } from '../../kit/kit.ts';
  // dom: its domain is said unless the group it stands in already names it (text diet, 2026-12-29)
  let { v, dom = true }: { v: { name: string; state: string; domain: string }; dom?: boolean } = $props();
</script>

<div class="scard s2-{v.state}" data-ent="svc:{v.name}"><span class="sc-h"><span class="g g-{v.state}" data-drill={is('service.state', v.state, 'problem') ? `gap:${v.name}` : undefined}>{glyphOf(v.state, '?')}</span><a class="sc-a" href={detailHref('svc', v.name)}><b><bdi>{v.name}</bdi></b></a>{#if dom}<span class="more">{v.domain}</span>{/if}</span></div>
