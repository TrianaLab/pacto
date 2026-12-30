<script lang="ts">
  // #706 W3 P2: one Add-list row (addRow.ts): its name on one line, which is the button's accessible name, and one chip
  // the button is described by. A long name ends in an ellipsis, said whole by its accessible name and its title.
  import type { HTMLButtonAttributes } from 'svelte/elements';
  import IsoMini from '../../iso/IsoMini.svelte';
  type Props = { name: string; chip?: string; model: string; w?: number; chipTitle?: string; attach?: boolean; describedby?: string } & Omit<HTMLButtonAttributes, 'aria-label' | 'aria-describedby'>;
  let { name, chip = '', model, w = 32, chipTitle, attach = false, describedby, title, ...rest }: Props = $props();
  const id = $props.id();
</script>

<li class="cb-pc"><button type="button" class="cb-pi" aria-label={name} aria-describedby={[chip ? id : '', describedby ?? ''].filter(Boolean).join(' ') || undefined} title={title ?? name} {...rest}><IsoMini kind={model} {w} /><b class="cb-pn cb-p1">{name}</b>{#if chip}<span class="chip cb-chip" {id} data-cb-chip data-cb-attachtag={attach ? '' : undefined} title={chipTitle}>{chip}</span>{/if}</button></li>
