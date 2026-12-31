<script lang="ts">
  import { afterPress } from '../../../lib/afterPress.ts';
  // audSaved(): the Audit log views you saved, in this browser, and the field that saves one. Each one renames in place and
  // removes (#600 M13c2); a name another view holds is refused at the field (the server label rule). Unified audit round 2 V18 (RC27, RC05): a
  // log with no filter has no view to save (it would be the whole log under a name), so Save is offered once a filter is
  // set, never refused by a rule of this form (R15-forms, survivor 3); the name's one validation result drives the message
  // and the button, the name field has a visible label, and a removal offers Undo in the one toast.
  import { toast } from '../../ui.svelte.ts';
  import { validation } from '../../kit/validation.ts';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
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
  let vname = $state('');
  let tried = $state(false);
  // R15-forms (RC05): a view's name is judged by the server's label rule (POST /api/field-check): at most 60 characters and
  // none another view in this browser holds (sent as held, refused as taken)
  const sc = new FieldCheck(() => (vname.trim() ? ruleCheck('label', 'saved view', vname, 'name', { held: views.map((x) => x.n) }) : null));
  const v = $derived(validation([...sc.rules]));
  function save() {
    tried = true;
    if (!v.ok) return;
    onsave?.(vname.trim() || auto); vname = ''; tried = false;
  }
  // a rename is judged by the same rule, against the names the other views hold
  let renameTo = $state(''), renameTried = $state(false);
  const rc = new FieldCheck(() => (editing && renameTo.trim() && renameTo.trim() !== editing ? ruleCheck('label', 'saved view', renameTo, 'rename', { held: views.filter((x) => x.n !== editing).map((x) => x.n) }) : null));
  const rv = $derived(validation([...rc.rules]));
  const edit = (n: string) => { editing = n; renameTo = n; renameTried = false; };
  function done(from: string, to: string) {
    if (editing !== from) return; // the blur of an input Enter already closed
    to = to.trim(); renameTo = to;
    if (to && to !== from && !rv.ok) { renameTried = true; return; }
    if (to && to !== from) onrename?.(from, to);
    editing = ''; renameTried = false;
  }
  function remove(x: View) {
    const at = views.indexOf(x);
    onremove?.(x.n);
    toast(`Removed the saved view "${x.n}"`, { ms: 6000, act: ['Undo', () => { onrestore?.(x, at); toast(`Restored the saved view "${x.n}"`); }] });
  }
</script>

{#if filtered}<div class="actions aud-sv"><label class="fld"><span>View name</span><input data-aud-name placeholder={auto} bind:value={vname} autocomplete="off" spellcheck="false" aria-invalid={v.invalid('name', tried)} aria-describedby={tried && !v.ok ? 'aud-sv-why' : undefined} onkeydown={(e) => e.key === 'Enter' && save()}></label><button type="button" class="btn" data-aud-save="1" aria-disabled={!v.ok ? 'true' : undefined} aria-describedby={v.why ? 'aud-sv-why' : undefined} onclick={save}>Save this view</button>{#if v.why}<span class="more" id="aud-sv-why" role={tried ? 'alert' : undefined}>{v.why}</span>{/if}</div>
{:else}<p class="more aud-sv" data-aud-nofilter>Filter the log to save a view of it: a saved view keeps its filters.</p>{/if}
{#if views.length}<nav class="chips aud-saved" aria-labelledby="aud-saved-l"><span class="more" id="aud-saved-l">Saved views</span>{#each views as x (x.n)}{#if editing === x.n}<input class="chip" value={x.n} aria-label="Rename the saved view {x.n}" aria-invalid={rv.invalid('rename', renameTried)} autocomplete="off" {@attach (el) => el.focus()} oninput={(e) => (renameTo = e.currentTarget.value)} onkeydown={(e) => { if (e.key === 'Enter') done(x.n, e.currentTarget.value); else if (e.key === 'Escape') { editing = ''; renameTried = false; } }} onblur={(e) => { const v = e.currentTarget.value; afterPress(() => done(x.n, v)); }}>{:else}<span class="aud-sv-one"><a class="chip" href={x.h} title={x.n} aria-current={shown(x) ? 'page' : undefined} data-saved-active={shown(x) ? '1' : undefined}>{#if shown(x)}<span class="g g-ok" aria-hidden="true">✓</span> {/if}{x.n}{#if shown(x)}<span class="visually-hidden">, shown now</span>{/if}</a><button type="button" class="icon-btn" data-savedren={x.n} aria-label="Rename the saved view {x.n}" title="Rename" onclick={() => edit(x.n)}>✎</button><button type="button" class="icon-btn" data-savedrm={x.n} aria-label="Remove the saved view {x.n}" title="Remove" onclick={() => remove(x)}>✕</button></span>{/if}{/each}{#if renameTried && rv.of('rename')}<span class="ferr" role="alert" data-code={rc.at('rename')[0]?.code}>{rv.of('rename')}</span>{/if}</nav>{/if}

<style>
  /* V44: a long saved-view name never widens the page (905 px at 390): the chip truncates, its title holds the full name */
  .aud-saved { flex-wrap: wrap; max-width: 100%; }
  .aud-sv-one { display: inline-flex; align-items: center; min-width: 0; max-width: 100%; }
  .aud-sv-one .chip { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 24ch; }
  .aud-sv-one .chip[aria-current] { border-color: var(--c-accent); color: var(--c-accent); font-weight: var(--weight-medium); }
</style>
