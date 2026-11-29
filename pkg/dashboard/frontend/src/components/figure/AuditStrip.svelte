<script>
  // The Audit log's volume strip (#600 P31b): one bar per day, drawn inside the shared
  // RangeSelector, which owns the handles and the keyboard. Each bar carries its day
  // and count in words.
  import { formatCount, countOf } from '../../lib/format.ts';
  import { formatDate } from '../../lib/dateFormat.ts';

  /** @type {{ days: { day: number, count: number }[], peak: number }} */
  let { days, peak } = $props();
</script>

<svg class="aud-strip" viewBox="0 0 {days.length * 10} 60" preserveAspectRatio="none" role="img"
  aria-label="Events per day for the last {days.length} days; {formatCount(days.reduce((n, d) => n + d.count, 0))} in all">
  {#each days as d, i (d.day)}
    <rect x={i * 10 + 1} y={60 - (d.count / peak) * 56} width="8" height={(d.count / peak) * 56}><title>{formatDate(new Date(d.day).toISOString())}: {countOf(d.count, 'event')}</title></rect>
  {/each}
</svg>

<style>
  .aud-strip { display: block; inline-size: 100%; block-size: 60px; }
  .aud-strip rect { fill: var(--c-accent); }
</style>
