<script lang="ts">
  // priceSection (cold test W8): what one instance of an offering or adapter costs a month and whether it fits a free tier,
  // per environment, as block get's summary serves it (producer.CostSummary: the adapter each environment binds). It is the
  // catalog's price, never a spend: what the fleet spent is counted once, on Metrics' Cost lens (CostSection links there).
  import type { components } from '../../../lib/generated/schema.ts';
  type Summary = components['schemas']['Producer.CostSummary'];
  type ClassCost = components['schemas']['Producer.ClassCost'];
  let { cost, what }: { cost: Record<string, Summary> | null | undefined; what: string } = $props();
  const fit = (s: Summary) => (s.freeTier === 'yes' ? 'fits a free tier' : s.freeTier === 'no' ? 'priced, no free tier' : 'free tier unknown: no checked price');
  const runs = (s: Summary) => (s.runs === 'in-cluster' ? 'runs on your own nodes, so no provider bills it' : s.runs === 'provider' ? 'billed by its provider' : 'where it runs is unknown');
  // the default environment (*) last, under the words a person reads
  const envs = $derived(Object.keys(cost ?? {}).sort((a, b) => (a === '*' ? 1 : b === '*' ? -1 : a.localeCompare(b))));
  const envWord = (e: string) => (e === '*' ? (envs.length > 1 ? 'every other environment' : 'every environment') : e);
  // the class's price in the server's words (ClassCost.price: a month, per use, a free tier or none published)
  const price = (c: ClassCost) => c.price;
</script>

<section class="sec price-sec" aria-labelledby="price-h-{what}" data-price={envs.length}>
  <h2 class="h4" id="price-h-{what}">Price and free tier</h2>
  {#if cost === undefined}<p class="more">Reading what {what} costs…</p>
  {:else if !envs.length}<p class="more" data-price-unknown>Pacto read no price for {what}: unknown, not free.</p>
  {:else}
    <p class="more">What one instance costs, from the adapter each environment binds.</p>
    <dl class="kv">{#each envs as e (e)}{@const s = cost![e]}<dt>{envWord(e)}</dt><dd data-price-env={e}>{runs(s)}; {fit(s)}{#if s.classes?.length}{#each s.classes as c (c.class)}<br><span data-price-class={c.class}>{c.class === 'default' ? 'one instance' : `class ${c.class}`}: {price(c)}{#if c.link}{' '}(<a href={c.link} target="_blank" rel="noopener">price page</a>){/if}</span>{/each}{/if}</dd>{/each}</dl>
  {/if}
</section>
