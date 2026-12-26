<script lang="ts">
  import Sw from './kit/Sw.svelte';
  // openCode: the exact declarations Pacto generates or reconciles, as the server returns them. Copy,
  // download one file or the bundle, and the diff against what runs when the server reports one.
  import Dialog from './Dialog.svelte';
  import { untrack } from 'svelte';
  import { copyText, toast, type CodeSpec } from './ui.svelte.ts';
  import { yamlLine } from './yaml.ts';
  import Cli from './kit/Cli.svelte';
  import Copyable from './kit/Copyable.svelte';
  import { tzLabel } from './kit/kit.ts';
  let { code, file = 0 }: { code: CodeSpec; file?: number } = $props();
  let fi = $state(untrack(() => file));
  const f = $derived(code.files[fi] ?? code.files[0]);
  // openCode: a page with an Audit log section names it and its agent line under the code
  const aud = document.querySelector<HTMLElement>('.aud-mini[data-aud-cmd]');
  // R9-27 (RC22): the dialog is named after the page it opens on (Path to production), never a read's key (delivery)
  const named = document.querySelector<HTMLElement>('#main h1, main h1, .page h1')?.textContent?.trim() || untrack(() => code.title);
  function download(which: number | 'all') {
    const [name, text] = which === 'all'
      ? [`${code.title.replace(/\W+/g, '-')}-bundle.yaml`, `# kustomization.yaml\napiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\nresources:\n${code.files.map((x) => `  - ${x.name}`).join('\n')}\n` + code.files.map((x) => `---\n# ${x.name}\n${x.text}`).join('\n')]
      : [code.files[which].name, code.files[which].text];
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([text], { type: 'application/yaml' }));
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    toast(`Downloaded ${name}`);
  }
</script>

<Dialog label="Code" slide><!-- svelte-ignore a11y_no_noninteractive_tabindex --><h2 tabindex="-1">Code: {named}</h2><p class="more">{code.read ? 'What Pacto read, as YAML: nothing here is applied from this view.' : 'The exact declarations Pacto generates and applies.'}{#if code.ref || code.digest}{' '}{#if code.ref}{code.ref.startsWith('oci://') ? 'Published as' : 'Taken from'} <span class="mono">{code.ref}</span>{/if}{#if code.digest}{code.ref ? ' · ' : ''}<dfn class="term" tabindex="0" data-term="digest">digest</dfn>{' '}<span class="mono">{code.digest}</span>{/if}.{/if} Times in the code are UTC, as the cluster stores them; the page shows them on your clock ({tzLabel()}).</p>
    {#if code.files.length > 1}<div class="seg codefiles" role="group" aria-label="Files">{#each code.files as x, i (x.name)}<button type="button" data-codefile={i} aria-pressed={i === fi} onclick={() => (fi = i)}>{x.name}</button>{/each}</div>{/if}
    <p class="more"><b>{f.name}</b> · {f.kind}</p><!-- svelte-ignore a11y_no_noninteractive_tabindex --><pre class="code codeview" tabindex="0" aria-label={f.name}>{#each f.text.split('\n') as line, li}{#if li}{'\n'}{/if}{#each yamlLine(line) as s}{#if s.c}<span class={s.c}>{s.t}</span>{:else}{s.t}{/if}{/each}{/each}</pre>
    <div class="actions"><button type="button" class="btn" data-codecopy={fi} onclick={() => copyText(f.text, 'YAML copied')}>Copy</button><button type="button" class="btn" data-codedl={fi} onclick={() => download(fi)}>Download {f.name}</button>{#if code.files.length > 1}<button type="button" class="btn" data-codedl="all" onclick={() => download('all')}>Download the bundle (Kustomize)</button>{/if}</div>
    {#if f.diff}<h3 class="h4">Diff against what runs <span class="more">desired from the declaration, live from the cluster</span></h3><pre class="code diff">{#each f.diff as [m, l], i}{#if i}{'\n'}{/if}<span class={m === '-' ? 'd' : m === '+' ? 'a' : ''}>{m} {l}</span>{/each}</pre>{:else if f.nodiff && !code.read}<p class="more"><Sw status="ok" word="matches what runs: no diff" /></p>{/if}
    {#if !code.read}<p class="callout info">Pacto publishes these declarations when you publish, and Pacto in each cluster applies them there.</p>{/if}
    <p class="agentline"><span class="more">An AI agent connected to Pacto makes the same change with its tool:</span></p><pre class="code cv-call" data-code-mcp aria-label="The agent's tool call">{code.mcp}</pre>
    <!-- R14-14 (RC96): the terminal command is drawn, read aloud, titled and copied from the one string (kit/Copyable), never a
         visually hidden second copy that squashes its spacing or shortens its digest -->
    {#if code.cmd}<p class="more" data-code-cmd>The same YAML from a terminal: <Copyable full={code.cmd} /></p>{/if}
    {#if aud}<h3 class="h4">Audit log of {aud.dataset.audRef}</h3><Cli s={aud.dataset.audCmd ?? ''} />{/if}
    <!-- the Code view reads top to bottom and ends on Close: a foot pinned over its last lines sat 2px from them (too-close) -->
    <div class="actions dlg-end"><button type="button" class="btn" data-dclose="1">Close</button></div></Dialog>
