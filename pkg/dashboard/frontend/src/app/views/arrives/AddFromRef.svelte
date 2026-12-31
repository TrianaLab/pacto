<script lang="ts">
  // Add from a reference (W3 P3, #706 4.2): the catalog's one import action. A person pastes where another installation
  // published something; Pacto reads it (GET /api/block/get, as pacto block get <ref> reads it) and opens the import that
  // kind takes, the reference filled in: an interface or an adapter (ImportCanonical), a catalog (ImportCatalog). A
  // reference Pacto cannot read as a block is a producer's package or nothing it knows: it says so, with Install a producer.
  import ImportCanonical from './ImportCanonical.svelte';
  import ImportCatalog from './ImportCatalog.svelte';
  import { openDialog } from '../../ui.svelte.ts';
  import { readBlock } from '../../data/builder/reads.ts';
  import { refusalOf } from '../../data/errors.ts';
  import { INSTALL_PRODUCER } from '../../kit/vocab.ts';
  import Act from '../../kit/Act.svelte';

  let ref = $state(''), why = $state(''), busy = $state(false), producer = $state(false);
  let iface = $state<ReturnType<typeof ImportCanonical>>(), adapter = $state<ReturnType<typeof ImportCanonical>>(), catalog = $state<ReturnType<typeof ImportCatalog>>();
  // opens the import a kind takes; '' (or a producer) asks for the reference first
  export function open(kind = '') {
    ref = ''; why = ''; producer = kind === 'producer';
    if (kind === 'interface') iface?.open(); else if (kind === 'adapter') adapter?.open(); else if (kind === 'catalog') catalog?.open();
    else openDialog({ kind: 'custom', label: 'Add from a reference', body: dlg });
  }
  async function read() {
    const r = ref.trim(); if (!r) return;
    busy = true; why = ''; producer = false;
    try {
      const k = (await readBlock({ ref: r })).kind;
      if (k === 'interface') iface?.open(r); else if (k === 'adapter') adapter?.open(r); else if (k === 'catalog') catalog?.open(r);
      else { why = `Pacto read ${r} as a ${k || 'block'}, which is added where it is built, not imported here.`; producer = true; }
    } catch (e) { why = `Pacto could not read ${r} as a block (${refusalOf(e).message}).`; producer = true; }
    busy = false;
  }
</script>

{#snippet dlg()}
  <h2 tabindex="-1">Add from a reference</h2>
  <p class="more">Paste where another installation published it. Pacto reads what it is and opens its import.</p>
  <div class="form"><label class="fld"><span>OCI reference</span><input data-addref-ref bind:value={ref} oninput={() => (why = '')} placeholder="ghcr.io/acme/interfaces/postgresql@sha256:…" autocomplete="off" spellcheck="false" aria-describedby={why ? 'addref-why' : undefined}></label></div>
  {#if why}<p class="more" id="addref-why" role="status" data-addref-why>{why}</p>{/if}
  {#if producer}<p class="more" data-addref-producer>A Crossplane package is installed on a cluster as a producer. <a class="btn sm" href={INSTALL_PRODUCER} data-bk-install-producer>Install a producer</a></p>{/if}
  <div class="actions"><Act action="local" class="btn primary" data-addref-read why={ref.trim() ? '' : 'Paste a reference first.'} {busy} onclick={read}>Read it</Act><button type="button" class="btn" data-dclose="1">Close</button></div>
{/snippet}

<button type="button" class="btn" data-bk-addref onclick={() => open()}>Add from a reference</button>
<ImportCanonical kind="interface" bare bind:this={iface} /><ImportCanonical kind="adapter" bare bind:this={adapter} /><ImportCatalog bare bind:this={catalog} />
