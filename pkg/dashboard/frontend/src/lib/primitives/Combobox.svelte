<script lang="ts">
  // The themed free-text combobox (#600, in place of a native datalist): a text field
  // that suggests the options matching what is typed, anywhere in the value or label,
  // and still takes any other text. ArrowDown opens and moves, ArrowUp moves, Enter
  // picks the active suggestion, Escape and Tab close, a click outside closes.
  import { tick } from 'svelte';

  export type Option = { value: string; label?: string };
  interface Props {
    value?: string;
    options?: Option[];
    /** The element, for a caller that moves focus to it. */
    input?: HTMLInputElement | null;
    testid?: string;
    placeholder?: string;
    maxlength?: number;
    invalid?: boolean;
    describedby?: string;
  }
  let {
    value = $bindable(''), options = [], input = $bindable(null), testid = undefined,
    placeholder = undefined, maxlength = undefined, invalid = false, describedby = undefined,
  }: Props = $props();

  // ponytail: the first 50 matches; typing narrows the rest.
  const SHOWN = 50;
  const uid = `cb-${Math.random().toString(36).slice(2, 9)}`;
  let open = $state(false);
  let active = $state(-1);
  let root: HTMLElement | undefined = $state();
  let list: HTMLElement | undefined = $state();

  const matches = $derived.by(() => {
    const q = value.trim().toLowerCase();
    const hit = (o: Option) => o.value.toLowerCase().includes(q) || (o.label ?? '').toLowerCase().includes(q);
    return (q ? options.filter(hit) : options).slice(0, SHOWN);
  });
  const shown = $derived(open && matches.length > 0);

  async function move(to: number) {
    open = true;
    active = Math.min(Math.max(to, 0), matches.length - 1);
    await tick();
    list?.querySelector(`#${uid}-o${active}`)?.scrollIntoView?.({ block: 'nearest' });
  }
  function pick(o: Option | undefined) {
    if (!o) return;
    value = o.value;
    open = false;
    active = -1;
  }
  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') { e.preventDefault(); move(open ? active + 1 : 0); }
    else if (e.key === 'ArrowUp' && shown) { e.preventDefault(); move(active - 1); }
    else if (e.key === 'Enter' && shown && active >= 0) { e.preventDefault(); pick(matches[active]); }
    else if (e.key === 'Escape' && shown) { e.preventDefault(); e.stopPropagation(); open = false; }
    else if (e.key === 'Tab') open = false;
  }
  function outside(e: PointerEvent) {
    if (open && root && !root.contains(e.target as Node)) open = false;
  }
</script>

<svelte:window onpointerdown={outside} />

<span class="cb" bind:this={root}>
  <input bind:this={input} bind:value class="input" type="text" role="combobox" autocomplete="off" {placeholder} {maxlength}
    aria-autocomplete="list" aria-expanded={shown} aria-controls={shown ? `${uid}-list` : undefined}
    aria-activedescendant={shown && active >= 0 ? `${uid}-o${active}` : undefined}
    aria-invalid={invalid ? 'true' : undefined} aria-describedby={describedby} data-testid={testid}
    oninput={() => { open = true; active = -1; }} {onkeydown} />
  {#if shown}
    <ul bind:this={list} id={`${uid}-list`} role="listbox" class="cb-pop" onmousedown={(e) => e.preventDefault()}>
      {#each matches as o, i (o.value)}
        <!-- svelte-ignore a11y_click_events_have_key_events (the field owns the keys) -->
        <li id={`${uid}-o${i}`} role="option" aria-selected={i === active} class:cb-active={i === active} data-value={o.value}
          onpointermove={() => { active = i; }} onclick={() => pick(o)}
          ><bdi>{o.value}</bdi>{#if o.label && o.label !== o.value}<span class="cb-label"><bdi>{o.label}</bdi></span>{/if}</li>
      {/each}
    </ul>
  {/if}
</span>

<style>
  .cb { position: relative; display: flex; flex-direction: column; min-inline-size: 0; }
  .cb-pop {
    position: absolute; inset-block-start: calc(100% + var(--sp-1)); inset-inline-start: 0; z-index: var(--z-dropdown);
    min-inline-size: 100%; max-inline-size: min(28rem, calc(100vw - var(--sp-5))); max-block-size: 18rem; overflow-y: auto;
    list-style: none; margin: 0; padding: var(--sp-1);
    border: 1px solid var(--c-border); border-radius: var(--radius-sm);
    background: var(--c-surface-raised); box-shadow: var(--shadow-md);
  }
  li {
    display: flex; gap: var(--sp-2); align-items: baseline;
    padding: var(--sp-2) var(--sp-3); border-radius: var(--radius-xs);
    color: var(--c-text); font-size: var(--text-sm); cursor: pointer; overflow-wrap: anywhere;
  }
  li.cb-active { background: var(--c-surface-hover); }
  .cb-label { color: var(--c-text-3); font-size: var(--text-xs); }
</style>
