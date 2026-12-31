<script lang="ts">
  import { afterPress } from '../../lib/afterPress.ts';
  // entityPick(): the one field that names an entity (an owner team, a cluster, an environment, a service or an offering),
  // fed from the fleet: it lists the values that exist, refuses one that does not (offering the create path only where a
  // person may create one) and a team field starts at the person's own team. A host that gates an action on the value hands
  // in the check (check=) and reads its verdict there, the server's words: there is no second verdict path out of here
  // (R15-forms, H3). Every route's entity field is this component (kit/entities.ts, editors.test.ts).
  import { untrack } from 'svelte';
  import { uniqueTeams } from '../../lib/team.ts';
  import { ENTITY, entityValues, type EntityKind } from './entities.ts';
  import { FieldCheck, ruleCheck } from './fieldCheck.svelte.ts';
  import { shown } from './validation.ts';
  import { scope } from './scope.ts';
  import Act from './Act.svelte';
  import { PLATFORM } from '../../lib/session.svelte.ts';
  // attrs: the host's data- attributes and aria for the input; oninput: what the host resets when the value changes;
  // blank: an empty value means something of its own (unchanged, the service's owner), so a team field starts empty
  // check, field: a host that counts this field in its own validation result runs the entity check itself (the server's
  // entity rule, its refusals at field) and hands it here, so one check drives both
  type Props = { kind: EntityKind; value?: string; label: string; blank?: boolean; disabled?: boolean; placeholder?: string; hint?: string; attrs?: Record<string, string>; oninput?: () => void; check?: FieldCheck; field?: string };
  let { kind, value = $bindable(''), label, blank = false, disabled = false, placeholder = '', hint = '', attrs = {}, oninput, check, field = 'v' }: Props = $props();
  let read = $state<string[] | null>();
  $effect(() => { const k = kind; void entityValues(k).then((v) => (read = v), () => (read = null)); });
  // a person's own teams exist whether or not they own a service yet
  const vals = $derived(kind === 'team' && read ? uniqueTeams([...read, ...scope.teams]).sort() : read);
  // a team field starts on the one owner default (/api/me owner): none when no single team decides, so the person picks
  $effect.pre(() => { if (kind === 'team' && !blank && !untrack(() => value)) value = scope.owner; });
  // R15-forms (RC05): whether the value names one is the server's entity rule (POST /api/field-check), judged against what
  // Pacto reads of the kind; a disabled field keeps the value it was given (an edit names what exists): it is never checked
  const fc = untrack(() => check) ?? new FieldCheck(() => (disabled || !value.trim() ? null : ruleCheck('entity', kind, value, 'v')));
  // round 3 W04 (RC05): the message waits until the person leaves the field, never "No team is called plat" mid-word; the
  // host's actions read the check it handed in at once
  let touched = $state(false);
  const said = $derived(disabled ? '' : shown(fc.of(field), { touched }));
  const uid = $props.id();
  const create = $derived(ENTITY[kind].create);
</script>

<label class="fld" data-entity-fld={kind}><span>{label}</span><input list="{uid}-l" data-entity-pick={kind} {...attrs} bind:value oninput={() => oninput?.()} onblur={() => afterPress(() => (touched = true))} {placeholder} {disabled} autocomplete="off" spellcheck="false" aria-invalid={fc.invalid(field, touched && !disabled)} aria-describedby="{uid}-e">{#if hint}<small>{hint}</small>{/if}</label>
<datalist id="{uid}-l">{#each vals ?? [] as v (v)}<option value={v}></option>{/each}</datalist>
<p class="ferr" id="{uid}-e" hidden={!said || disabled} data-code={said ? fc.at(field)[0]?.code : undefined}>{said}{#if said && create}{' '}<Act action={{ owner: PLATFORM, verb: 'request', what: `a new ${ENTITY[kind].noun}` }} href={create[0]}>{create[1]}</Act>{/if}</p>
