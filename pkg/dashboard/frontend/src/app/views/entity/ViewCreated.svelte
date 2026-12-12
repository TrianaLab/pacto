<script lang="ts">
  // A service this tab just created from a golden path (data/created.ts), before the fleet reads its contract: what the
  // create wrote and the one next step. Nothing here is a fleet fact; the service's own page replaces it once Pacto reads it.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { copyText, toast } from '../../ui.svelte.ts';
  import { detailHref } from '../../kit/kit.ts';
  import { filesOf, type Created } from '../../data/created.ts';
  import { zip } from '../../../lib/zip.ts';
  let { c }: { c: Created } = $props();
  const files = $derived(filesOf(c.name));
  function download() {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([zip(files) as BlobPart], { type: 'application/zip' }));
    a.download = `${c.name}.zip`;
    a.click();
    toast('Downloaded the generated repository as a zip');
  }
</script>

<Crumb parts={[['Home', '#/'], [c.name]]} />
<PageHeader title={c.name} verdict="Created from {c.from}. Next: push the repository." />
<p class="more" data-created={c.name}>{c.draft ? `Its first contract (${c.version}) is a draft a person signs before it publishes.` : `Its first contract (${c.version}) is published${c.ref ? ` as ${c.ref}` : ''}.`} Nothing is delivered yet: Pacto shows the rest of this page once it reads the contract.</p>
{#if c.cli}<div class="su-cmd"><pre class="code">{c.cli}</pre><button type="button" class="btn sm" onclick={() => copyText(c.cli, 'Copied the command')}>Copy</button></div>{/if}
<p class="actions">{#if files.length}<button type="button" class="btn" onclick={download}>Download zip</button>{/if}<a class="btn" href={detailHref('gp', c.from)}>Open {c.from}</a></p>
