<script>
  import { onDestroy } from 'svelte';
  import { buildCommands, flattenCommands, entityCommands, versionQuery } from './lib/commands.ts';
  import { createEntitySuggest } from './lib/entitySuggest.svelte.ts';
  import { hashForHref, fleetEntityUrl } from './lib/router.ts';
  import { scopeQuery } from './lib/scope.svelte.ts';
  import Glyph from './components/figure/Glyph.svelte';

  let { open = false, services = [], fleet = false, delivery = false, onClose, onAction } = $props();

  let query = $state('');
  let selectedIdx = $state(0);
  let inputEl = $state(null);
  let prevFocus = null;

  // On a Fleet host the palette finds entities itself (#600 P12): the reader's own first
  // (their scope, when it is not the fleet), then every kind. "name@3" or "name@1.3.9"
  // finds that service's contract versions.
  const KINDS = ['service', 'revision', 'owner', 'domain', 'offering', 'external', 'target'];
  const found = createEntitySuggest({ kinds: KINDS, limit: 25 });
  const mine = createEntitySuggest({ kinds: KINDS, limit: 25, query: () => { const q = scopeQuery(); return { viewScope: q.scope, teams: q.teams }; } });
  onDestroy(() => { found.destroy(); mine.destroy(); });
  const vq = $derived(versionQuery(query));
  $effect(() => {
    const text = fleet ? vq.text : '';
    found.search(text);
    if (scopeQuery().scope) mine.search(text); else mine.clear();
  });
  const hrefFor = (r) => (r.href ? hashForHref(r.href) : fleetEntityUrl(r.kind, r.key));
  const mineRows = $derived(entityCommands(mine.results, hrefFor, vq.version, 5));
  const foundRows = $derived(entityCommands(found.results.filter((r) => !mine.results.some((m) => m.kind === r.kind && m.key === r.key)), hrefFor, vq.version));

  // The entities opened from here lately, kept in this browser.
  const RECENTS = 'pacto.recents';
  const readRecents = () => { try { return JSON.parse(localStorage.getItem(RECENTS) || '[]'); } catch { return []; } };
  let recents = $state(readRecents());
  function remember(cmd) {
    recents = [cmd, ...recents.filter((c) => c.href !== cmd.href)].slice(0, 5);
    try { localStorage.setItem(RECENTS, JSON.stringify(recents)); } catch { /* private mode: kept for this page */ }
  }

  let groups = $derived(buildCommands(query, services, fleet, delivery, { mine: mineRows, recents, found: foundRows }));
  let flat = $derived(flattenCommands(groups));

  // The typed text, marked where it matches a row's label.
  function parts(label) {
    const q = query.trim().toLowerCase();
    const i = q ? label.toLowerCase().indexOf(q) : -1;
    return i < 0 ? [label, '', ''] : [label.slice(0, i), label.slice(i, i + q.length), label.slice(i + q.length)];
  }

  // Reset + focus each time the palette opens; restore focus on close.
  $effect(() => {
    if (open) {
      query = '';
      selectedIdx = 0;
      prevFocus = document.activeElement;
      queueMicrotask(() => inputEl?.focus());
    } else if (prevFocus) {
      prevFocus.focus?.();
      prevFocus = null;
    }
  });

  // The selected row stays in view as the arrows move it, so Enter never opens a
  // result the reader cannot see.
  let resultsEl = $state(null);
  $effect(() => { resultsEl?.querySelector(`#cp-opt-${selectedIdx}`)?.scrollIntoView?.({ block: 'nearest' }); });

  // Keep the selection in range as results shrink.
  $effect(() => { if (selectedIdx > flat.length - 1) selectedIdx = Math.max(0, flat.length - 1); });

  function activate(cmd) {
    if (!cmd) return;
    if (cmd.kind === 'entity') remember({ kind: cmd.kind, label: cmd.label, hint: cmd.hint, href: cmd.href, glyph: cmd.glyph });
    onClose?.();
    if (cmd.action) onAction?.(cmd.action, cmd);
    else if (cmd.href) location.hash = cmd.href;
  }

  function onKeydown(e) {
    if (e.key === 'ArrowDown') { e.preventDefault(); selectedIdx = Math.min(selectedIdx + 1, flat.length - 1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); selectedIdx = Math.max(selectedIdx - 1, 0); }
    else if (e.key === 'Enter') { e.preventDefault(); activate(flat[selectedIdx]); }
    else if (e.key === 'Escape') { e.preventDefault(); onClose?.(); }
    else if (e.key === 'Tab') {
      e.preventDefault();
      // Focus trap: cycle among input + result buttons
      const focusable = Array.from(e.currentTarget.closest('.cp-panel')?.querySelectorAll('input, button') || []);
      if (!focusable.length) return;
      const current = document.activeElement;
      const idx = focusable.indexOf(current);
      const next = e.shiftKey
        ? (idx <= 0 ? focusable.length - 1 : idx - 1)
        : (idx >= focusable.length - 1 ? 0 : idx + 1);
      focusable[next]?.focus();
    }
  }

  // Flat index of the first item in each group, so hover/selection line up.
  function baseIndex(gi) {
    let n = 0;
    for (let i = 0; i < gi; i++) n += groups[i].items.length;
    return n;
  }
