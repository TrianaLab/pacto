<script>
  // ProblemGlyph (#600 D4): the ✕ ▲ ? of a problem as its own target, at least 24 by 24
  // (44 on a coarse pointer), whose accessible name starts with the glyph it shows
  // ("✕ billing-gateway range ^1.8 excludes 2.7.16: explain cause"). It opens the
  // problem's drill. An ok state draws nothing: there is no problem to explain.
  // ponytail: HTML only; an SVG figure that needs one in its drawing adds an svg-namespace twin.
  import { STATE_GLYPH, partState } from '../lib/status.ts';

  /** @type {{ state: string, subject: string, reason: string, href: string }} */
  let { state, subject, reason, href } = $props();

  const s = $derived(partState(state));
  const glyph = $derived(STATE_GLYPH[s]);
</script>

{#if s !== 'ok'}
  <a {href} class="pg t-{s}" aria-label="{glyph} {subject} {reason}: explain cause" title={reason} data-testid="problem-glyph">{glyph}</a>
{/if}

<style>
  .pg {
    display: inline-grid; place-items: center; flex-shrink: 0; min-inline-size: 24px; min-block-size: 24px;
    border-radius: 50%; font-weight: 700; text-decoration: none; color: var(--tone, var(--c-text-2));
  }
  .pg.t-err { --tone: var(--c-err); }
  .pg.t-warn { --tone: var(--c-warn); }
  .pg:hover, .pg:focus-visible { background: var(--c-surface-inset); }
  @media (pointer: coarse) { .pg { min-inline-size: 44px; min-block-size: 44px; } }
</style>
