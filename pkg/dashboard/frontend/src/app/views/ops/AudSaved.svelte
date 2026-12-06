<script lang="ts">
  // The mockup's audSaved(): the Audit log views you saved, in this browser. Each one renames in place and removes
  // (#600 M13c2); a name another view holds is refused at the field.
  let { views, onrename, onremove }: { views: { n: string; h: string }[]; onrename?: (from: string, to: string) => void; onremove?: (n: string) => void } = $props();
  let editing = $state('');
  let err = $state('');
  function done(from: string, to: string) {
    if (editing !== from) return; // the blur of an input Enter already closed
    to = to.trim();
    if (to && to !== from && views.some((v) => v.n === to)) { err = `"${to}" is already a saved view: pick another name.`; return; }
    if (to && to !== from) onrename?.(from, to);
    editing = ''; err = '';
  }
</script>

{#if views.length}<nav class="chips aud-saved" aria-label="Saved views">{#each views as v (v.n)}{#if editing === v.n}<input class="chip" value={v.n} aria-label="Rename the saved view {v.n}" aria-invalid={err ? 'true' : undefined} autocomplete="off" {@attach (el) => el.focus()} onkeydown={(e) => { if (e.key === 'Enter') done(v.n, e.currentTarget.value); else if (e.key === 'Escape') { editing = ''; err = ''; } }} onblur={(e) => done(v.n, e.currentTarget.value)}>{:else}<a class="chip" href={v.h}>{v.n}</a><button type="button" class="icon-btn" data-savedren={v.n} aria-label="Rename the saved view {v.n}" onclick={() => (editing = v.n)}>✎</button><button type="button" class="icon-btn" data-savedrm={v.n} aria-label="Remove the saved view {v.n}" onclick={() => onremove?.(v.n)}>✕</button>{/if}{/each}{#if err}<span class="ferr" role="alert">{err}</span>{/if}</nav>{/if}
