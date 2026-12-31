<script lang="ts">
  import FactList from '../../kit/FactList.svelte';
  import { bundleOfRow } from '../../data/factRows.ts';
  import Act from '../../kit/Act.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { PLATFORM } from '../../data/builder/perm.ts';
  import ChangeFlow, { type Sentence } from '../../kit/ChangeFlow.svelte';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  // Bundled offerings (#600 M15l D4): what every service created from a golden path requests, added or removed as the
  // golden path's next version (POST /api/block/plan with the dependencies.<name> edit path: the offering's reference
  // and a compatibility range to add, null to remove, the same call pacto block plan --set and pacto_block_plan make).
  // Each change ends in the one Review and publish (kit/ChangeFlow, R5-04): the plan you reviewed publishes by its intent
  // digest, signed as you or saved as a draft a person accepts. The one editor of what a golden path bundles: Build's
  // golden path shelf links here.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  import { detailHref, plural } from '../../kit/kit.ts';
  import { catalog, type Off } from '../../data/builder/reads.ts';
  import { fact } from '../../data/facts.registry.ts';
  import FactFig from '../../kit/FactFig.svelte';

  let { name, gpKey }: { name: string; gpKey: string } = $props();
  // R10-22: the create flow's next step (Choose what it bundles) lands here: ?focus=bundled brings the section into view
  const focusAsked = (el: HTMLElement) => { if (new URLSearchParams(location.hash.split('?')[1] ?? '').get('focus') === 'bundled') requestAnimationFrame(() => { el.scrollIntoView?.({ block: 'start' }); el.focus(); }); };
  // what it bundles: the served fact (pkg/facts golden.bundled, "<offering> via <dependency>"), the heading and the chips alike
  type Bundle = { offering: string; dep: string };
  const BF = $derived(fact('golden.bundled', { object: name }));
  const B = $derived<Bundle[] | null | undefined>(BF.state === 'loading' ? undefined : BF.state !== 'known' ? null : BF.rows.map(bundleOfRow));
  let offs = $state<Off[] | null>(null);
  $effect(() => { void gpKey; void catalog().then((c) => (offs = c.offerings.filter((o) => o.requestable && o.snippet?.ref)), () => (offs = null)); });
  // the offerings it may bundle: requestable ones it does not bundle yet
  const left = $derived((offs ?? []).filter((o) => !(B ?? []).some((b) => b.offering === o.n)));
  let pick = $state('');
  let edit = $state<Record<string, unknown> | null>(null);
  let what = $state('');
  // the one change at a time: its next version, planned and published through the one flow
  const flow = createBlockFlow(() => (edit ? [{ kind: 'golden-path', name, edit: $state.snapshot(edit) }] : []));
  const busy = $derived(flow.busy);
  const sentences = $derived<Sentence[]>(edit ? [{ text: what, remove: () => { edit = null; what = ''; } }] : []);
  const major = (v: string) => (/^\d+/.exec(v)?.[0] ?? '');
  function preview(e: Record<string, unknown>, w: string) { edit = e; what = w; void flow.preview(); }
  const add = () => { const o = left.find((x) => x.n === pick); if (o) void preview({ [`dependencies.${o.n}`]: { ref: o.snippet!.ref, ...(major(o.v) ? { compatibility: `^${major(o.v)}.0.0` } : {}) } }, `Add ${o.n}`); };
  const remove = (b: Bundle) => preview({ [`dependencies.${b.dep}`]: null }, `Remove ${b.offering}`);
  const cli = $derived(`pacto block plan golden-path/${name}${Object.entries(edit ?? {}).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  const spec = $derived(promptOf({ kind: 'golden path', name, goal: `Change the offerings the golden path ${name} bundles`, cmd: cli, mcp: 'pacto_block_plan, then pacto_block_publish', person: true, personAct: `publish the next version of ${name}`,
    steps: ['Plan the next version with pacto_block_plan and the dependencies.<name> edit path.', 'Show who the change reaches: services created from it later request what it bundles.', 'Stop before publishing: a person publishes the plan by its intent digest.'] }));
</script>

<section class="sec" id="gp-bundled" aria-labelledby="gpb-h"><h2 class="h4" id="gpb-h" tabindex="-1" {@attach focusAsked}>Bundled offerings <span class="more" {...figAttrs('golden.bundled', name)}><FactFig f={BF} /></span></h2>
  <p class="more">Every service created from it requests these. A change is the golden path's next version; services created before keep what they have.</p>
  <FactList k="golden.bundled" at={{ object: name }} page="gbp" label="what {name} bundles" cls="pe-chips">{#snippet row(r)}{@const b = bundleOfRow(r)}<li class="pe-chip"><a class="apv" href={detailHref('off', b.offering)}>{b.offering}</a>{#if b.claim}<span class="more" title="requested through its configuration">configured</span>{:else}<Act action={{ owner: PLATFORM, verb: 'remove', what: `${b.offering} from ${name}` }} data-gpb-rm={b.dep} aria-label="Remove {b.offering} from {name}" {busy} onclick={() => remove(b)}>×</Act>{/if}</li>{/snippet}{#snippet none()}<ul class="pe-chips"><li class="more">It bundles nothing yet.</li></ul>{/snippet}</FactList>
  <h3 class="h4 more">Add an offering</h3><div class="form gpb-add"><label class="fld"><span>Add an offering</span><select data-gpb-pick="1" bind:value={pick} disabled={!left.length}>{#if !left.length}<option value="">{offs === null ? 'the catalog is unknown' : 'every requestable offering is bundled'}</option>{:else}<option value="">pick an offering</option>{#each left as o (o.key)}<option value={o.n}>{o.n} {o.v}</option>{/each}{/if}</select></label><button type="button" class="btn" data-gpb-add="1" disabled={busy || !pick || B == null} onclick={add}>Plan adding it</button>{#if !busy && (!pick || B == null)}<!-- R11-16 (disabled-why): the reason sits beside the disabled button --><span class="more" data-why>{B == null ? 'Pacto is reading the golden path first.' : left.length ? 'Pick an offering to add first.' : 'Every requestable offering is in it already.'}</span>{/if}</div>
  {#snippet code()}<Cli s={cli} />{/snippet}
  {#if edit}<ChangeFlow {flow} kind="golden-path" {name} home={detailHref('gp', name)} {sentences} edit={code} what="the next version" owner={PLATFORM} />{/if}
  <div class="actions"><AgentPrompt {spec} /></div>
</section>
