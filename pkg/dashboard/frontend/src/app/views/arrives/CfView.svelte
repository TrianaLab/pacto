<script lang="ts">
  // The mockup's cfView() (#600, M10): one create goal, its four steps and the rail of what the request creates. Step 1 of
  // an offering lists what the API answers today; every choice the API cannot list and every write arrive with the
  // building-block system.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import CfStepper from './CfStepper.svelte';
  import Arrives from './Arrives.svelte';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { CF_STEPS, cfHref, type Offerings } from '../../data/api/arrives.ts';

  let { goal, step, offerings = null }: { goal: [string, string, string, string]; step: number; offerings?: Offerings } = $props();
  const [k, label, what, kind] = $derived(goal);
  const spec = $derived(promptOf({ kind, name: label, goal: `Plan a new ${kind}: ${what}`, cmd: `pacto block plan ${kind}`, mcp: 'pacto_block_get',
    steps: [`Plan the ${kind} with pacto block plan ${kind}: it writes nothing.`, 'Show who it affects and what teams will see.', 'Stop before publishing: a person publishes it.'] }));
</script>

<Crumb parts={[['Your platform', '#/build'], [label]]} /><PageHeader title={label}>{#snippet actions()}<AgentPrompt {spec} />{/snippet}</PageHeader>
<div class="cf-wrap"><div class="cf cf-form" data-cfstep={step}><CfStepper goal={k} {step} />
  {#if k === 'offer'}<section class="cf-sec" aria-labelledby="cf-what"><h2 id="cf-what" class="h4">What do you want to offer?</h2>
    {#if offerings?.items.length}<p class="more">Published today: {plural(offerings.count, 'offering')}.</p><ul class="rows">{#each offerings.items as o (o.href)}<li><a class="t1" href={o.href}>{o.name}</a></li>{/each}</ul>
    {:else}<p class="more">{offerings ? 'No offering is published yet.' : 'Pacto could not read the offerings: unknown, not none.'}</p>{/if}</section>{/if}
  <Arrives a="create" />
  <div class="cf-nav"><span class="cf-nav-l">{#if step > 1}<a class="btn" href={cfHref(k, step - 1)}>Back to {CF_STEPS[step - 2].toLowerCase()}</a>{/if}</span><span class="cf-nav-r">{#if step < 4}<a class="btn primary" href={cfHref(k, step + 1)}>Continue to {CF_STEPS[step].toLowerCase()}</a>{/if}</span></div>
</div></div>
