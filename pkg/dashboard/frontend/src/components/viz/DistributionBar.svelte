<script>
  import { formatCount } from '../../lib/format.ts';
  import HelpTip from '../HelpTip.svelte';
  // A proportional distribution across a FINITE, exhaustive set of buckets.
  //
  // The accessibility contract this component exists to enforce, once, for every
  // product surface that draws a proportion:
  //   * the bar itself is decorative (aria-hidden) -- every number it encodes is
  //     printed as text in the legend beside it, so nothing is conveyed by colour or
  //     length alone and no screen reader has to interpret a shape;
  //   * the exact value is always shown, never only a percentage or a tooltip;
  //   * the figure has a real accessible name from its own caption heading;
  //   * a bucket with a href becomes a link, so every drill-down is keyboard-operable;
  //   * the growing segment is marked `data-motion`, so the product-wide reduced-motion
  //     policy in styles/tokens.css drops its transition and e2e/viz-acceptance.spec.ts
  //     proves it did. This component states no motion policy of its own.
  //
  // `total` MUST be the backend-authoritative population, not the sum of whatever
  // buckets happened to be passed: a distribution whose denominator is a truncated
  // preview would silently state a fleet-wide proportion it cannot know.
  //
  // So when `total` is given it IS the denominator, in both directions:
  //
  //   sum < total  the shortfall is drawn as an explicit Unclassified slice, never
  //                absorbed into the last bucket;
  //   sum == total  the ordinary case;
  //   sum > total  the buckets classify more than exists, which is contradictory
  //                data. Raising the denominator to the bucket sum would make it
  //                disappear: the remainder would vanish, every slice would sum to a
  //                clean 100%, and the page would present an impossible distribution
  //                as a complete one. The denominator stays put, the percentages go
  //                over 100 where they are, and the contradiction is stated in
  //                words — because a reader acting on "100% classified" when eight
  //                services were classified ten times is acting on nothing.
  //
  // The limit of that last case is total == 0 with buckets that counted something.
  // The denominator still does not move — 0 is an authoritative answer, and the
  // contradiction is the point — but a SHARE of an empty population does not exist.
  // Printing "3 (0% of 0)" states a measurement: it says three of nothing is nought
  // percent, a different claim from the truth rather than a smaller version of it. So
  // the counts stay, the over-count stays, and the percentage is withdrawn and said
  // to be unavailable rather than rendered as a plausible zero.
  //
  // The inconsistency notice is TEXT, not a colour: this component's whole contract
  // is that nothing is conveyed by colour or shape alone.
  //
  // `selected` is the LABEL of the bucket the page is currently filtered to, so the
  // bar answers "which slice am I looking at". It is a label rather than a wire value
  // because a segment carries no wire value; callers holding one read the label off
  // the bucket table with `bucketLabel(STATES, value)`.
  let {
    title = '',
    // The figure's name when a surrounding tile already titles it (no heading inside).
    label = '',
    level = 3,
    description = '',
    scopeNote = '',
    segments = [],
    total = null,
    selected = '',
    emptyLabel = 'Nothing to show yet.',
  } = $props();

  // Which row the pointer or the keyboard is on. A slice and its legend entry are two
  // halves of one thing, and on a four-way bar of similar tones the reader could not
  // tell which was which without counting. Hovering either dims the others.
  //
  // Purely presentational, so it stays out of the accessible tree: the legend already
  // names every bucket, and a screen reader gets no dimming to interpret.
  let active = $state('');
  const dimmed = (label) => (active !== '' && active !== label) || (active === '' && selected !== '' && selected !== label);

  const sum = $derived(segments.reduce((n, s) => n + (s.value || 0), 0));
  const authoritative = $derived(typeof total === 'number' && total >= 0);
  const denom = $derived(authoritative ? total : sum);
  const rest = $derived(Math.max(0, denom - sum));
  // Over-classified: more counted than the population being counted. Never rendered
  // away by widening the denominator.
  const over = $derived(authoritative ? Math.max(0, sum - total) : 0);
  // Empty buckets are dropped here and KEPT in HorizontalBars, and the difference is the
  // difference between the two questions. These rows PARTITION a stated denominator, so
  // the rows that remain always reconcile to it and an empty bucket adds a legend entry
  // beside a slice of zero width -- four of them on a posture bar, saying nothing. A
  // ranked comparison has no denominator to reconcile against, so there a zero is the
  // answer ("nothing is running for this owner") and dropping it deletes information.
  const rows = $derived([
    ...segments.map((s) => ({ ...s, value: s.value || 0 })),
    ...(rest > 0 ? [{ label: 'Unclassified', value: rest, tone: 'neutral', hatch: true }] : []),
  ].filter((s) => s.value > 0));
  // An authoritative population of zero that the buckets nonetheless counted against.
  // Distinct from "nothing to show": there IS something on screen, and it contradicts
  // the denominator.
  const emptyPopulation = $derived(denom === 0 && rows.length > 0);
  // Only ever a companion to the exact count, never a replacement. With no population
  // there is no share to be a companion to, so the row says so.
  //
  // A decimal below a hundred is false precision: with 8 services, "12.5%" states the
  // share to a tenth of a percent when the smallest step the data can take is 12.5
  // points. Worse, it invites the reader to compare 12.5 against 12.4 on a population
  // where no such difference exists. Above a hundred the tenth is a real distinction,
  // so it stays.
  //
  // The same rounding runs out at the other end. A single invalid target in a fleet of
  // three thousand is 0.033%, which one decimal rounds to a flat zero -- so the row reads
  // "Invalid 1 (0% of 3000)" and contradicts the count printed beside it. That row is
  // exactly the one a triage page exists to surface, so a non-zero share never prints as
  // nought: it prints as the bound it is under.
  const pct = (v) => (denom >= 100 ? Math.round((v / denom) * 1000) / 10 : Math.round((v / denom) * 100));
  const pctText = (v) => {
    const p = pct(v);
    return p === 0 && v > 0 ? `<${denom >= 100 ? '0.1' : '1'}` : `${p}`;
  };
  // A population of one has no proportion to draw: a full bar and "(100% of 1)" only
  // restate the count. The legend line says it alone.
  const one = $derived(denom === 1 && over === 0);
  const pctLabel = (v) => (one ? '' : denom > 0 ? `(${pctText(v)}% of ${formatCount(denom)})` : '(share unavailable)');

  // ONE stacked bar for every population, labelled on the bar itself. The bar used to
  // switch to a field of squares (one per member) under 120 members; reviewers read the
  // squares as a waffle chart they had to decode against the legend. A stacked bar with
  // each slice's name and count printed inside it reads on its own, a native tooltip
  // carries the exact share, and the legend below stays the accessible statement.
  const tip = (r) => `${r.label}: ${formatCount(r.value)} ${pctLabel(r.value)}`;

  // What a slice can say depends on how wide it is drawn: its count and name, its
  // count alone, or nothing (the tooltip and the legend still say it). A count is
  // never cut short: "2…" for 231 read as two. Each slice measures its own label in the
  // font it renders (C2: no characters-times-width estimate, which DejaVu and Verdana
  // outran), every time the bar's width or its rows change.
  let barWidth = $state(0);
  // A slice that grows or shrinks to new data is measured again once it has settled.
  let settled = $state(0);
  /** @type {HTMLElement | undefined} */ let barEl = $state();
  const cut = (/** @type {HTMLElement} */ t) => t.scrollWidth > t.clientWidth + 0.5;
  $effect(() => {
    void barWidth; void rows; void settled;
    for (const seg of barEl?.querySelectorAll('.dist-seg') ?? []) {
      const t = seg.querySelector('.dist-seg-text');
      if (!t) continue;
      seg.dataset.fit = 'all';
      if (cut(t)) seg.dataset.fit = 'value';
      if (cut(t)) seg.dataset.fit = 'none';
    }
  });
  // A count drawn in another font (a font swapped in after the first fit) changes its
  // own width but not the bar's: watching the counts measures the slices again.
  $effect(() => {
    void rows;
    if (!barEl || typeof ResizeObserver === 'undefined') return;
    let first = true;
    const ro = new ResizeObserver(() => { if (first) { first = false; return; } settled++; });
    for (const v of barEl.querySelectorAll('.dist-seg-value')) ro.observe(v);
    return () => ro.disconnect();
  });
