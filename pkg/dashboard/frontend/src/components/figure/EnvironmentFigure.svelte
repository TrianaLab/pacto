<script>
  // The environment page's figure (SPEC 7, 515-S13): "Where does this environment come
  // from?". Its declaration, the offering revision it names, the composite the provider
  // reports and the member cluster it produced, on one Rail. The declaration and the
  // offering open their entities and the cluster its page; the composite has no fleet
  // kind, so it opens the provisioning report on this page (`onreport`). Ambient: no
  // narration.
  import Figure from './Figure.svelte';
  import Rail from './Rail.svelte';
  import { environmentModel } from '../../lib/entityFigures.ts';
  import { hashForHref, fleetSourcesUrl, fleetEntityUrl } from '../../lib/router.ts';

  /** @type {{ environment: import('../../lib/entityFigures.ts').EnvOrigin & { name: string }, onreport: () => void, reportOpen?: boolean }} */
  let { environment, onreport, reportOpen = false } = $props();
  const m = $derived(environmentModel(environment));
  const stations = $derived(m.stations.map((s) => {
    if (s.key === 'composite') return { ...s, pick: onreport, pressed: reportOpen };
    if (s.key === 'cluster' && s.reached) return { ...s, href: fleetSourcesUrl() };
    // The environment answer carries refs without hrefs, so a ref opens by its kind and key, as EntityLink does.
    const r = s.ref;
    return r ? { ...s, href: r.href ? hashForHref(r.href) : fleetEntityUrl(r.kind ?? '', r.key ?? '') } : s;
  }));
  const KEY = [{ label: 'a step Pacto has a record of', tone: 'ok', line: 'obs' }, { label: 'a step Pacto has no record of', tone: 'neutral', line: 'proj' }];
</script>

<Figure id="envorigin" testid="environment-figure" question="Where does this environment come from?"
  alt={m.alt} wires={m.wires} rowMin={stations.length * 150} key={KEY}>
  {#snippet stage()}<Rail {stations} />{/snippet}
  {#snippet caption()}{m.summary} <span class="fig-ref">A hatched part is one Pacto has no record of; its wire is dashed.</span>{/snippet}
</Figure>
