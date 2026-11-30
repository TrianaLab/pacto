<script>
  import { kindLabel } from '../lib/entityLabels.ts';
  import { abbreviateDigests, plainIds } from '../lib/format.ts';
  import { identityContext, primaryLabel } from '../lib/identityContext.ts';
  import { formatRelative } from '../lib/dateFormat.ts';
  import EntityStatusBadge from './EntityStatusBadge.svelte';
  import IdentityBadge from './IdentityBadge.svelte';
  import Glyph from './figure/Glyph.svelte';
  import { KIND_GLYPH } from '../lib/figure.ts';
  import { STATE_GLYPH, STATE_WORD, partState } from '../lib/status.ts';

  // The ONE page/entity header in the product.
  //
  // Entity pages used to have no visible page title at all: the h1 was
  // visually-hidden for the accessibility tree, and the visible identity was the
  // same inline `EntityIdentity` a list row uses -- 14px, weight 600, which is
  // exactly what every section title on the page rendered at. The page was
  // outranked by its own contents, and a reader arriving from a list had nothing
  // that said "you are HERE now".
  //
  // Fixing that by enlarging EntityIdentity was not an option: the same component
  // renders inline in tables, cards and drawers, where a page-size label would be
  // absurd. So the page-level treatment lives here, and the two share the
  // disambiguation logic (lib/identityContext) rather than the styling.
  //
  // `ref` is a product EntityRef and drives kind, name and disambiguating context.
  // `title` overrides the name for non-entity pages (Overview, Services, ...), which
  // pass no ref at all and just want the one page-title grammar.
  //
  // `titlePrefix` is announced and titled but not painted. The kind is visible in the
  // eyebrow, so repeating "Service:" in the visible title would be the same word twice
  // -- but `document.title` is mirrored from the h1 (lib/pageTitle), and a tab reading
  // "payments-service" without its kind is ambiguous among ten Pacto tabs.
  //
  // `count` is the population this page is showing ("47 contract revisions"), already
  // pluralized by the caller because only the caller knows the noun. Every list route
  // had grown its own markup and class for it (`sv-total`, `lv-total`, `av-total`), so
  // the same fact sat at three sizes in three places.
  let {
    ref = null,
    title = '',
    titlePrefix = '',
    kind = '',
    status = '',
    showStatus = true,
    subtitle = '',
    eyebrow = '',
    count = '',
    countTestid = '',
    actions = [],
    // Snapshot freshness, from the product meta the page already loaded. Every view is
    // polled on a timer, so the reader's real question is "am I looking at now?" --
    // `revalidating` was decided by decideViewState for exactly this and, until this
    // line existed, was computed on every page and rendered on none. A poll says so in
    // words rather than by a spinner: a spinner is motion that reports no problem, and
    // this product spends motion on problems (see the RATION in styles/tokens.css).
    asOf = '',
    revalidating = false,
    // A page turn in flight: the rows on screen are the page being left, so the line
    // says the next one is coming rather than that the data is being re-checked.
    paging = false,
    // The landing hero's isometric grid behind the header (.iso-backdrop). Identity,
    // so only a page whose answer is on screen passes it: a loading or failed page
    // stays plain.
    backdrop = false,
    // The kind glyph beside the title (SPEC 3, Glyph): an entity page's own kind, or the
    // kind a list page lists. Decoration: the eyebrow and title name it in words.
    glyph = '',
    // An entity's worst status part (#600 D7), shown instead of its compliance word so
    // the header and the status strip below it tell one truth: ok, warn, err or unknown.
    state = '',
    // The field-homes id of the subtitle, for the field coverage test.
    subtitleField = '',
    // The rest of the one header action row (#600 P37c): Agent prompt, the overflow and
    // { } Code, after the page's own actions.
    tools = undefined,
    children,
  } = $props();

  const heading = $derived(plainIds(title || primaryLabel(ref)));
  const shownKind = $derived(kind || ref?.kind || '');
  const glyphKind = $derived(glyph || (shownKind in KIND_GLYPH ? shownKind : ''));
  const context = $derived(ref ? identityContext(ref) : []);
  const shownStatus = $derived(status || ref?.status || '');
  // Reads `revalidating` too, so the age recomputes each poll instead of freezing at
  // whatever it said when `asOf` last changed.
  const age = $derived(revalidating ? '' : formatRelative(asOf));
</script>

