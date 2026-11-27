<script>
  // JumpTo (#600 P21, N9): one field to land on a revision by version, digest prefix
  // (7 characters or more), signer or date (YYYY-MM-DD), with the named anchors beside
  // it. A themed combobox: typing offers the anchors that match and the text itself;
  // arrows choose, Enter jumps, Escape closes. The server finds the revision and turns
  // to its page.
  /** @type {{ anchors: { id: string, label: string, jump: string, why: string }[], value?: string, onjump: (q: string) => void }} */
  let { anchors, value = '', onjump } = $props();

  const id = $props.id();
  let text = $state('');
  let expanded = $state(false);
  let active = $state(0);
  $effect(() => { text = value; });
  const q = $derived(text.trim().toLowerCase());
  const options = $derived([
    ...(q ? [{ id: 'typed', label: `Jump to “${text.trim()}”`, jump: text.trim(), why: '' }] : []),
    ...anchors.filter((a) => a.jump && (!q || a.label.toLowerCase().includes(q) || a.jump.toLowerCase().includes(q))).map((a) => ({ ...a, label: `${a.label}: ${a.jump}` })),
  ]);
  function choose(o) {
    expanded = false;
    if (o?.jump) onjump(o.jump);
  }
  function key(e) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      expanded = true;
      active = (active + (e.key === 'ArrowDown' ? 1 : -1) + options.length) % Math.max(1, options.length);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      choose(expanded ? options[active] : options[0]);
    } else if (e.key === 'Escape') {
      expanded = false;
    }
  }
</script>

<div class="jt" data-testid="history-jump">
  <div class="jt-box">
    <input class="input jt-input" type="text" role="combobox" aria-expanded={expanded && options.length > 0} aria-controls={`${id}-list`} aria-autocomplete="list"
      aria-activedescendant={expanded && options[active] ? `${id}-o${active}` : undefined} aria-label="Jump to a version, digest, signer or date"
      placeholder="Jump to a version, digest, signer or date" bind:value={text} oninput={() => { expanded = true; active = 0; }} onkeydown={key}
      onblur={() => setTimeout(() => { expanded = false; }, 150)} data-testid="history-jump-input" />
    {#if expanded && options.length}
      <ul class="jt-list" id={`${id}-list`} role="listbox" data-popup aria-label="Jump suggestions">
        {#each options as o, i (o.id)}
          <li id={`${id}-o${i}`} role="option" aria-selected={i === active} class:jt-on={i === active} onpointerdown={(e) => { e.preventDefault(); choose(o); }}><bdi>{o.label}</bdi></li>
        {/each}
      </ul>
    {/if}
  </div>
  <div class="jt-anchors" role="group" aria-label="Anchors">
    {#each anchors as a (a.id)}
      <button type="button" class="btn btn-sm" disabled={!a.jump} title={a.why || `Jump to ${a.jump}`} onclick={() => onjump(a.jump)} data-testid={`history-anchor-${a.id}`}>{a.label}</button>
    {/each}
  </div>
</div>

<style>
  .jt { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; min-inline-size: 0; }
  .jt-box { position: relative; flex: 1 1 16rem; min-inline-size: 0; max-inline-size: 26rem; }
  .jt-input { inline-size: 100%; }
  .jt-list { position: absolute; z-index: 20; inset-inline: 0; inset-block-start: calc(100% + 2px); margin: 0; padding: var(--sp-1) 0; list-style: none;
    background: var(--c-surface-raised); border: 1px solid var(--c-border); border-radius: var(--radius-sm); box-shadow: var(--shadow-md); }
  .jt-list li { padding: var(--sp-1) var(--sp-3); cursor: pointer; overflow-wrap: anywhere; font-size: var(--text-sm); min-block-size: 1.5rem; }
  .jt-on { background: var(--c-accent-bg); }
  .jt-anchors { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
</style>
