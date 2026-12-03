<script lang="ts">
  // The mockup's cfStepper(): the four steps of every create goal, the current one marked, earlier ones links back.
  import { CF_STEPS, cfHref } from '../../data/api/arrives.ts';
  let { goal, step }: { goal: string; step: number } = $props();
</script>

<nav class="cf-stepnav" aria-label="Steps"><ol class="cf-steps">{#each CF_STEPS as s, i (s)}{@const n = i + 1}{@const st = n < step ? 'done' : n === step ? 'cur' : 'next'}{#snippet inner()}<span class="cf-dot" aria-hidden="true">{st === 'done' ? '✓' : n}</span><span class="cf-lab" title={s}>{s}</span><span class="visually-hidden">{st === 'done' ? ', done' : st === 'cur' ? ', current step' : ''}</span>{/snippet}<li class="cf-st {st}" aria-current={n === step ? 'step' : undefined}>{#if n < step}<a href={cfHref(goal, n)}>{@render inner()}</a>{:else}<span class="cf-st-i">{@render inner()}</span>{/if}{#if n < 4}<span class="cf-line" aria-hidden="true"></span>{/if}</li>{/each}</ol><p class="cf-mob" aria-hidden="true"><b>Step {step} of 4</b> · {CF_STEPS[step - 1]}<span class="cf-bar"><span style:inline-size="{step * 25}%"></span></span></p></nav>
