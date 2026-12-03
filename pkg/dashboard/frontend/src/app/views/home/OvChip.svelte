<script lang="ts">
  // The mockup's ovChip()/ovFilters(): the filters of the address (domain, team, cluster, lens, related to, matching) as
  // one "Showing … ✕ clear" chip each above the map.
  import { withQ, pathOf } from '../../kit/kit.ts';
  let { hash }: { hash: string } = $props();
  const OV_FILT: Record<string, string> = { domain: 'domain', team: 'team', cluster: 'cluster', lens: '', ctx: 'related to', q: 'matching', gap: 'gap', owner: 'owner' };
  const LENS_L: Record<string, string> = { problems: 'services that need someone', inferred: 'inferred services', linked: 'running with no Pacto object', unowned: 'services with no owner', security: 'services with open vulnerabilities' };
  const fs = $derived.by(() => {
    void hash;
    const p = new URLSearchParams(location.hash.split('?')[1] || '');
    return Object.keys(OV_FILT).filter((k) => p.get(k)).map((k) => { const v = p.get(k)!; return { k, l: k === 'lens' ? LENS_L[v] || v : k === 'ctx' ? `${OV_FILT[k]} ${v.split(':').slice(1).join(':')}` : `${OV_FILT[k]} ${v}` }; });
  });
</script>

<p class="fbar ovchip" id="ov-chip" hidden={!fs.length}>{#each fs as f (f.k)}<span>Showing <b><bdi>{f.l}</bdi></b></span><a class="fchip" href={withQ(pathOf(), { [f.k]: '', page: '', table: '' })} aria-label="Clear the {f.l} filter">✕ clear</a>{/each}</p>
