<script>
  // The primitive kit (#600 P22b): every shared control in every state it can be drawn
  // in, so e2e/kit.spec.ts can snapshot it and run axe on it. Dev builds only (main.js
  // mounts it for #/__kit when import.meta.env.DEV); production builds leave it out.
  import Listbox from '../lib/primitives/Listbox.svelte';
  import SearchField from '../lib/primitives/SearchField.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import IconButton from '../lib/primitives/IconButton.svelte';
  import TimeRange from '../lib/primitives/TimeRange.svelte';
  import RangeSelector from '../lib/primitives/RangeSelector.svelte';
  import { customRange, timeBounds } from '../lib/timeRange.ts';

  const theme = new URLSearchParams(location.hash.split('?')[1] ?? '').get('theme') === 'light' ? 'light' : 'dark';
  document.documentElement.dataset.theme = theme;

  const LONG = 'registry.example.com/platform/payments-settlement-reconciliation-service-with-a-very-long-name';
  const windows = [{ value: '24h', label: 'Last 24 hours' }, { value: '7d', label: 'Last 7 days' }, { value: '30d', label: 'Last 30 days' }];
  const many = Array.from({ length: 40 }, (_, i) => ({ value: `team:${i}`, label: `team-${i}` }));
  let picked = $state('7d');
  let owner = $state('');
  let query = $state('');
  let teams = $state(['team:3', 'team:12']);
  let kinds = $state([]);
  // A fixed clock, so the pixel baseline never moves: 24 hourly buckets.
  const T0 = Date.parse('2026-11-26T00:00:00Z');
  const edges = Array.from({ length: 25 }, (_, i) => T0 + i * 3_600_000);
  const volume = [2, 3, 1, 4, 6, 3, 2, 5, 8, 7, 4, 3, 2, 6, 9, 5, 4, 3, 2, 1, 3, 4, 2, 1];
  let range = $state(customRange(edges[6], edges[18]));
  const rb = $derived(timeBounds(range));
</script>

<main class="kit" data-page="kit">
  <h1 class="t-page-title">Primitive kit</h1>

  <section aria-labelledby="kit-listbox">
    <h2 id="kit-listbox" class="t-section-title">Listbox</h2>
    <div class="row" data-kit="listbox">
      <Listbox label="Window" value={picked} options={windows} onchange={(v) => (picked = v)} testid="kit-listbox-default" />
      <Listbox label="Owner" value={owner} onchange={(v) => (owner = v)} options={many} placeholder="Every team" testid="kit-listbox-placeholder" />
      <Listbox label="Disabled window" value="7d" options={windows} disabled testid="kit-listbox-disabled" />
      <Listbox label="Long service" value={LONG} options={[{ value: LONG, label: LONG }]} testid="kit-listbox-long" />
    </div>
    <div class="row" data-kit="listbox-multi">
      <Listbox multiple label="Teams" values={teams} options={many} onchangeValues={(v) => (teams = v)} testid="kit-listbox-multi" />
      <Listbox multiple label="Kinds" values={kinds} options={['contract', 'block', 'signature', 'decision']} onchangeValues={(v) => (kinds = v)} testid="kit-listbox-multi-empty" />
    </div>
  </section>

  <section aria-labelledby="kit-time">
    <h2 id="kit-time" class="t-section-title">TimeRange and RangeSelector</h2>
    <div class="row" data-kit="time">
      <TimeRange value="7d" label="Preset window" testid="kit-time-preset" />
      <TimeRange value={range} onchange={(v) => (range = v)} label="Custom window" testid="kit-time-custom" />
    </div>
    <RangeSelector {edges} from={rb.from} to={rb.to} label="Volume window" onchange={(r) => (range = r ? customRange(r.from, r.to) : customRange(edges[0], edges[24]))}>
      <div class="strip" data-kit="strip">{#each volume as v, i (i)}<span class="bar" style="height: {v * 10}%"></span>{/each}</div>
    </RangeSelector>
  </section>

  <section aria-labelledby="kit-search">
    <h2 id="kit-search" class="t-section-title">SearchField</h2>
    <div class="row" data-kit="search">
      <SearchField label="Search services" placeholder="Search services..." bind:value={query} testid="kit-search-empty" />
      <SearchField label="Search filled" value="payments" testid="kit-search-filled" />
      <SearchField label="Search disabled" placeholder="Not now" disabled testid="kit-search-disabled" />
      <SearchField label="Search long" value={LONG} testid="kit-search-long" />
    </div>
  </section>

  <section aria-labelledby="kit-button">
    <h2 id="kit-button" class="t-section-title">Button and IconButton</h2>
    <div class="row" data-kit="button">
      <Button variant="primary">Primary</Button>
      <Button>Secondary</Button>
      <Button variant="ghost">Ghost</Button>
      <Button variant="danger">Delete</Button>
      <Button size="sm">Small</Button>
      <Button disabled>Disabled</Button>
      <Button href="#/__kit">Link drawn as a button</Button>
      <IconButton label="Close details">×</IconButton>
    </div>
  </section>
</main>

<style>
  .kit { display: flex; flex-direction: column; gap: var(--sp-5); padding: var(--sp-5); max-inline-size: 72rem; }
  .row { display: flex; flex-wrap: wrap; gap: var(--sp-3); align-items: center; }
  .strip { display: flex; align-items: flex-end; gap: var(--sp-1); block-size: 4rem; margin-block-start: var(--sp-6); }
  .bar { flex: 1; background: var(--chart-1); border-radius: var(--radius-xs); }
</style>
