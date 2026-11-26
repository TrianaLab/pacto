<script>
  // The one completeness ring (#600 Decision 4): one arc per checklist section of
  // fleet.ServiceCompleteness, in the section's state, and "N/M declared" in the
  // middle. The service and contract pages both draw it from the same model, so they
  // never disagree. The ring is decoration: the rows beside it say every state in words.
  /** @type {{ sections: { section: string, state: string }[] }} */
  let { sections } = $props();
  const R = 16;
  const C = 2 * Math.PI * R;
  const n = $derived(sections.length);
  const declared = $derived(sections.filter((x) => x.state === 'declared').length);
  // A small gap between arcs keeps neighbouring sections of one state apart; the first
  // arc starts at twelve o'clock.
  const GAP = 1.5;
  const arc = $derived(n ? C / n : 0);
</script>

{#if n}
  <span class="cring" data-testid="completeness-ring" aria-hidden="true">
    <svg viewBox="0 0 40 40" focusable="false">
      {#each sections as x, i (x.section)}
        <circle class="cring-arc" data-state={x.state} cx="20" cy="20" r={R}
          stroke-dasharray={`${Math.max(arc - GAP, 0.5)} ${C}`} stroke-dashoffset={C / 4 - i * arc} />
      {/each}
    </svg>
    <span class="cring-n">{declared}/{n}</span>
  </span>
{/if}

<style>
  .cring { display: grid; place-items: center; inline-size: 4.5rem; block-size: 4.5rem; flex: none; }
  .cring > * { grid-area: 1 / 1; }
  .cring svg { inline-size: 100%; block-size: 100%; }
  .cring-n { font-size: var(--text-sm); font-variant-numeric: tabular-nums; color: var(--c-text); }
  .cring-arc { fill: none; stroke-width: 5; stroke: var(--c-neutral); }
  .cring-arc[data-state='declared'] { stroke: var(--c-ok); }
  .cring-arc[data-state='missing'] { stroke: var(--c-warn); }
  .cring-arc[data-state='inferred'] { stroke: var(--c-text-3); }
</style>
