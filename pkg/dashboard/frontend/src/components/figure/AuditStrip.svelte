<script>
  // The Audit log's volume strip (#600 P31b): one bar per day, stacked by action group,
  // drawn inside the shared RangeSelector, which owns the handles and the keyboard. Each
  // bar carries its day and its count per group in words.
  import { formatCount, countOf } from '../../lib/format.ts';
  import { formatDate } from '../../lib/dateFormat.ts';
  import { ACTION_GROUPS } from '../../lib/audit.ts';

  /** @type {{ days: import('../../lib/audit.ts').StripDay[], peak: number }} */
  let { days, peak } = $props();
  const segs = (d) => {
    let y = 60;
    return d.groups.map((n, k) => { const h = (n / peak) * 56; y -= h; return { k, n, y, h }; }).filter((s) => s.n);
  };
  const words = (d) => [`${formatDate(new Date(d.day).toISOString())}: ${countOf(d.count, 'event')}`,
    ...d.groups.flatMap((n, k) => (n ? [`${formatCount(n)} ${ACTION_GROUPS[k].label}`] : []))].join('; ');
</script>

<svg class="aud-strip" viewBox="0 0 {days.length * 10} 60" preserveAspectRatio="none" role="img"
  aria-label="Events per day for the last {days.length} days, stacked by action; {formatCount(days.reduce((n, d) => n + d.count, 0))} in all">
  {#each days as d, i (d.day)}
    <g><title>{words(d)}</title>
      {#each segs(d) as s (s.k)}<rect class="t-{ACTION_GROUPS[s.k].tone}" x={i * 10 + 1} y={s.y} width="8" height={s.h} />{/each}
    </g>
  {/each}
</svg>

<style>
  .aud-strip { display: block; inline-size: 100%; block-size: 60px; }
  .aud-strip rect { fill: var(--tone-c, var(--c-text-3)); }
  .t-ok { --tone-c: var(--c-ok); }
  .t-warn { --tone-c: var(--c-warn); }
  .t-err { --tone-c: var(--c-err); }
  .t-info { --tone-c: var(--c-info); }
</style>
