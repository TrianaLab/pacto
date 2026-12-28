<script lang="ts">
  // ovChip()/ovFilters(): the filters of the address (domain, team, cluster, lens, related to, matching) as
  // one "Showing … ✕ clear" chip each above the map.
  import { homeHref } from '../../kit/scope.ts';
  let { hash }: { hash: string } = $props();
  const OV_FILT: Record<string, string> = { domain: 'domain', team: 'team', ctx: 'related to', q: 'matching', gap: 'gap', owner: 'owner' };
  const fs = $derived.by(() => {
    void hash;
    const p = new URLSearchParams(location.hash.split('?')[1] || '');
    // one labelled exit per filter (W11 RC32); every lens has the one lens banner (kit/LensBanner, R5-18), never a chip too
    return Object.keys(OV_FILT).filter((k) => p.get(k)).map((k) => { const v = p.get(k)!; return { k, l: k === 'ctx' ? `${OV_FILT[k]} ${v.split(':').slice(1).join(':')}` : `${OV_FILT[k]} ${v}` }; });
  });
</script>

<p class="fbar ovchip" id="ov-chip" hidden={!fs.length}>{#each fs as f (f.k)}<span>Showing <b><bdi>{f.l}</bdi></b></span><a class="fchip" href={homeHref({ [f.k]: '' })} aria-label="Clear the {f.l} filter">✕ clear</a>{/each}</p>