<header class="page-hd" class:iso-backdrop={backdrop}>
  {#if shownKind || eyebrow || context.length}
    <p class="page-hd-eyebrow t-label">
      {#if eyebrow}{eyebrow}{:else if shownKind}{kindLabel(shownKind)}{/if}
      {#each context as bit}<span class="page-hd-dot" aria-hidden="true">·</span><span class="page-hd-ctx" title={abbreviateDigests(bit) === bit ? undefined : bit}><bdi data-format={abbreviateDigests(bit) === bit ? undefined : "short"}>{abbreviateDigests(bit)}</bdi></span>{/each}
    </p>
  {/if}

  <div class="page-hd-title-row">
    {#if glyphKind}<span class="page-hd-glyph"><Glyph kind={glyphKind} size="md" /></span>{/if}
    <h1 class="t-page-title" data-testid="page-title" data-landmark="title">{#if titlePrefix}<span class="visually-hidden">{`${titlePrefix}: `}</span>{/if}{heading}</h1>
    <!-- The page's own title is the name too: an inferred one says so and where it
         came from here as it does in every list row (EntityIdentity). -->
    {#if !title && ref?.nameInferred}<span data-testid="page-name-inferred"><IdentityBadge label="inferred name" title={`Name inferred from ${ref.nameInferred.source}`} describe /></span>{/if}
    {#if state}
      <span class="page-hd-state st-{partState(state)}" data-testid="header-state" data-state={partState(state)}><span aria-hidden="true">{STATE_GLYPH[partState(state)]}</span> {STATE_WORD[partState(state)]}</span>
    {:else if showStatus && shownStatus}
      <EntityStatusBadge kind={shownKind} status={shownStatus} />
    {/if}
    {#if count}<span class="page-hd-count t-meta" data-testid={countTestid || undefined}>{count}</span>{/if}
  </div>

  {#if subtitle}<p class="page-hd-sub t-body-2" data-field={subtitleField || undefined}>{subtitle}</p>{/if}

  <!-- No aria-live: a poll every few seconds would announce "Checking for changes" over
       whatever the reader was actually reading. It is a glanceable fact, not an event.
       A poll only rewords the age line it replaces: on a page with no age it shows
       nothing, so a live tick never adds a line and moves the page (#600 P36d). -->
  {#if paging || age || (revalidating && asOf)}
    <p class="page-hd-age t-meta" data-testid="snapshot-age">
      {paging ? 'Loading another page…' : revalidating ? 'Checking for changes…' : `Data as of ${age}`}
    </p>
  {/if}

  {#if actions.length || tools}
    <div class="page-hd-actions" data-testid="page-actions">
      <!-- A page action is a link; one marked button opens its page from a button, as the mockup draws it. -->
      {#each actions as act}{#if act.button}<button type="button" class="page-hd-action" class:page-hd-primary={act.primary} data-testid={act.testid} onclick={() => { location.hash = act.href; }}>{act.label}</button>{:else}<a class="page-hd-action" class:page-hd-primary={act.primary} href={act.href} target={act.external ? '_blank' : undefined} rel={act.external ? 'noopener noreferrer' : undefined} data-testid={act.testid ?? (act.external ? 'portal-link' : undefined)}>{act.label}</a>{/if}{/each}
      {@render tools?.()}
    </div>
  {/if}

  {@render children?.()}
</header>

<style>
  /* Whitespace, not another border, is what separates the page from its first
     section: the header owns a generous bottom gap and nothing
     else on the page is allowed to sit that far apart. */
  .page-hd { display: flex; flex-direction: column; gap: var(--sp-2); margin-bottom: var(--sp-3); }
  .page-hd-eyebrow { margin: 0; display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .page-hd-dot { color: var(--c-text-3); }
  .page-hd-ctx { text-transform: none; letter-spacing: normal; overflow-wrap: anywhere; }
  .page-hd-title-row { display: flex; align-items: center; gap: var(--sp-3); flex-wrap: wrap; }
  .page-hd-title-row :global(h1) { margin: 0; }
  .page-hd-glyph { display: inline-flex; color: var(--c-text-2); }
  .page-hd-count { font-variant-numeric: tabular-nums; }
  .page-hd-state { display: inline-flex; gap: var(--sp-2); align-items: baseline; padding: 2px 8px; border: 1px solid var(--tone, var(--c-border)); border-radius: var(--radius-xs); color: var(--tone, var(--c-text-2)); font-size: var(--text-sm); font-weight: 600; }
  .page-hd-state.st-err { --tone: var(--c-err); }
  .page-hd-state.st-warn { --tone: var(--c-warn); }
  .page-hd-state.st-unknown { border-style: dashed; }
  .page-hd-sub { margin: 0; max-width: 72ch; overflow-wrap: anywhere; }
  /* Tint only: the word swaps between "Checking for changes" and an age on every poll,
     and a line that also slid or faded would be the busiest thing on a quiet page. */
  .page-hd-age { margin: 0; color: var(--c-text-3); transition: var(--motion-flip); transition-property: color; }
  .page-hd-actions { display: flex; gap: var(--sp-2); flex-wrap: wrap; align-items: center; margin-top: var(--sp-1); }
  .page-hd-action {
    text-decoration: none; font-size: var(--text-sm); color: var(--c-accent);
    border: 1px solid var(--c-accent-border); background: var(--c-accent-bg);
    padding: 4px 12px; border-radius: var(--radius-sm);
    min-height: var(--touch-min); display: inline-flex; align-items: center;
  }
  button.page-hd-action { font: inherit; font-size: var(--text-sm); cursor: pointer; }
  .page-hd-action:hover { border-color: var(--c-accent); }
  /* The one primary action of the row: filled, the rest stay outlined. */
  .page-hd-primary { color: var(--c-on-accent); background: var(--c-accent); border-color: var(--c-accent); }
</style>
