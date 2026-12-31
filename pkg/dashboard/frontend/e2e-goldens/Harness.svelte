<script lang="ts">
  // One golden state per page. The markup is the shared kit's own classes (kit.css, shell.css, iso.css) and the
  // drawings come from the components every scene uses, so the goldens judge the real rules, never a copy.
  import IsoDefs from '../src/app/iso/IsoDefs.svelte';
  import IsoMini from '../src/app/iso/IsoMini.svelte';
  import { defs, type St } from '../src/app/iso/geo.ts';
  let { state }: { state: string } = $props();
  const TONES = ['', 'ok', 'warn', 'err', 'info', 'acc'];
  const STATES: St[] = ['ok', 'attention', 'unknown', 'breaking'];
  const kinds = defs().map(([k]) => k as string);
</script>

<main id="g" data-golden={state}>
  {#if state === 'pills'}
    <p>{#each TONES as t (t)}<span class="pill {t}">{t || 'neutral'}</span> {/each}</p>
  {:else if state === 'buttons'}
    <p>
      <button type="button" class="btn">Default</button>
      <button type="button" class="btn primary">Primary</button>
      <button type="button" class="btn" aria-pressed="true">Pressed</button>
      <button type="button" class="btn" disabled>Disabled</button>
      <button type="button" class="btn" data-focus>Focus</button>
    </p>
  {:else if state === 'fields'}
    <fieldset class="fld"><legend>Fields</legend>
      <label class="fld">Empty <input type="text" /></label>
      <label class="fld">Filled <input type="text" value="payments-service" /></label>
      <label class="fld" data-changed>Changed <input type="text" value="orders-service" /></label>
      <label class="fld">Invalid <input type="text" value="Not a name" aria-invalid="true" /></label>
    </fieldset>
  {:else if state === 'drawer'}
    <div class="drawer" role="dialog" aria-label="A drawer">
      <header><h2>A drawer</h2></header>
      <div class="body"><p>What the drawer says, one sentence.</p></div>
      <footer><button type="button" class="btn primary">Save</button> <button type="button" class="btn">Cancel</button></footer>
    </div>
  {:else if state === 'toast'}
    <div id="toast" role="status">Saved payments-service as a draft. <button type="button" class="btn sm">Undo</button></div>
  {:else if state === 'empty'}
    <div class="empty"><b>Nothing runs here yet</b>A service shows here once it runs in this environment. <a class="btn" data-empty-act href="#/">Add a service</a></div>
  {:else if state === 'code'}
    <pre class="code"><span class="c"># a contract</span>
service:
  name: payments-service
  version: 1.2.0</pre>
  {:else if state === 'iso'}
    <svg width="0" height="0" aria-hidden="true"><IsoDefs /></svg>
    <table class="iso-g"><tbody>{#each kinds as k (k)}<tr><th>{k}</th>{#each STATES as s (s)}<td><IsoMini kind={k} st={s} w={48} /></td>{/each}</tr>{/each}</tbody></table>
  {/if}
</main>
