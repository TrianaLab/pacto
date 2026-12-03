<script>
  // AgentPrompt (#600 P37a, amendment 2026-11-24): the "Agent prompt" beside every element
  // that asks a person to act, and "Prompt to fix all of these" over a list of such asks.
  // It opens the drawer with what the agent works from: the goal, the evidence codes, the
  // next command and the agent tool. The prompt text itself comes from the server's
  // template set (510-S10, pkg/block), never from this component: until a host serves it,
  // the drawer says so and hands over the command and tool, which are the server's own words.
  import Button from '../lib/primitives/Button.svelte';
  import Copyable from './Copyable.svelte';
  import Drawer from './Drawer.svelte';

  /**
   * goal: what the agent is asked to do, one line; it names the button for a screen reader.
   * cli: the next command a person would run (the server's nextAction.cli and the like).
   * tool: the MCP tool that answers the same. codes: the evidence codes the ask rests on.
   * all: over a list, "Prompt to fix all of these". person: only a person may do it
   * (approve, sign), so the agent prepares the decision.
   * @type {{ goal: string, cli?: string, tool?: string, codes?: string[], all?: boolean, person?: boolean }}
   */
  let { goal, cli = '', tool = '', codes = [], all = false, person = false } = $props();

  let open = $state(false);
  const label = $derived(all ? 'Prompt to fix all of these' : `Agent prompt: ${goal}`);

  function connect() {
    open = false;
    window.dispatchEvent(new CustomEvent('pacto:agents'));
  }
</script>

<span class="ap">
  <Button size="sm" aria-haspopup="dialog" aria-label={label} onclick={() => (open = true)} data-testid={all ? 'agent-prompt-all' : 'agent-prompt'}>{all ? 'Prompt to fix all of these' : 'Agent prompt'}</Button>
</span>

{#if open}
  <Drawer open label="Agent prompt" onClose={() => (open = false)} testid="agent-prompt-drawer">
    {#snippet title()}Agent prompt{#if person}{' '}<span class="t-meta">to prepare this decision</span>{/if}{/snippet}
    <p class="t-body-2">{goal}.</p>
    {#if codes.length}<p class="t-meta">Evidence: {#each codes as c, i (c)}{#if i}, {/if}<code>{c}</code>{/each}</p>{/if}
    {#if cli}<p class="t-meta ap-row">Next command <Copyable value={cli} label="command" /></p>{/if}
    {#if tool}<p class="t-meta ap-row">Agent tool <code>{tool}</code></p>{/if}
    <p class="t-meta" data-testid="agent-prompt-arrives">This installation serves no prompt text yet: give your agent the command or tool above, and it works through Pacto's MCP tools and stops when a person must approve.</p>
    <p><Button variant="ghost" size="sm" onclick={connect}>Not connected yet? Connect an agent</Button></p>
  </Drawer>
{/if}

<style>
  .ap { display: inline-flex; }
  .ap-row { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; min-inline-size: 0; }
</style>
