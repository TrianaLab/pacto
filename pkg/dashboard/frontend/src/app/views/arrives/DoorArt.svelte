<script lang="ts">
  // The small drawing on a Build door (maintainer feedback 11): what lives behind it, in the scene kit's own models
  // (IsoMini over the page's IsoDefs): a service with the database it uses; the path to production as three
  // environments on a track with a gate before the last; the catalog as a shelf of blocks. Decorative: the card says it
  // in words.
  import IsoMini from '../../iso/IsoMini.svelte';
  let { door }: { door: string } = $props();
  const ART: Record<string, { kinds: string[]; track: boolean }> = {
    service: { kinds: ['service', 'offering-database'], track: true },
    platform: { kinds: ['environment', 'environment', 'gate-closed', 'environment'], track: true },
    catalog: { kinds: ['offering', 'offering-database', 'offering-queue', 'golden-path'], track: false },
  };
  const a = $derived(ART[door] ?? ART.service);
</script>

<span class="bk-art" class:bk-art-track={a.track} class:bk-art-shelf={!a.track} aria-hidden="true">{#each a.kinds as k, i (i)}<IsoMini kind={k} w={k.startsWith('gate-') ? 34 : 48} />{/each}</span>
