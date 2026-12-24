<script lang="ts">
  import Cli from '../../kit/Cli.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { send } from '../../data/write.ts';
  import { publishSigned } from '../../data/freshSignIn.ts';
  import { mayPublish, PLATFORM } from '../../data/builder/perm.ts';
  import { refusalOf } from '../../data/errors.ts';
  import Refusal from '../../kit/Refusal.svelte';
  // Bundled offerings (#600 M15l D4): what every service created from a golden path requests, added or removed as the
  // golden path's next version (POST /api/block/plan with the dependencies.<name> edit path: the offering's reference
  // and a compatibility range to add, null to remove, the same call pacto block plan --set and pacto_block_plan make).
  // A clean plan publishes by its intent digest, signed as you or saved as a draft a person accepts. The one editor of
  // what a golden path bundles: Build's golden path shelf links here.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { toast } from '../../ui.svelte.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { detailHref, plural } from '../../kit/kit.ts';
  import { forget } from '../../data/core.ts';
  import { planBlock, type BlockPlan } from '../../data/builder/reads.ts';
  import { readBundles, type Bundle } from '../../data/builder/reads.ts';
  import { catalog, type Off } from '../../data/builder/reads.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { publishedSaid } from '../../kit/vocab.ts';

  let { name, gpKey }: { name: string; gpKey: string } = $props();
  // R10-22: the create flow's next step (Choose what it bundles) lands here: ?focus=bundled brings the section into view
  const focusAsked = (el: HTMLElement) => { if (new URLSearchParams(location.hash.split('?')[1] ?? '').get('focus') === 'bundled') requestAnimationFrame(() => { el.scrollIntoView?.({ block: 'start' }); el.focus(); }); };
  let B = $state<Bundle[] | null | undefined>(undefined);
  let offs = $state<Off[] | null>(null);
  $effect(() => { const k = gpKey; void readBundles(k).then((b) => (B = b)); void catalog().then((c) => (offs = c.offerings.filter((o) => o.requestable && o.snippet?.ref)), () => (offs = null)); });
  // the offerings it may bundle: requestable ones it does not bundle yet
  const left = $derived((offs ?? []).filter((o) => !(B ?? []).some((b) => b.offering === o.n)));
  let pick = $state('');
  let edit = $state<Record<string, unknown> | null>(null);
  let what = $state('');
  let plan = $state<BlockPlan | null>(null);
  let refused = $state<{ code: string; message: string } | null>(null);
  let busy = $state(false);
  let done = $state<{ ref: string; draft: boolean } | null>(null);
  const major = (v: string) => (/^\d+/.exec(v)?.[0] ?? '');
  async function preview(e: Record<string, unknown>, w: string) {
    edit = e; what = w; busy = true; plan = null; refused = null; done = null;
    try { const p = await planBlock({ kind: 'golden-path', name, edit: e }); const r = p.refusals?.[0]; if (r) refused = { code: r.code, message: r.message }; else plan = p; }
    catch (err) { refused = refusalOf(err); } finally { busy = false; }
  }
  const add = () => { const o = left.find((x) => x.n === pick); if (o) void preview({ [`dependencies.${o.n}`]: { ref: o.snippet!.ref, ...(major(o.v) ? { compatibility: `^${major(o.v)}.0.0` } : {}) } }, `Add ${o.n}`); };
  const remove = (b: Bundle) => preview({ [`dependencies.${b.dep}`]: null }, `Remove ${b.offering}`);
  async function publish() {
    if (!plan?.intentDigest || !edit) return;
    busy = true;
    try { const p = plan; done = await publishSigned([p], () => send('blockPublish', { kind: 'golden-path', name, edit: $state.snapshot(edit!), intentDigest: p.intentDigest! })); if (!done) return; forget(); toast(done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : publishedSaid(done.ref)); }
    catch (err) { refused = refusalOf(err); plan = null; } finally { busy = false; }
  }
  const cli = $derived(`pacto block plan golden-path/${name}${Object.entries(edit ?? {}).map(([k, v]) => ` --set '${k}=${JSON.stringify(v)}'`).join('')}`);
  const spec = $derived(promptOf({ kind: 'golden path', name, goal: `Change the offerings the golden path ${name} bundles`, cmd: cli, mcp: 'pacto_block_plan, then pacto_block_publish', person: true, personAct: `publish the next version of ${name}`,
    steps: ['Plan the next version with pacto_block_plan and the dependencies.<name> edit path.', 'Show who the change reaches: services created from it later request what it bundles.', 'Stop before publishing: a person publishes the plan by its intent digest.'] }));
</script>

<section class="sec" id="gp-bundled" aria-labelledby="gpb-h"><h2 class="h4" id="gpb-h" tabindex="-1" {@attach focusAsked}>Bundled offerings <span class="more" {...figAttrs('golden.bundled', name)}>{B ? factSaid(fact('golden.bundled', B)) : B === null ? 'unknown' : ''}</span></h2>
  <p class="more">Every service created from {name} requests these. A change is the golden path's next version; services created before keep what they have.</p>
  {#if B === undefined}<p class="more" role="status" aria-busy="true">Pacto is reading what it bundles…</p>
  {:else if B === null}<p class="more">Pacto could not read what it bundles, so it is unknown here.</p>
  {:else}<ul class="pe-chips">{#each B as b (b.dep)}<li class="pe-chip"><a class="apv" href={detailHref('off', b.offering)}>{b.offering}</a>{#if mayPublish(PLATFORM)}<button type="button" data-gpb-rm={b.dep} aria-label="Remove {b.offering} from {name}" disabled={busy} onclick={() => remove(b)}>×</button>{/if}</li>{:else}<li class="more">It bundles nothing yet.</li>{/each}</ul>{/if}
  <div class="form gpb-add"><label class="fld"><span>Add an offering</span><select data-gpb-pick="1" bind:value={pick} disabled={!left.length}>{#if !left.length}<option value="">{offs === null ? 'the catalog is unknown' : 'every requestable offering is bundled'}</option>{:else}<option value="">pick an offering</option>{#each left as o (o.key)}<option value={o.n}>{o.n} {o.v}</option>{/each}{/if}</select></label><button type="button" class="btn" data-gpb-add="1" disabled={busy || !pick || B == null} onclick={add}>Plan adding it</button>{#if !busy && (!pick || B == null)}<!-- R11-16 (disabled-why): the reason sits beside the disabled button --><span class="more" data-why>{B == null ? 'Pacto is reading the golden path first.' : left.length ? 'Pick an offering to add first.' : 'Every requestable offering is in it already.'}</span>{/if}</div>
  {#if refused}<Refusal r={refused} />
  {:else if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done.draft ? `Saved ${done.ref} as a draft: a person accepts it with their own signature.` : publishedSaid(done.ref)}</p>
  {:else if plan}<details class="md" open><summary>{what}: the next version</summary><pre class="code">{plan.declarations}</pre></details><div class="actions"><button type="button" class="btn primary" data-gpb-pub="1" disabled={busy} onclick={publish}>Publish the next version</button></div>{/if}
  {#if edit}<Cli s={cli} />{/if}
  <div class="actions"><AgentPrompt {spec} /></div>
</section>
