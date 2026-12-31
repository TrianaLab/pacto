<script lang="ts">
  // BlockName: the name of a block the builder draws (not a service: its name is a field of the service's own form). The
  // name typed is judged by the server's name rule (POST /api/field-check), given the names the drawing's other blocks
  // hold, so one of them is refused as taken (NameTaken): never judged here (R15-forms, RC05). The block keeps its name
  // until the field was left with a name the check passed; an empty or refused one is said at the field and renames nothing.
  import { untrack } from 'svelte';
  import { FieldCheck, ruleCheck } from '../../kit/fieldCheck.svelte.ts';
  let { name, held, onrename }: { name: string; held: string[]; onrename: (v: string) => void } = $props();
  let typed = $state<string | null>(null), left = $state(false);
  const rc = new FieldCheck(() => (typed === null ? null : ruleCheck('name', 'block', typed, 'name', { held, new: false })));
  const err = $derived(typed === null ? '' : rc.of('name') || rc.failed);
  $effect(() => {
    if (!left || typed === null || rc.pending || err) return;
    const v = typed.trim();
    untrack(() => { typed = null; left = false; if (v !== name) onrename(v); });
  });
</script>

<label class="cb-f">Name <input value={name} data-cb-name-input aria-invalid={rc.invalid('name')} aria-describedby="cb-name-err" oninput={(e) => { typed = e.currentTarget.value; left = false; }} onchange={(e) => { typed = e.currentTarget.value; left = true; }} /></label>
{#if err}<p class="ferr" id="cb-name-err" role="alert" data-cb-name-err><span data-cb-name-why>{err}</span></p><p class="more" data-cb-name-keeps>{name} keeps its name until then.</p>{/if}
