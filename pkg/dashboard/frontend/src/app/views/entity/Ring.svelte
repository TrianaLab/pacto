<script lang="ts">
  import { plural } from '../../kit/kit.ts';
  // The mockup's ring(): equal segments, one per contract section, toned by its state.
  let { parts }: { parts: [string, string][] } = $props();
  const R = 46, C = 2 * Math.PI * R;
  const seg = $derived(C / Math.max(1, parts.length));
  const n = $derived(parts.filter((p) => p[1] === 'declared').length);
</script>

<svg class="ring" viewBox="0 0 120 120" role="img" aria-label="{n} of {plural(parts.length, 'section')} declared"><g transform="rotate(-90 60 60)">{#each parts as [k, s], i (k)}<circle cx="60" cy="60" r={R} fill="none" stroke={s === 'declared' ? 'var(--c-ok)' : s === 'missing' ? 'var(--c-warn)' : 'var(--c-neutral)'} stroke-width="14" stroke-dasharray="{seg - 3} {C - seg + 3}" stroke-dashoffset={-i * seg} stroke-opacity={s === 'inferred only' ? '.45' : undefined}><title>{k}: {s}</title></circle>{/each}</g><text x="60" y="66" text-anchor="middle" font-size="22" font-weight="700" style="fill:var(--c-text);font-family:var(--font-display)">{Math.round((n / Math.max(1, parts.length)) * 100)}%</text></svg>
