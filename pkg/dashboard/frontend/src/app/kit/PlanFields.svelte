<script lang="ts">
  // planFields(): the fields a dialog adds for what its plan requires and it draws no field for (kit/planFields.ts, builder
  // round 9 B6). Each carries the path it sets (data-path), so the person fills it on the screen that raised it and plans again.
  import type { PlanField } from './planFields.ts';

  let { fields, values = $bindable({}), onchange }: { fields: PlanField[]; values: Record<string, string>; onchange?: () => void } = $props();
</script>

{#if fields.length}<div class="form" data-plan-fields>{#each fields as f (f.path)}<label class="fld"><span>{f.label} <span class="req" aria-hidden="true">*</span></span><input data-path={f.path} required aria-required="true" value={values[f.path] ?? ''} oninput={(e) => { values = { ...values, [f.path]: e.currentTarget.value }; onchange?.(); }} autocomplete="off" spellcheck="false">{#if f.hint}<small>{f.hint}</small>{/if}</label>{/each}</div>{/if}
