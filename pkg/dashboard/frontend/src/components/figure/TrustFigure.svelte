<script>
  // The Overview's trust figure (SPEC 7 r5): "Is the fleet okay, and how sure are we?"
  // counts sources by state, each row wired into a Bus in its state's style (current
  // solid, stale and partial dotted, unavailable broken with its ✕) and the bus into the
  // snapshot (an accent HubNode). Passive narration, only when a source is unavailable or
  // stale: the unavailable marks appear, then the stale wires carry the one signal (A2,
  // A6). Data sources draws its own map (#600 P31).
  import Figure from './Figure.svelte';
  import Node from './Node.svelte';
  import HubNode from './HubNode.svelte';
  import Bus from './Bus.svelte';
  import ProvenanceStrip from './ProvenanceStrip.svelte';
  import { trustModel, SOURCE_STATE } from '../../lib/fleetFigures.ts';
  import { formatCount } from '../../lib/format.ts';

  /** @type {{ counts: import('../../lib/fleetFigures.ts').SourceCountsLike | null, asOf?: string, meta?: import('../../lib/provenance.ts').MetaLike | null, stateHref: (state: string) => string, aside?: import('svelte').Snippet | null }} */
  let { counts, asOf = '', meta = null, stateHref, aside = null } = $props();
  const m = $derived(trustModel(counts));
  const plural = (n) => (n === 1 ? 'source' : 'sources');
</script>

<Figure id="trust" testid="trust-figure" question="Is the fleet okay, and how sure are we?"
  alt={m.alt} wires={m.wires} steps={m.steps} autoplay={m.steps.length > 0} autoKey={m.key} {aside}>
  {#snippet stage()}
    <div class="trust">
      <ul class="srcs">
        {#each m.rows as r (r.st)}
          <li class="src stat">
            <a class="src-n" href={stateHref(r.st)}>{formatCount(r.n)}</a>
            <span class="src-t"><span>{plural(r.n)} {SOURCE_STATE[r.st].word}</span><span class="t-meta">{SOURCE_STATE[r.st].sub}</span></span>
            <span class="src-lead" aria-hidden="true"></span>
            <Node shape="square" tone={r.n ? SOURCE_STATE[r.st].tone : 'neutral'} glyph={r.n ? SOURCE_STATE[r.st].glyph : ''} a="s{r.k}" m="s{r.k}" />
          </li>
        {/each}
      </ul>
      <Bus n={m.rows.length} />
      <div class="trust-hub">
        <HubNode kind="snapshot" a="snap" />
        <span class="trust-hl"><b>Snapshot</b>{#if asOf}<span class="t-meta">as of {asOf}</span>{/if}<span class="badge wrap" class:t-unk={m.partial}>{m.partial ? 'Partial' : 'Complete'}</span></span>
      </div>
    </div>
  {/snippet}
  {#snippet caption()}
    {m.partial ? 'Knowledge is partial, so a missing result means unknown, never compliant.' : 'Every source is current, so the snapshot is complete.'}
    {' '}<span class="fig-ref">Solid wire: reported. Dotted: stale or partial. Broken: unavailable.</span>
    <ProvenanceStrip {meta} />
  {/snippet}
</Figure>
