<script lang="ts">
  // Refusal (flow audit B6): the one way a page shows a refusal. One plain cause and one next step, linked when it has an
  // address; a terminal command the refusal names, folded behind Code (V24, RC22). Never the code itself: it stays on data-code for tools.
  // A page that shows a Refusal disables its primary action while the refusal stands (pass the same refusal to it).
  //   r     the refusal (data/errors.ts refusalOf, or any { code, message, cli, subject } a route answers)
  //   tone  err (it stops the action, the default) or warn (a person may still go on, such as a low error budget)
  import { refusalSaid, type RefusalLike } from '../data/refusal.ts';
  let { r, tone = 'err' }: { r: RefusalLike; tone?: 'err' | 'warn' } = $props();
  const s = $derived(refusalSaid(r));
</script>

<p class="callout {tone}" role="alert" data-refusal data-code={r.code || undefined}>{s.cause}{' '}{#if s.next.href}<a href={s.next.href} data-refusal-next>{s.next.text}</a>{:else}<span data-refusal-next>{s.next.text}</span>{/if}.{#if s.next.cli}{' '}<details class="lbl" data-refusal-code><summary>Code</summary><code class="mono">{s.next.cli}</code></details>{/if}</p>