</script>

<figure class="dist" aria-label={title ? undefined : label || undefined}>
  <!-- Title only. The description used to live in here too, which put two lines of grey
       prose between the heading and the picture -- so a page of five distributions was
       read as ten lines of caveat with graphics between them, and the figure's accessible
       name was the whole paragraph. The prose is a footnote to the drawing, so it is
       printed after it. -->
  {#if title}
  <figcaption class="dist-cap">
    <svelte:element this={`h${level}`} class="dist-title t-subsection-title">{title}</svelte:element>
    <!-- The description is a definition, so it sits behind the help button rather than
         under the bars: a page of five figures read as ten lines of caveat. -->
    {#if description}<HelpTip label={title} text={description} textClass="dist-desc" />{/if}
  </figcaption>
  {/if}

  {#if rows.length === 0}
    <p class="dist-empty">{emptyLabel}</p>
  {:else}
    {#if over > 0}
      <!-- Stated before the bar, not after it: by the time a reader has read the
           slices they have already believed them. `role="status"` so it is announced
           rather than only seen, and the numbers are spelled out so the notice does
           not depend on being read next to the legend. -->
      <p class="dist-warn" role="status" data-testid="dist-inconsistent">
        <strong>These numbers do not add up.</strong>
        The buckets below account for {formatCount(sum)} across a population of {formatCount(denom)}:
        {formatCount(over)} more than {denom === 1 ? 'there is' : 'there are'}. Something is
        being counted twice or against the wrong population,
        {#if emptyPopulation}
          and there is no population to take a share of, so the counts below are shown
          without percentages rather than as shares of zero.
        {:else}
          so read the percentages as suspect: they are shares of {denom}, and they
          total more than 100%.
        {/if}
      </p>
    {/if}
    <!-- Hidden from assistive technology in exactly one place: the on-bar labels and
         tooltips repeat the legend for sighted readers. No role on the slices,
         deliberately: they live inside
         aria-hidden="true" and are not in the accessible tree at all, so giving them one
         would put a decorative shape back into it. The pointer gesture they carry is
         presentational, and its keyboard equivalent is the legend entry below, which IS
         focusable. -->
    {#if !one}
    <div class="dist-bar" class:dist-bar-warn={over > 0} aria-hidden="true" bind:clientWidth={barWidth} bind:this={barEl} ontransitionend={() => settled++}>
      {#each rows as r (r.label)}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <span
          class="dist-seg tone-{r.tone || 'neutral'}"
          class:hatch={r.hatch}
          class:dots={r.texture === 'dots'}
          class:dim={dimmed(r.label)}
          class:sel={selected === r.label}
          data-motion
          title={tip(r)}
          style="flex-grow: {r.value}"
          onmouseenter={() => (active = r.label)}
          onmouseleave={() => (active = '')}
        ><span class="dist-seg-text"><span class="dist-seg-value">{formatCount(r.value)}</span>{' '}<span class="dist-seg-name">{r.label}</span></span></span>
      {/each}
    </div>
    {/if}
    <ul class="dist-legend">
      {#each rows as r (r.label)}
        <li
          class="dist-item tone-{r.tone || 'neutral'}"
          class:dim={dimmed(r.label)}
          onmouseenter={() => (active = r.label)}
          onmouseleave={() => (active = '')}
          onfocusin={() => (active = r.label)}
          onfocusout={() => (active = '')}
        >
          {#if r.href}
            <a href={r.href} aria-current={selected === r.label ? 'true' : undefined}>
              <span class="dist-swatch" class:hatch={r.hatch} class:dots={r.texture === 'dots'} aria-hidden="true"></span>
              {#if r.icon}<span class="dist-icon" aria-hidden="true">{r.icon}</span>{/if}<span class="dist-label">{r.label}</span>
              <span class="dist-value">{formatCount(r.value)}</span>
              {#if !one}<span class="dist-pct">{pctLabel(r.value)}</span>{/if}
            </a>
          {:else}
            <span class="dist-swatch" class:hatch={r.hatch} class:dots={r.texture === 'dots'} aria-hidden="true"></span>
            {#if r.icon}<span class="dist-icon" aria-hidden="true">{r.icon}</span>{/if}<span class="dist-label">{r.label}</span>
            <span class="dist-value">{formatCount(r.value)}</span>
            {#if !one}<span class="dist-pct">{pctLabel(r.value)}</span>{/if}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if scopeNote}
    <div class="dist-note">
      <p class="dist-scope">{scopeNote}</p>
    </div>
  {/if}
</figure>

<style>
  .dist { margin: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .dist-cap { display: flex; align-items: center; gap: var(--sp-2); }
  /* Subsection role, not a private size -- see HorizontalBars. */
  .dist-title { margin: 0; }
  /* Pushed to the bottom of the figure and off the reading path to the numbers: the
     margin-top: auto matters in the grids that stretch these figures to a common height,
     where it keeps the footnote on the floor of the cell instead of floating under a
     short legend. */
  .dist-note { margin-top: auto; padding-top: var(--sp-1); display: flex; flex-direction: column; gap: 2px; }
  .dist-scope { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); }
  .dist-scope { font-style: italic; }
  .dist-empty { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); }
  /* The notice carries the whole message on its own; the border and the hatching
     below are redundant reinforcement, never the signal. */
  .dist-warn {
    margin: 0; font-size: var(--text-sm); color: var(--c-text);
    border: 1px solid var(--c-warn); border-left-width: 3px;
    border-radius: var(--radius-xs); padding: var(--sp-2) var(--sp-3);
    background: var(--c-surface-inset);
  }
  /* The 2px gap is a boundary, not decoration: two adjacent segments of similar tone
     (Warning beside Error, two warm fills) read as one wide slice without it, and the
     reader counts three buckets on a four-bucket bar. */
  .dist-bar {
    display: flex; gap: 2px; width: 100%; height: 24px; border-radius: var(--radius-xs);
    overflow: hidden; background: var(--c-surface-inset); border: 1px solid var(--c-border);
  }
  /* A bar that fills edge to edge reads as a complete distribution. When the buckets
     over-count it is not one, so it is drawn hatched — the notice above already says
     so in words; this only stops the shape from contradicting it. */
  .dist-bar-warn { border-color: var(--c-warn); border-style: dashed; }
  /* Each slice is its own size container, so its label decides from the slice's own
     width what fits: name and count, the count alone, or nothing (the tooltip and the
     legend still say it). flex-basis 0 keeps the width proportional to the value alone. */
  .dist-seg {
    display: flex; align-items: center; min-width: 2px; flex-basis: 0;
    overflow: hidden;
    background: var(--tone-c, var(--c-neutral)); color: var(--seg-ink);
    transition: flex-grow var(--motion-reveal), opacity var(--motion-feedback);
  }
  .dist-seg-text {
    padding: 0 var(--sp-2); min-width: 0; white-space: nowrap; overflow: hidden;
    font-size: var(--text-xs); font-weight: 600; line-height: 1;
  }
  .dist-seg-value { display: inline-block; font-variant-numeric: tabular-nums; }
  /* What the slice's own measurement left room for (the script sets data-fit). */
  .dist-seg:global([data-fit="value"]) .dist-seg-name, .dist-seg:global([data-fit="none"]) .dist-seg-text { display: none; }
  /* A dimmed slice keeps its colour at a third; its label would drop below AA, so it
     goes rather than being shown unreadable. */
  .dist-seg.dim .dist-seg-text { visibility: hidden; }
  /* The reader caused this, so it is the feedback role and not an entrance. Dimming the
     OTHERS rather than brightening the one keeps every slice its own tone: brightening
     would mean two renderings of the same colour on one bar. */
  .dist-seg.dim { opacity: 0.3; }
  /* The filtered slice, marked while the pointer is elsewhere. An inset outline rather
     than a tone change, so the swatch still reads as its own bucket -- and the legend
     link carries aria-current, so the mark is never the only statement of it. */
  .dist-seg.sel { box-shadow: inset 0 0 0 2px var(--c-text); }
  .dist-swatch { transition: opacity var(--motion-feedback); }
  /* A dimmed legend item dims its swatch only: its words keep their contrast (AA). */
  .dist-item.dim .dist-swatch { opacity: 0.45; }
  .dist-item.dim, .dist-item.dim a { color: var(--c-text-3); }
  .dist-bar-warn .dist-seg { opacity: 0.55; }
  .dist-legend { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-4); }
  .dist-item, .dist-item a {
    display: flex; align-items: baseline; gap: var(--sp-2);
    font-size: var(--text-sm); color: var(--c-text-2); text-decoration: none;
  }
  /* Rows of one height, whether an item is a link (a touch target) or plain text, with
     the text centred in both: after the shared rule, so baseline never wins and puts a
     plain item's text at the top while a link's sits in the middle. */
  .dist-item, .dist-item a { min-height: var(--touch-min); align-items: center; }
  .dist-item a:hover .dist-label, .dist-item a:focus-visible .dist-label { text-decoration: underline; }
  .dist-swatch {
    width: 10px; height: 10px; border-radius: 2px; flex: none;
    background: var(--tone-c, var(--c-neutral)); border: 1px solid var(--c-border);
  }
  /* A status icon beside its word (#597): never the only carrier of the status. */
  .dist-icon { color: var(--c-text-2); }
  .dist-value { font-weight: 700; color: var(--c-text); font-variant-numeric: tabular-nums; }
  .dist-pct { font-size: var(--text-xs); color: var(--c-text-3); }
  /* Unknown, partial and hidden: the grey hatch with its solid edge (components.css). */
  .dist-seg.hatch, .dist-swatch.hatch {
    background: var(--c-hatch), var(--c-surface);
    box-shadow: inset 0 0 0 1px var(--c-neutral);
    border-color: var(--c-neutral);
  }
  .dist-seg.hatch .dist-seg-text { color: var(--c-text); background: var(--c-surface); border-radius: 2px; }
  /* Unverified (#597): the dot grid, distinct from the hatch, with the same edge and plate. */
  .dist-seg.dots, .dist-swatch.dots {
    background: var(--c-dots), var(--c-surface);
    box-shadow: inset 0 0 0 1px var(--c-neutral);
    border-color: var(--c-neutral);
  }
  .dist-seg.dots .dist-seg-text { color: var(--c-text); background: var(--c-surface); border-radius: 2px; }
  .tone-ok { --tone-c: var(--c-ok); }
  .tone-warn { --tone-c: var(--c-warn); }
  .tone-err { --tone-c: var(--c-err); }
  .tone-info { --tone-c: var(--c-info); }
  .tone-neutral { --tone-c: var(--c-neutral); }
</style>
