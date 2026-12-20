<script lang="ts">
  // A service this tab just created from a golden path (data/created.ts), before the fleet reads its contract: what the
  // create wrote and the one next step. Nothing here is a fleet fact; the service's own page replaces it once Pacto reads it.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { copyText, toast } from '../../ui.svelte.ts';
  import { detailHref, withQ } from '../../kit/kit.ts';
  import { filesOf, type Created } from '../../data/created.ts';
  import { zip } from '../../../lib/zip.ts';
  // banner: drawn on top of the service's own page once the fleet reads it (no crumb or header of its own)
  let { c, banner = false }: { c: Created; banner?: boolean } = $props();
  const files = $derived(filesOf(c.name));
  function download() {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([zip(files) as BlobPart], { type: 'application/zip' }));
    a.download = `${c.name}.zip`;
    a.click();
    toast('Downloaded the generated repository as a zip');
  }
</script>

{#if !banner}<Crumb parts={[['Home', '#/'], [c.name]]} />
<PageHeader title={c.name} verdict="Created from {c.from}." />{/if}
<!-- a confirmation, then the next step in the browser from what was written (cold test 2, C12); the reference and the
     terminal command come second -->
<section class="peak" data-created={c.name}><h2><span class="g g-ok" aria-hidden="true">✓</span> {c.draft ? 'Service saved as a draft' : 'Service created'}</h2>
  <p>{c.draft ? `${c.name} ${c.version} waits for a person to sign it before it publishes.` : `${c.name} ${c.version} is published from ${c.from}.`} Nothing runs it yet{banner ? '' : ': Pacto shows the rest of this page once it reads the contract'}.</p>
  <p class="actions">{#if !c.draft}<a class="btn primary" href={withQ(`#/services/${encodeURIComponent(c.name)}`, { edit: '1' })} data-created-next="1">Add what it needs</a>{/if}{#if files.length}<button type="button" class="btn" onclick={download}>Download zip</button>{/if}<a class="btn" href={detailHref('gp', c.from)}>Open {c.from}</a></p>
  <p class="more">{!c.draft ? 'Next: add a database, a route or anything else it uses in its builder, then try it in a temporary environment.' : 'Next: the person who signs drafts for your team publishes it.'}{files.length ? ' Its generated files download as a zip.' : ''}</p></section>
{#if c.ref || c.cli}<details class="md" data-created-ref><summary>Its reference and the terminal command</summary>{#if c.ref}<p class="more">Published as <span class="mono">{c.ref}</span>.</p>{/if}{#if c.cli}<div class="su-cmd"><pre class="code">{c.cli}</pre><button type="button" class="btn sm" onclick={() => copyText(c.cli, 'Copied the command')}>Copy</button></div>{/if}</details>{/if}