</script>

{#if open}
  <!-- Only a click on the backdrop itself closes: one inside the panel targets the panel. -->
  <div class="cp-backdrop" data-motion onclick={(e) => { if (e.target === e.currentTarget) onClose(); }} role="presentation">
    <div
      class="cp-panel"
      data-motion
      role="dialog"
      aria-modal="true"
      aria-label="Command palette"
      tabindex="-1"
    >
      <div class="cp-input-row">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" width="16" height="16"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
        <input
          bind:this={inputEl}
          bind:value={query}
          type="text"
          placeholder="Jump to a page, service or action…"
          aria-label="Command palette search"
          role="combobox"
          aria-expanded="true"
          aria-controls="cp-list"
          aria-autocomplete="list"
          aria-activedescendant={flat.length ? `cp-opt-${selectedIdx}` : undefined}
          onkeydown={onKeydown}
        />
        <kbd>Esc</kbd>
      </div>
      <div class="cp-results" role="listbox" id="cp-list" bind:this={resultsEl}>
        <!-- The group heading names the kind once; no per-row kind label repeating it. -->
        {#if flat.length === 0}
          <div class="cp-empty">No results for "{query}"</div>
        {:else}
          {#each groups as g, gi}
            <div class="cp-group-label" id="cp-g-{gi}">{g.label}</div>
            {#each g.items as cmd, ii}
              {@const idx = baseIndex(gi) + ii}
              <button
                type="button"
                id={`cp-opt-${idx}`}
                class="cp-item"
                class:selected={idx === selectedIdx}
                role="option"
                aria-selected={idx === selectedIdx}
                onmouseenter={() => { selectedIdx = idx; }}
                onclick={() => activate(cmd)}
              >
                {#if cmd.glyph}<Glyph kind={cmd.glyph} />{/if}
                <span class="cp-item-label"><bdi>{parts(cmd.label)[0]}{#if parts(cmd.label)[1]}<mark>{parts(cmd.label)[1]}</mark>{/if}{parts(cmd.label)[2]}</bdi></span>
                {#if cmd.hint}<span class="cp-item-hint">{cmd.hint}</span>{/if}
              </button>
            {/each}
          {/each}
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .cp-backdrop {
    position: fixed; inset: 0; z-index: 1000;
    background: color-mix(in srgb, #000 45%, transparent);
    display: flex; align-items: flex-start; justify-content: center;
    padding-top: 12vh;
    animation: cp-fade 120ms ease-out both;
  }
  .cp-panel {
    width: min(560px, 92vw);
    background: var(--c-surface);
    border: 1px solid var(--c-border);
    border-radius: var(--radius-md, 10px);
    box-shadow: var(--shadow-md);
    overflow: hidden;
    animation: cp-rise 140ms ease-out both;
  }
  .cp-input-row {
    display: flex; align-items: center; gap: var(--sp-2);
    padding: var(--sp-3) var(--sp-4);
    border-bottom: 1px solid var(--c-border);
    color: var(--c-text-3);
  }
  .cp-input-row input {
    flex: 1; border: none; background: none; outline: none;
    font: inherit; font-size: var(--text-md, 1rem); color: var(--c-text);
  }
  .cp-input-row kbd {
    padding: 2px 7px; border-radius: 3px;
    background: var(--c-surface-hover); border: 1px solid var(--c-border);
    font-family: var(--font-sans); font-size: var(--text-xs); color: var(--c-text-3);
  }
  .cp-results { max-height: 52vh; overflow-y: auto; padding: var(--sp-2); }
  .cp-empty { padding: var(--sp-4); color: var(--c-text-3); font-size: var(--text-sm); }
  .cp-group-label {
    padding: 8px var(--sp-3) 4px; color: var(--c-text-3);
    font: var(--role-label-font); font-variant-caps: var(--role-label-caps); letter-spacing: var(--role-label-tracking);
  }
  .cp-item {
    display: flex; align-items: center; gap: var(--sp-2); width: 100%;
    padding: var(--sp-2) var(--sp-3); border: none; border-radius: var(--radius-xs);
    background: none; color: var(--c-text); font: inherit; font-size: var(--text-sm);
    text-align: left; cursor: pointer; min-height: var(--touch-min);
  }
  .cp-item.selected { background: var(--c-surface-hover); }
  .cp-item-label { font-weight: 500; min-inline-size: 0; overflow-wrap: anywhere; }
  .cp-item-label mark { background: none; color: var(--c-accent); font-weight: 700; }
  .cp-item-hint { margin-inline-start: auto; }
  .cp-item-hint { color: var(--c-text-3); font-size: var(--text-xs); }
  @keyframes cp-fade { from { opacity: 0; } to { opacity: 1; } }
  @keyframes cp-rise { from { opacity: 0; transform: translateY(-6px); } to { opacity: 1; transform: none; } }
</style>
