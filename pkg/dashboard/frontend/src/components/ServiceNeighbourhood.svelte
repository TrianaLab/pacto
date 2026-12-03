<script>
  // The service page's focus figure (#600 P16): "What is around <service>, and does
  // every version fit?". Services that depend on it on the left, what it depends on on
  // the right with the range it accepts, the version it resolved and "optional" in
  // words; unresolved dependencies as one group; what permissions hide counted, never
  // named. Six a side; the rest in the graph.
  import FocusFigure from './figure/FocusFigure.svelte';
  import { neighbourSides, neighbourSummary, df, previewFields } from '../lib/serviceCore.ts';

  /** @type {{ service: any, self: string, name: string, version?: string, tone?: 'ok' | 'warn' | 'err' | 'unknown', moreHref?: string }} */
  let { service, self, name, version = '', tone = 'unknown', moreHref = '' } = $props();

  const P = 'ProductServiceDetail';
  // Three a side: each neighbour is a node, a wire and its head, so both sides stay
  // inside the figure budget of twenty marks; the rest are counted and open in the graph.
  const SIDE = 3;
  const all = $derived(neighbourSides(service, self));
  const cut = (s) => ({ ...s, nodes: s.nodes.slice(0, SIDE), total: Math.max(s.total ?? 0, s.nodes.length) });
  const sides = $derived({ left: cut(all.left), right: cut(all.right) });
  const KEY = [
    { label: 'Declared and observed', line: 'obs' },
    { label: 'Declared, not observed', line: 'proj' },
    { label: 'Optional: dashed and named optional', line: 'proj' },
    { label: 'Observed, not declared', line: 'stale' },
    { label: 'Unresolved: no service Pacto knows provides it', line: 'broken' },
    { glyph: '✕', label: 'Outside the accepted range', tone: 'err' },
    { glyph: '?', label: 'Range unknown', tone: 'neutral' },
  ];
  const fields = [
    previewFields(P, 'relationships'), previewFields(P, 'dependencies'), previewFields(P, 'dependents'),
    previewFields(P, 'calls'), previewFields(P, 'unresolvedDependencies'),
    df(P, 'callsObserved', 'hiddenDependencies', 'hiddenDependents'),
  ].join(' ');
</script>

<div class="sn" data-testid="service-neighbourhood" data-field={fields}>
  <FocusFigure id="svc-around" question={`What is around ${name}, and does every version fit?`}
    summary={neighbourSummary(sides, service?.summary?.unsatisfiedRanges ?? 0)} key={KEY}
    center={{ label: name, sub: version, tone, kind: 'service' }} left={sides.left} right={sides.right} {moreHref} />
</div>

<style>
  .sn { min-inline-size: 0; }
</style>
