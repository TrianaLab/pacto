<script lang="ts">
  // audSaved(): the Audit log views you saved, in this browser, and the field that saves one. Each one renames in place and
  // removes (#600 M13c2); a name another view holds is refused at the field. Unified audit round 2 V18 (RC27, RC05): Save
  // refuses a view with no filter (it would be the whole log under a name), one validation result drives the message and
  // the button, the name field has a visible label, and a removal offers Undo in the one toast.
  import { toast } from '../../ui.svelte.ts';
  import { validation } from '../../kit/validation.ts';
  type View = { n: string; h: string };
  // cur: the address a view saved now would keep: the saved view it equals is marked as the one shown (R6-40)
  let { views, auto = '', filtered = true, cur = '', onsave, onrename, onremove, onrestore }: {
    views: View[]; cur?: string;
    // auto: the name made of the filters, used when the field is empty; filtered: the log shows fewer than every event
    auto?: string; filtered?: boolean;
    onsave?: (name: string) => void; onrename?: (from: string, to: string) => void; onremove?: (n: string) => void; onrestore?: (v: View, at: number) => void;
  } = $props();
  // R10-36: a saved view is the one shown when it keeps the same filters as the address, whatever their order or an empty
  // value (focus, a page): the chip says so in words and by its mark
  const norm = (h: string) => { const q = new URLSearchParams(h.split('?')[1] ?? ''); return [...q].filter(([k, v]) => v && k !== 'focus' && k !== 'ap').map(([k, v]) => `${k}=${v.split(',').sort().join(',')}`).sort().join('&'); };
  const shown = (x: View) => norm(x.h) === norm(cur);
  let editing = $state('');
  let err = $state('');
  let vname = $state('');
  let tried = $state(false);
  // a view lives in this browser only: no server judges its name, so no rule here counts its characters (R15-forms)
  const v = $derived(validation([['name', !filtered, 'Choose a filter first: a view with no filter is the whole log.']]));
  function save() {
    tried = true;
    if (!v.ok) return;
    onsave?.(vname.trim() || auto); vname = ''; tried = false;
  }
  function done(from: string, to: string) {
    if (editing !== from) return; // the blur of an input Enter already closed
    to = to.trim();
    if (to.length > 60) { err = 'Use at most 60 characters.'; return; }
    if (to && to !== from && views.some((x) => x.n === to)) { err = `"${to}" is already a saved view: pick another name.`; return; }
    if (to && to !== from) onrename?.(from, to);
    editing = ''; err = '';
  }
  function remove(x: View) {
    const at = views.indexOf(x);
    onremove?.(x.n);
    toast(`Removed the saved view "${x.n}"`, { ms: 6000, act: ['Undo', () => { onrestore?.(x, at); toast(`Restored the saved view "${x.n}"`); }] });
  }
</script>

<div class="actions aud-sv"><label class="fld"><span>View name</span><input data-aud-name placeholder={auto} bind:value={vname} autocomplete="off" spellcheck="false" aria-invalid={tried && !v.ok ? 'true' : undefined} aria-describedby={tried && !v.ok ? 'aud-sv-why' : undefined} onkeydown={(e) => e.key === 'Enter' && save()}></label><button type="button" class="btn" data-aud-save="1" aria-disabled={!v.ok ? 'true' : undefined} onclick={save}>Save this view</button>{#if !v.ok && (tried || !filtered)}<span class="more" id="aud-sv-why" role={tried ? 'alert' : undefined}>{v.why}</span>{/if}</div>
{#if views.length}<nav class="chips aud-saved" aria-labelledby="aud-saved-l"><span class="more" id="aud-saved-l">Saved views</span>{#each views as x (x.n)}{#if editing === x.n}<input class="chip" value={x.n} aria-label="Rename the saved view {x.n}" aria-invalid={err ? 'true' : undefined} autocomplete="off" {@attach (el) => el.focus()} onkeydown={(e) => { if (e.key === 'Enter') done(x.n, e.currentTarget.value); else if (e.key === 'Escape') { editing = ''; err = ''; } }} onblur={(e) => done(x.n, e.currentTarget.value)}>{:else}<span class="aud-sv-one"><a class="chip" href={x.h} title={x.n} aria-current={shown(x) ? 'page' : undefined} data-saved-active={shown(x) ? '1' : undefined}>{#if shown(x)}<span class="g g-ok" aria-hidden="true">✓</span> {/if}{x.n}{#if shown(x)}<span class="visually-hidden">, shown now</span>{/if}</a><button type="button" class="icon-btn" data-savedren={x.n} aria-label="Rename the saved view {x.n}" title="Rename" onclick={() => (editing = x.n)}>✎</button><button type="button" class="icon-btn" data-savedrm={x.n} aria-label="Remove the saved view {x.n}" title="Remove" onclick={() => remove(x)}>✕</button></span>{/if}{/each}{#if err}<span class="ferr" role="alert">{err}</span>{/if}</nav>{/if}

<style>
  /* V44: a long saved-view name never widens the page (905 px at 390): the chip truncates, its title holds the full name */
  .aud-saved { flex-wrap: wrap; max-width: 100%; }
  .aud-sv-one { display: inline-flex; align-items: center; min-width: 0; max-width: 100%; }
  .aud-sv-one .chip { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 24ch; }
  .aud-sv-one .chip[aria-current] { border-color: var(--c-accent); color: var(--c-accent); font-weight: var(--weight-medium); }
</style>
