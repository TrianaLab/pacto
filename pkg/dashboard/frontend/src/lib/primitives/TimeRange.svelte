<script lang="ts">
  // The one time filter (#600 P22b, amendment 26i): presets 1 h, 24 h, 7 d, 30 d, 90 d and
  // All, or a custom from/to. The value is the URL form from lib/timeRange.ts; the caller
  // keeps it in the URL. A RangeSelector on a volume strip writes the same custom value.
  // The from/to fields read and write local time; the value holds UTC.
  import Listbox from './Listbox.svelte';
  import { TIME_PRESETS, timeBounds, customRange } from '../timeRange.ts';

  interface Props {
    value?: string;
    onchange?: (value: string) => void;
    label?: string;
    /** The preset an empty or unreadable value means. */
    fallback?: string;
    testid?: string;
    /** The presets a read can answer; set, it also drops Custom. Every preset by default. */
    presets?: string[];
  }
  let { value = '', onchange, label = 'Time range', fallback = '24h', testid = undefined, presets = undefined }: Props = $props();

  const b = $derived(timeBounds(value, Date.now(), fallback));
  const options = $derived(presets
    ? TIME_PRESETS.filter((p) => presets.includes(p.value)).map((p) => ({ value: p.value, label: p.label }))
    : [...TIME_PRESETS.map((p) => ({ value: p.value, label: p.label })), { value: 'custom', label: 'Custom range' }]);
  const local = (ms?: number) => (ms === undefined ? '' : new Date(ms - new Date(ms).getTimezoneOffset() * 60_000).toISOString().slice(0, 16));
  const parse = (s: string) => (s ? new Date(s).getTime() : undefined);

  function pick(v: string) {
    // Custom starts from the window the reader was looking at.
    if (v === 'custom') onchange?.(customRange(b.from ?? Date.now() - 86_400_000, Date.now()));
    else onchange?.(v);
  }
  function edit(side: 'from' | 'to', s: string) {
    const from = side === 'from' ? parse(s) : b.from;
    const to = side === 'to' ? parse(s) : b.to;
    if (from !== undefined && to !== undefined && from > to) return;
    if (from === undefined && to === undefined) { onchange?.('all'); return; }
    onchange?.(customRange(from, to));
  }
</script>

<span class="tr" data-testid={testid} data-value={value}>
  <Listbox {label} value={b.custom ? 'custom' : (b.preset ?? '')} {options} onchange={pick} />
  {#if b.custom}
    <label class="tr-field"><span>From</span><input type="datetime-local" value={local(b.from)} max={local(b.to)} onchange={(e) => edit('from', e.currentTarget.value)} /></label>
    <label class="tr-field"><span>To</span><input type="datetime-local" value={local(b.to)} min={local(b.from)} onchange={(e) => edit('to', e.currentTarget.value)} /></label>
  {/if}
</span>

<style>
  .tr { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); min-inline-size: 0; max-inline-size: 100%; }
  .tr-field { display: inline-flex; align-items: center; gap: var(--sp-1); color: var(--c-text-2); font-size: var(--text-sm); }
  input {
    min-block-size: var(--touch-min); padding: var(--sp-1) var(--sp-2);
    border: 1px solid var(--c-border); border-radius: var(--radius-sm);
    background: var(--c-surface); color: var(--c-text); font: inherit; font-size: var(--text-sm);
  }
  input:hover { border-color: var(--c-accent-border); }
  input:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
</style>
