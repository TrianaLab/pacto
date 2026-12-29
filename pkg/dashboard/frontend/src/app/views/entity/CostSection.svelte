<script lang="ts">
  // costSection: where what a service or an offering costs is counted. Cost's one home is Metrics' Cost lens (one figure, one
  // place, 2026-12-29): every other surface links there with no number, so a spend read twice never reads two amounts.
  import { withQ } from '../../kit/kit.ts';
  let { scope, by }: { scope: string; by: 'service' | 'offering' } = $props();
</script>

<section class="sec cost-sec" aria-labelledby="cost-h-{scope}"><h2 class="h4" id="cost-h-{scope}">Cost</h2><p class="more" data-cost-home={by}><a href={withQ('#/metrics', { lens: 'cost', by })}>See what {scope} costs in Metrics</a></p></section>
