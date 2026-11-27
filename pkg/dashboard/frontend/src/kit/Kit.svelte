<script>
  // The primitive kit (#600 P22b): every shared control in every state it can be drawn
  // in, so e2e/kit.spec.ts can snapshot it and run axe on it. Dev builds only (main.js
  // mounts it for #/__kit when import.meta.env.DEV); production builds leave it out.
  import Listbox from '../lib/primitives/Listbox.svelte';
  import SearchField from '../lib/primitives/SearchField.svelte';
  import Button from '../lib/primitives/Button.svelte';
  import IconButton from '../lib/primitives/IconButton.svelte';

  const theme = new URLSearchParams(location.hash.split('?')[1] ?? '').get('theme') === 'light' ? 'light' : 'dark';
  document.documentElement.dataset.theme = theme;

  const LONG = 'registry.example.com/platform/payments-settlement-reconciliation-service-with-a-very-long-name';
  const windows = [{ value: '24h', label: 'Last 24 hours' }, { value: '7d', label: 'Last 7 days' }, { value: '30d', label: 'Last 30 days' }];
  const many = Array.from({ length: 40 }, (_, i) => ({ value: `team:${i}`, label: `team-${i}` }));
  let picked = $state('7d');
  let owner = $state('');
  let query = $state('');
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
</style>
