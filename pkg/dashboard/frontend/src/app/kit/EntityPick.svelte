<script lang="ts">
  // entityPick(): the one field that names an entity (an owner team, a cluster, an environment, a service or an offering),
  // fed from the fleet: it lists the values that exist, refuses one that does not (offering the create path only where a
  // person may create one) and a team field starts at the person's own team. ok says whether the value may be used, so a
  // host gates its actions on it. Every route's entity field is this component (kit/entities.ts, editors.test.ts).
  import { untrack } from 'svelte';
  import { ENTITY, entityValues, unknownEntity, type EntityKind } from './entities.ts';
  import { scope } from './scope.ts';
  import Act from './Act.svelte';
  import { PLATFORM } from '../../lib/session.svelte.ts';
  import { shown } from './validation.ts';
  // attrs: the host's data- attributes and aria for the input; oninput: what the host resets when the value changes;
  // blank: an empty value means something of its own (unchanged, the service's owner), so a team field starts empty
  type Props = { kind: EntityKind; value?: string; ok?: boolean; label: string; required?: boolean; blank?: boolean; disabled?: boolean; placeholder?: string; hint?: string; attrs?: Record<string, string>; oninput?: () => void };
  let { kind, value = $bindable(''), ok = $bindable(true), label, required = false, blank = false, disabled = false, placeholder = '', hint = '', attrs = {}, oninput }: Props = $props();
  let read = $state<string[] | null>(null);
  $effect(() => { const k = kind; void entityValues(k).then((v) => (read = v), () => (read = null)); });
  // a person's own teams exist whether or not they own a service yet
  const vals = $derived(kind === 'team' && read ? [...new Set([...read, ...scope.teams])].sort() : read);
  $effect.pre(() => { if (kind === 'team' && !blank && !untrack(() => value)) value = scope.teams[0] ?? ''; });
  const why = $derived(unknownEntity(kind, value, vals));
  // round 3 W04 (RC05, kit/validation.ts shown): the message waits until the person leaves the field, never "No team is
  // called plat" mid-word; ok (what the host's actions read) follows each key at once
  let touched = $state(false);
  const said = $derived(shown(why, { touched }));
  // a disabled field keeps the value it was given (an edit names what exists): it is never refused
  $effect(() => { ok = disabled || (!why && (!required || !!value.trim())); });
  const uid = $props.id();
  const create = $derived(ENTITY[kind].create);
</script>

<label class="fld" data-entity-fld={kind}><span>{label}</span><input list="{uid}-l" data-entity-pick={kind} {...attrs} bind:value oninput={() => oninput?.()} onblur={() => (touched = true)} {placeholder} {disabled} autocomplete="off" spellcheck="false" aria-invalid={said && !disabled ? 'true' : undefined} aria-describedby="{uid}-e">{#if hint}<small>{hint}</small>{/if}</label>
<datalist id="{uid}-l">{#each vals ?? [] as v (v)}<option value={v}></option>{/each}</datalist>
<p class="ferr" id="{uid}-e" hidden={!said || disabled} data-code={said ? 'ArgumentInvalid' : undefined}>{said}{#if said && create}{' '}<Act action={{ owner: PLATFORM, verb: 'request', what: `a new ${ENTITY[kind].noun}` }} href={create[0]}>{create[1]}</Act>{/if}</p>
