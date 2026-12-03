<script lang="ts">
  // The mockup's meLine(): one line saying how many things need you across your services, as of the poll.
  import { plural, asOfText } from '../../kit/kit.ts';
  let { n, services, asOf }: { n: number; services: number; asOf: string } = $props();
</script>

<p class="meline{n ? ' ml-warn' : ''}">{n ? `${plural(n, 'thing')} need you` : 'Nothing needs you'} across your {plural(services, 'service')} <span class="more">· as of <span class="asof-t">{asOfText(asOf)}</span></span></p>
