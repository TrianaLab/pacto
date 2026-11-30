<script>
  // CodeDrawer (#600 P37a, amendment 2026-11-24e): "{ } Code" in a page header opens the
  // exact declarations behind the page, as the registry holds them: one file or several,
  // Copy, Download the file or every file as one Kustomize bundle, the OCI reference and
  // digest, and the same YAML from an agent or a terminal. The YAML is read, never
  // rendered here: `load` returns the files (a revision's pacto.yaml from its bundle
  // today, a block's declarations from /api/block/get once 510-S10 serves them). A page
  // with nothing to read yet says so.
  import Button from '../lib/primitives/Button.svelte';
  import Drawer from './Drawer.svelte';
  import RefusalNotice from './RefusalNotice.svelte';
  import { saveFile } from '../lib/saveFile.ts';
  import { kustomizeBundle } from '../lib/code.ts';

  /**
   * ref and digest: where the registry publishes it and the digest that pins it.
   * @type {{ title: string, ref?: string, digest?: string, load?: (() => Promise<import('../lib/code.ts').CodeFile[]>) | null, cli?: string, tool?: string }}
   */
  let { title, ref = '', digest = '', load = null, cli = '', tool = '' } = $props();

  let open = $state(false);
  /** @type {import('../lib/code.ts').CodeFile[] | null} */
  let files = $state(null);
  /** @type {unknown} */
  let error = $state(null);
  let at = $state(0);
  const f = $derived(files?.[at] ?? null);

  function show() {
    open = true;
    if (files || !load) return;
    error = null;
    load().then((fs) => { files = fs; }).catch((e) => { error = e; });
  }

  /** @param {string} text */
  async function copy(text) {
    try { await navigator.clipboard?.writeText(text); } catch { /* the text stays selectable */ }
  }
</script>

<Button aria-haspopup="dialog" onclick={show} data-testid="code-button">{'{ }'} Code</Button>

{#if open}
  <Drawer open title={`Code: ${title}`} onClose={() => (open = false)} testid="code-drawer">
    <p class="t-meta">The exact declarations Pacto reads or reconciles.{#if ref} Published as <code class="cd-id">{ref}</code>{/if}{#if digest} · digest <code class="cd-id">{digest}</code>{/if}.</p>
    {#if !load}
      <p class="t-body-2" data-testid="code-arrives">Pacto serves no declarations for this page yet.</p>
    {:else if error}
      <RefusalNotice {error} />
    {:else if !files}
      <p class="t-meta" role="status">Reading the declarations</p>
    {:else if f}
      {#if files.length > 1}
        <div class="cd-files" role="group" aria-label="Files">
          {#each files as x, i (x.name)}<Button size="sm" aria-pressed={i === at} onclick={() => (at = i)}>{x.name}</Button>{/each}
        </div>
      {/if}
      <p class="t-meta"><b>{f.name}</b>{#if f.kind} · {f.kind}{/if}</p>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (SPEC T2: a scrolling region takes focus so the keyboard can scroll it) -->
      <pre class="cd-code" tabindex="0" aria-label={f.name} data-testid="code-text"><code>{f.text}</code></pre>
      <div class="cd-actions">
        <Button onclick={() => copy(f.text)}>Copy</Button>
        <Button onclick={() => saveFile(f.name, f.text)}>Download {f.name}</Button>
        {#if files.length > 1}<Button onclick={() => saveFile(`${title.replace(/\W+/g, '-')}-kustomize.zip`, kustomizeBundle(files ?? []), 'application/zip')}>Download the bundle (Kustomize)</Button>{/if}
      </div>
      <p class="t-meta">The operator reconciles these declarations wherever they come from. Pacto publishes them to OCI; you can also commit them to your GitOps repository.</p>
    {/if}
    {#if cli || tool}<p class="t-meta">Same YAML from an agent or a terminal:{#if tool} <code>{tool}</code>{/if}{#if tool && cli} or{/if}{#if cli} <code>{cli}</code>{/if}</p>{/if}
  </Drawer>
{/if}

<style>
  .cd-id { overflow-wrap: anywhere; }
  .cd-files, .cd-actions { display: flex; gap: var(--sp-2); flex-wrap: wrap; }
  .cd-code {
    margin: 0; padding: var(--sp-2); max-inline-size: 100%; overflow: auto; max-block-size: 60dvh;
    border-radius: var(--radius-xs); background: var(--c-surface-inset); font: var(--text-xs)/1.5 var(--font-mono);
  }
</style>
