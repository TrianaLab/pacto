<script lang="ts">
  // Ago (text diet, 2026-12-29): a time drawn as a person reads it at a glance, "7 weeks ago", with its full stamp and zone
  // in its title (its accessible description) and its datetime. An absolute stamp is shown only in a tooltip or a history table
  // (e2e-functional/text-budget.mjs, rule stamp).
  import { localStamp, tzLabel } from './kit.ts';
  import { sinceText } from '../../lib/format.ts';
  let { at, pre = '' }: { at?: string | null; pre?: string } = $props();
  const stamp = $derived(at ? `${localStamp(at)} ${tzLabel()}` : '');
</script>

{#if at}<time class="ago" datetime={at} title={stamp}>{pre}{sinceText(at)}</time>{/if}
