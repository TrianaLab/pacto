<script lang="ts">
  // The mockup's apPreview: the prompt, editable before copying; the dashboard sends it nowhere.
  import Dialog from './Dialog.svelte';
  import { untrack } from 'svelte';
  import { copyText, type PromptSpec } from './ui.svelte.ts';
  let { spec }: { spec: PromptSpec } = $props();
  let text = $state(untrack(() => spec.text));
</script>

<Dialog label="Agent prompt" slide><h2 tabindex="-1">Agent prompt{#if spec.person}{' '}<span class="more">to prepare this decision</span>{/if}</h2><p class="more">{spec.goal}. Edit it before copying; the dashboard sends it nowhere.</p>
    <label class="visually-hidden" for="ap-ta">Prompt text, editable</label><textarea id="ap-ta" class="ap-ta" spellcheck="false" bind:value={text}></textarea>
    <div class="actions"><button type="button" class="btn primary" data-ap-copyta="1" onclick={() => copyText(text)}>Copy prompt</button><button type="button" class="btn" data-dclose="1">Close</button><button type="button" class="apv" data-connect="1">Not connected yet? Connect an agent</button></div><p class="more">Next: paste it into your agent. It works through Pacto's MCP tools and stops when a person must approve.</p></Dialog>
