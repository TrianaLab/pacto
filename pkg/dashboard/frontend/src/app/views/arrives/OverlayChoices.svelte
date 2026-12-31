<script lang="ts">
  // Choices (D2, #706 4.2, W3 P3): the interface's fields, one line each, with the offering's narrowing of each: the default
  // a team that sets nothing gets, a limit by the field's type (at most for a number, the allowed values for text) and
  // whether teams see it. Each environment adds a column per environment (a table only behind that toggle) where an
  // environment narrows further. Every change re-plans: a refusal the plan names at a field (OverlayWidens, ParameterHidden)
  // shows at that field, in the plan's words: check is the host's plan check (a FieldCheck) that names an overlay refusal's
  // field '<environment>:<field>' ('' every environment). Offer to teams' Choices step and Edit defaults draw it alike.
  import { labelOf, limitsSaid, type Leaf } from '../../kit/SchemaForm.svelte';
  import RefusalNote from '../../kit/Refusal.svelte';
  import { typedAs, type OverlaySet, type Narrow } from '../../data/builder/overlay.ts';
  import type { FieldCheck } from '../../kit/fieldCheck.svelte.ts';

  let { fields, envs = [], value = $bindable(), check, onchange = () => {} }: { fields: Leaf[]; envs?: string[]; value: OverlaySet; check: FieldCheck; onchange?: () => void } = $props();
  const typeOf = (l: Leaf) => (Array.isArray(l.s.type) ? l.s.type.find((t) => t !== 'null') : l.s.type) ?? 'string';
  const numeric = (l: Leaf) => ['integer', 'number'].includes(typeOf(l));
  let each = $state(Object.keys(value.env ?? {}).length > 0);
  const at = (env: string, k: string): Narrow => (env ? value.env[env]?.[k] : value.all[k]) ?? {};
  function set(env: string, k: string, patch: Narrow) {
    const n = { ...at(env, k), ...patch };
    for (const key of Object.keys(n) as (keyof Narrow)[]) if (n[key] === undefined || n[key] === false) delete n[key];
    const put = (m: Record<string, Narrow>) => { const c = { ...m }; if (Object.keys(n).length) c[k] = n; else delete c[k]; return c; };
    value = env ? { ...value, env: { ...value.env, [env]: put(value.env[env] ?? {}) } } : { ...value, all: put(value.all) };
    onchange();
  }
  const shown = (v: unknown) => (v === undefined ? '' : Array.isArray(v) ? v.join(', ') : String(v));
  const limit = (l: Leaf, v: string): Narrow => (numeric(l) ? { max: typedAs(typeOf(l), v) as number | undefined } : { values: v.trim() ? v.split(',').map((x) => x.trim()).filter(Boolean) : undefined });
</script>

<section class="sec ov-ch" aria-labelledby="ovc-h" data-overlay-choices>
  <h3 class="h4" id="ovc-h">What teams choose</h3>
  <ul class="rows" data-ovc-fields>{#each fields as l (l.k)}{@const n = at('', l.k)}<li data-ovc-field={l.k} data-cff=":{l.k}" tabindex="-1">
    <span class="t1">{labelOf(l.k)}</span>
    <span class="ovc-ctl">
      <label class="ovc-in"><span class="more">Default</span><input data-ovc-default={l.k} value={shown(n.default)} placeholder={shown(l.s.default)} inputmode={numeric(l) ? 'numeric' : undefined} autocomplete="off" spellcheck="false" aria-invalid={check.invalid(`:${l.k}`)} onchange={(e) => set('', l.k, { default: typedAs(typeOf(l), e.currentTarget.value) })}></label>
      {#if typeOf(l) !== 'boolean'}<label class="ovc-in"><span class="more">{numeric(l) ? 'At most' : 'Allowed values'}</span><input data-ovc-limit={l.k} aria-invalid={check.invalid(`:${l.k}`)} value={shown(numeric(l) ? n.max : n.values)} inputmode={numeric(l) ? 'numeric' : undefined} autocomplete="off" spellcheck="false" onchange={(e) => set('', l.k, limit(l, e.currentTarget.value))}></label>{/if}
      <label class="ovc-in"><input type="checkbox" data-ovc-hidden={l.k} checked={!!n.hidden} onchange={(e) => set('', l.k, { hidden: e.currentTarget.checked })}> Hidden from teams</label>
    </span>
    {#if limitsSaid(l.s)}<span class="chip">interface: {limitsSaid(l.s)}</span>{/if}
    {#each check.at(`:${l.k}`) as r (r.code + r.path)}<span data-ovc-refused={r.code}><RefusalNote {r} /></span>{/each}
  </li>{:else}<li class="more">The interface asks teams for nothing.</li>{/each}</ul>
  {#if envs.length && fields.length}<label class="cb-f"><input type="checkbox" data-ovc-each bind:checked={each}> Each environment</label>
    {#if each}<table class="tbl" data-ovc-envs><caption class="more">A default an environment sets replaces the one above there; it may only narrow it.</caption><thead><tr><th scope="col">Field</th>{#each envs as e (e)}<th scope="col">{e}</th>{/each}</tr></thead>
      <tbody>{#each fields as l (l.k)}<tr><th scope="row">{labelOf(l.k)}</th>{#each envs as e (e)}{@const n = at(e, l.k)}<td><input aria-label="{labelOf(l.k)} default in {e}" data-ovc-env-default="{e}:{l.k}" value={shown(n.default)} inputmode={numeric(l) ? 'numeric' : undefined} autocomplete="off" spellcheck="false" aria-invalid={check.invalid(`${e}:${l.k}`)} onchange={(ev) => set(e, l.k, { default: typedAs(typeOf(l), ev.currentTarget.value) })}>{#each check.at(`${e}:${l.k}`) as r (r.code + r.path)}<span data-ovc-refused={r.code}><RefusalNote {r} /></span>{/each}</td>{/each}</tr>{/each}</tbody></table>{/if}{/if}
</section>

<style>
  .ovc-ctl { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); align-items: center; }
  .ovc-in { display: inline-flex; gap: var(--sp-1); align-items: center; }
  .ovc-in input:not([type='checkbox']) { inline-size: 9rem; }
</style>
