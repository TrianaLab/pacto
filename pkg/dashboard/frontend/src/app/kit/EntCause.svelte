<script lang="ts">
  // Explain cause on the page of an entity that is no service (#600 M15o2): an external system, a source or a cluster's
  // sources. It reads the entity's findings by kind and key and opens the drill keyed the same way (ent:<kind>:<key>);
  // with no finding, or when the read fails, it shows nothing (the page itself says what Pacto sees).
  import { withQ, pathOf, plural } from './kit.ts';
  import { latest } from './resource.svelte.ts';
  import { entPk } from '../data/api/findings.ts';
  import { drillEntAttention } from '../data/api/home.ts';
  let { kind, keys }: { kind: string; keys: string[] } = $props();
  const r = latest(async () => {
    for (const k of keys) { const a = await drillEntAttention(kind, k); if (a.items?.length) return { k, n: a.total ?? a.items.length }; }
    return null;
  }, () => kind + keys.join(','));
</script>

{#if r.value}<a class="btn" href={withQ(pathOf(), { drill: entPk(kind, r.value.k), dp: '' })} title="{plural(r.value.n, 'finding')}: the cause, its evidence and the next step">Explain cause</a>{/if}
