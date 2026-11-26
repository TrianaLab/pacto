<script>
  // The service page's revisions (SPEC 7): "Which revisions exist?". Up to five layers,
  // newest on top and the current one in accent; the rest fold into the plinth, whose row
  // links to the full, paged history. Counts come from the backend total.
  import Figure from './Figure.svelte';
  import StackRows from './StackRows.svelte';
  import { serviceStackModel } from '../../lib/entityFigures.ts';
  import { countOf, formatCount } from '../../lib/format.ts';
  import { inService } from '../../lib/identityContext.ts';
  import { hashForHref } from '../../lib/router.ts';

  /** @type {{ revisions: any, current: any, self: string, allHref: string }} */
  let { revisions, current, self, allHref } = $props();
  const label = (/** @type {any} */ r) => inService(r, self).label ?? r.key ?? '';
  const m = $derived(serviceStackModel(revisions, current?.key ?? '', label, current));
  const KEY = [
    { label: 'Accent layer: the revision in use', tone: 'accent' },
    { label: 'Plinth: the earlier revisions, opened from its row' },
  ];
</script>

<Figure id="revisions" testid="service-revisions-figure" narrow question="Which revisions exist?" alt={m.alt} wires={m.wires} key={KEY}>
  {#snippet stage()}<StackRows layers={m.layers} rows={m.rows} earlier={m.earlier} earlierHref={allHref} earlierNote={m.currentFolded ? `the current ${m.current} is among them` : ''} />{/snippet}
  {#snippet aside()}
    <dl class="facts">
      <dt>Revisions</dt><dd><a href={allHref}>{formatCount(m.total)}</a></dd>
      {#if m.current}<dt>Current</dt><dd class="mono">{#if current?.href}<a href={hashForHref(current.href)}><bdi>{m.current}</bdi></a>{:else}<bdi>{m.current}</bdi>{/if}</dd>{/if}
      {#if m.newest}<dt>Newest</dt><dd class="mono"><bdi>{m.newest}</bdi></dd>{/if}
      {#if m.oldest && m.total > 1}<dt>Oldest</dt><dd class="mono"><bdi>{m.oldest}</bdi></dd>{/if}
      <dt>Drawn</dt><dd>The newest {countOf(m.layers.length, 'revision')}{m.earlier ? `; the ${formatCount(m.earlier)} earlier ones are on the plinth` : ''}</dd>
    </dl>
  {/snippet}
  {#snippet caption()}{countOf(m.total, 'revision')}, newest first.{' '}<span class="fig-ref">The accent layer is the revision in use.</span> The full history is listed under All revisions.{/snippet}
</Figure>
