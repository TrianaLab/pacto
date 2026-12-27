<script lang="ts">
  import { glyphOf, is } from '../../data/states.ts';
  // svcCard: one service of a team as a card, its state glyph, name and domain.
  import { detailHref } from '../../kit/kit.ts';
  let { v }: { v: { name: string; state: string; domain: string } } = $props();
</script>

<a class="scard s2-{v.state}" href={detailHref('svc', v.name)} data-ent="svc:{v.name}"><span class="sc-h"><span class="g g-{v.state}" data-drill={is('service.state', v.state, 'problem') ? `gap:${v.name}` : undefined}>{glyphOf(v.state, '?')}</span><b><bdi>{v.name}</bdi></b><span class="more">{v.domain}</span></span></a>
