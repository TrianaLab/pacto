<script module lang="ts">
  import { edGraph, edAddGate, edDropGate, blockFor, type EdDraft, type EdErr, type PlatformMap } from '../../data/api/arrives.ts';
  // The gates on one step, the only place they are added or taken off (#600 M15l): the Build map's drop onto a line calls
  // stepAdd too, so every gate edit goes into the shared ladder draft through this file and the one Review and publish.
  export function stepAdd(M: NonNullable<PlatformMap>, x: EdDraft, lid: string, seg: string, type: string): EdErr | null {
    const l = edGraph(M, x).ladders.find((y) => y.id === lid);
    return edAddGate(x, l?.gates[seg] ?? [], lid, seg, type, blockFor(M, type));
  }
</script>

<script lang="ts">
  import { canChange, PLATFORM } from '../../../lib/session.svelte.ts';
  // One gate, and the gates on one step, seen and edited in one place (#600 M15i, M15l). A gate on Delivery's map, on a
  // ladder's step, on an environment and Build's gate chip all open it. With a step (r, from) and no gate it is that step:
  // each ladder's gates on the way in with the same words everywhere (its name, its rule, who sets it, what waits here),
  // + Add gate and Remove, both into the shared ladder draft. With a gate on a step it is that gate there: its rule, who
  // sets it, its rule per ladder and what waits at it. Without a step it is the gate block itself: where it is used, a
  // removal for each step (into the draft) and the block's delete. Edit gate opens the create-a-gate form prefilled with
  // the block's rule, for every gate a block sets; a gate a Stage sets links to the Stages that set it, and its waves or
  // error budget is set on the platform map as a progressive gate block, its vulnerability threshold in Settings (#600 M15p).
  import Gico from './Gico.svelte';
  import { edgeGate, mFHref, PATH_HREF, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { gateName, MAP_WORDS, advIds } from '../../kit/vocab.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { closeDialog } from '../../ui.svelte.ts';
  import type { Gate, Rung } from '../../data/api/delivery.ts';
  import { ageWords, vulnRuleWords } from '../../data/api/vulns.ts';
  import { readMap, edLoad, edSave, edDiff, gateEdit, gateLift, gateWords, cfHref, cfGateAt, slugName } from '../../data/api/arrives.ts';
  // ro: read-only (Delivery, a service or a Stage page): who owns the gate, what waits there now and Edit in Path to production
  type Props = { X: MapX; g?: Gate | null; r?: Rung | null; from?: string; lad?: string; place?: 'dialog' | 'card'; draft?: EdDraft | null; onedit?: (x: EdDraft) => void; ro?: boolean };
  let { X, g = null, r = null, from = '', lad = '', place = 'dialog', draft = null, onedit, ro = false }: Props = $props();
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;

  // the whole published platform map (never the page's view of it, which a team filter narrows) and the shared draft
  let full = $state<PlatformMap>(null);
  $effect(() => { void readMap().then((m) => (full = m)); });
  let own = $state<EdDraft | null>(null);
  $effect.pre(() => { if (full && !draft && !own) own = edLoad(full); });
  const D = $derived(ro ? null : draft ?? own);
  const DG = $derived(full && D ? edGraph(full, D) : null);
  const pending = $derived(full && D ? edDiff(full, D).length : 0);
  let err = $state<EdErr | null>(null);
  let said = $state('');
  function edit(fn: (x: EdDraft) => EdErr | null | void, done = '') {
    if (!D) return;
    const x = $state.snapshot(D) as EdDraft; const bad = fn(x);
    if (bad) { err = bad; said = ''; return; }
    err = null; said = done; edSave(x); if (draft && onedit) onedit(x); else own = x;
  }

  // a gate picked on the step opens here; Back returns to the step
  let cur = $state<Gate | null>(null);
  const G = $derived(g ?? cur);
  // the ladders that take the step from → r (one when the host names it), drawn from the draft when Pacto read the map
  const L = $derived(DG?.ladders ?? X.ladders);
  const seg = $derived(`${from}>${r?.id ?? ''}`);
  const stepLads = $derived(r && from ? L.filter((l) => (!lad || l.id === lad) && l.path.some((x, i) => i && x === r.id && l.path[i - 1] === from)) : []);
  const gatesOn = (l: { gates: Record<string, Gate[]> }) => l.gates[seg] ?? [];
  const heldOf = (x: Gate, l: { held?: Record<string, number> }): string => (x.state === 'holding' ? String(l.held?.[seg] ?? 0) : x.state === 'unknown' ? 'unknown' : '0');
  const ownerOf = (x: Gate) => (x.block ? `the gate block ${x.block} on the ${MAP_WORDS.doc}` : x.state.startsWith('draft') ? `the gate block ${blockFor(full ?? {}, x.type)}, in this draft` : x.stages ? `the ${plural(x.stages, 'Stage')} into ${r?.name ?? ''}` : `the Stages into ${r?.name ?? ''}`);
  // a gate the platform map sets (a gate block, or one this draft adds) is taken off here; one only a Stage sets is the Stage's
  const mapSet = (x: Gate) => !!x.block || x.state.startsWith('draft');
  let pick = $state<Record<string, string>>({});
  const types = $derived((full?.gates ?? []).map((x) => x.type));

  const k = $derived(r ? X.rungs.indexOf(r) : -1);
  const waitHere = $derived(r ? X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)) : []);
  const here = $derived(r && G ? X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)) : []);
  // every step that names this gate, over every ladder
  const uses = $derived(G ? L.flatMap((l) => l.path.slice(1).flatMap((b, i) => { const x = (l.gates[`${l.path[i]}>${b}`] ?? []).find((y) => y.type === G.type); return x ? [{ key: `${l.id}:${l.path[i]}>${b}`, lid: l.id, name: l.name, a: l.path[i], b, g: x }] : []; })) : []);
  // the vulnerability gate's threshold and scan age, from the rule the server writes (vulns.ts vGatesOf reads it the same way)
  const sev = $derived(G?.rule.match(/at or above (\w+)/)?.[1] ?? 'unknown');
  const age = $derived(G?.rule.match(/no older than (\S+)/)?.[1] ?? '168h');
  const into = $derived(r?.name ?? 'production');
  const vSpec = $derived(promptOf({ kind: 'gate', name: `vulnerabilities into ${into}`, goal: `Explain why each change waits at the vulnerability gate into ${into}`, payoff: 'owners know whether to upgrade, record a VEX statement or ask for an exception', ev: [G?.rule ?? '', ...here.map((t) => `${t.svc} ${t.ver}: waits at the gate`)], codes: ['VulnerabilityBlocksPromotion', 'VulnerabilityUnknown', 'ScanTooOld'], cmd: 'pacto delivery explain', mcp: 'pacto_delivery_explain, then pacto_fleet_affected', steps: ['Read each verdict with pacto_delivery_explain.', 'For a block, name the advisory and the fixed version with pacto_fleet_affected.', 'Report per change: upgrade, VEX statement or exception, and who decides.'] }));
  // Edit gate: every gate a block sets opens the create-a-gate form with the block's own rule
  const ed = $derived(G && !ro ? gateEdit(G, G.block ? full?.bvals?.[G.block] : undefined) : null);
  function editGate() {
    if (!ed || !G) return;
    const lid = lad || stepLid();
    try { sessionStorage.setItem('pacto-cf-gate', JSON.stringify({ name: ed.name, edit: ed.name, seg: r?.id ?? '', segLad: lid, rules: [ed.rule] })); } catch { /* storage off: the form opens empty */ }
    // the address names the gate edited and the page to return to, so a later new gate never opens as this edit
    const back = location.hash.split('?')[0];
    closeDialog(); location.hash = cfHref('gate', 2, { edit: ed.name, back });
  }
  // Set on the platform map (#600 M15p): a waves or error budget gate only the Stages set becomes a progressive gate block
  // on this step, for every Stage into it, through the same create-a-gate form and the shared draft
  const lift = $derived(G && r && !ro ? gateLift(G, r.id) : null);
  function liftGate() {
    if (!lift || !r) return;
    const lid = lad || stepLid();
    try { sessionStorage.setItem('pacto-cf-gate', JSON.stringify({ name: lift.name, edit: '', seg: r.id, segLad: lid, rules: [lift.rule], lift: true })); } catch { /* storage off: the form opens empty */ }
    const back = location.hash.split('?')[0];
    closeDialog(); location.hash = cfHref('gate', 2, { back });
  }
  const stepLid = () => (r && G ? L.find((l) => l.path.some((x, i) => i && x === r.id && (!from || l.path[i - 1] === from) && l.gates[`${l.path[i - 1]}>${x}`]?.some((y) => y.type === G.type)))?.id ?? '' : '');
  // Remove: the gate leaves each step it is on (this step, or the one picked under Where it is used) in the draft
  const removeAt = (steps: { lid: string; a: string; b: string; g: Gate }[]) => { const t = G!.type; edit((x) => { for (const s of steps) { const bad = edDropGate(x, s.lid, `${s.a}>${s.b}`, t, s.g.block); if (bad) return bad; } }, `${gateName(t)} is off ${plural(steps.length, 'step')} in this draft.`); };
  const onStep = $derived(G && r ? uses.filter((u) => u.b === r.id && (!from || u.a === from) && (!lad || u.lid === lad)) : []);
  const bn = $derived(G ? ed?.name ?? (G.block || slugName(G.type)) : '');
  const del = $derived<DelItem | null>(G && !r && !ro ? { key: 'gateblock:' + G.type, label: 'Delete gate', verb: 'Delete', kind: 'gate', name: bn, uses: uses.map((u) => `on the way into ${nm(u.b)} in ladder ${u.name}`), usesLabel: 'Where it is used', change: { kind: 'policy', name: bn, action: 'delete' } } : null);
  // a gate no block sets: who sets it, and the Stages to open to change it
  const stageOwned = $derived(!!G && !ed && G.type !== 'check');
  const low = (t: string) => gateName(t).replace(/^./, (c) => c.toLowerCase());
  const fixed = $derived(!G ? '' : G.type === 'check' ? 'Every promotion runs the contract check; no gate block sets it, so there is nothing to edit or remove.'
    : lift ? `Each Stage sets its own ${low(G.type)}. Set on the platform map puts a ${low('waves')} gate block with this rule on this step, for every Stage into ${r?.name ?? ''}, through your platform map draft; each Stage's own setting keeps applying beside it.`
    : G.type === 'vuln' ? "Each Stage turns on its own vulnerability check and may only tighten the installation's threshold and scan age: change those for every Stage in Settings."
    : stageOwned ? `Each Stage sets its own ${low(G.type)}: open a Stage to see it.` : '');
  const stages = $derived(r?.svcs ?? []);
  // without a step: what it would hold now over every step it guards; unknown when one of its verdicts there is
  const held = $derived.by((): number | 'unknown' => { if (!G) return 0; let n = 0; for (const l of X.ladders) for (const [sg, gs] of Object.entries(l.gates)) { const x = gs.find((y) => y.type === G.type); if (!x) continue; if (x.state === 'unknown') return 'unknown'; if (x.state === 'holding') n += l.held?.[sg] ?? 0; } return n; });
  const per = $derived(from && r ? X.ladders.filter((l) => l.path.some((x, i) => i && l.path[i - 1] === from && x === r.id)) : []);
</script>

{#snippet head()}{#if G}<Gico k={G.type} /> {from && G.type !== 'readiness' ? gateName(G.type) : G.label === G.type ? gateName(G.type) : G.label} <span class="more">{r ? `${from ? `${nm(from)} → ` : 'into '}${r.name}` : `gate · ${gateName(G.type)}`}</span>{:else}Gates on the way into {r?.name ?? ''} <span class="more">from {nm(from)}</span>{/if}{/snippet}
{#snippet roLine()}A gate is a check a change must pass on this step. {G && !G.block ? `Set by ${ownerOf(G)}` : 'Owned by team platform'}. Waiting here now: {waitHere.map((t) => `${t.svc} ${t.ver}`).join(', ') || 'nothing'}. <a href={PATH_HREF} data-gpath="1" onclick={() => closeDialog()}>Edit in Path to production</a>{/snippet}
{#snippet review()}{#if err}<p class="mp-ref" role="alert"><span class="g g-err" aria-hidden="true">✕</span> <b class="mono">{err[0]}</b> {err[1]}</p>{/if}<p class="more" role="status">{said}</p>{#if pending}<p class="actions"><a class="btn primary" href="#/build/environments?step=3" data-greview="1" onclick={() => closeDialog()}>{MAP_WORDS.review} · {plural(pending, 'change')}</a></p>{/if}{/snippet}
{#if place === 'card'}<h3 class="h4 mt-ch lm-dh" id="mtc-h" tabindex="-1">{@render head()}</h3>{:else}<h2 tabindex="-1" class="lm-dh">{@render head()}</h2>{/if}
{#if !G && r}
  {#each stepLads as l (l.id)}{@const gs = gatesOn(l)}{@const key = `${l.id}|${seg}`}{@const other = types.filter((t) => !gs.some((x) => x.type === t))}
    <h4 class="h4">{l.name}</h4>
    <ul class="rows mt-cgates">{#each gs as x (x.type)}<li><span class="t1"><button type="button" class="linkb" data-gopen="{l.id}|{x.type}" onclick={() => (cur = x)}><Gico k={x.type} /> {gateName(x.type)}</button> <span class="more">{gateWords(x)}</span></span><span class="s"><span class="more">set by {ownerOf(x)} · waits here {heldOf(x, l)}</span></span>{#if D && mapSet(x)}<span class="r">{#if canChange(PLATFORM)}<button type="button" class="btn sm" data-grm="{l.id}|{x.type}" aria-label="Remove {gateName(x.type)} from {l.name}: {nm(from)} → {r.name}" onclick={() => edit((y) => edDropGate(y, l.id, seg, x.type, x.block), `${gateName(x.type)} is off this step in this draft.`)}>Remove</button>{/if}</span>{/if}</li>{:else}<li class="more">No gate yet: changes pass straight through.</li>{/each}</ul>
    {#if D && full}<div class="mt-add"><label class="fld"><span>Add a gate</span><select data-gsel={key} value={pick[key] || other[0] || ''} onchange={(e) => (pick[key] = e.currentTarget.value)}>{#each types as t (t)}<option value={t}>{gateName(t)}{gs.some((x) => x.type === t) ? ' (already on this step)' : ''}</option>{/each}</select></label><button type="button" class="btn sm" data-gadd={key} disabled={!types.length} onclick={() => { const t = pick[key] || other[0] || types[0]; if (t) edit((y) => stepAdd(full!, y, l.id, seg, t), `${gateName(t)} waits here in this draft.`); }}>+ Add gate</button><a class="btn sm" href={cfHref('gate', 1)} data-gnew={key} onclick={(e) => { e.preventDefault(); closeDialog(); location.hash = cfGateAt(l.id, r.id); }}>Create a gate</a></div>{#if gs.length}<p class="more mt-onstep">One gate per type on each step: {gs.map((x) => gateName(x.type)).join(', ')} {gs.length === 1 ? 'is' : 'are'} already here.</p>{/if}{/if}
  {:else}<p class="more">No ladder takes the step from {nm(from)} into {r.name}.</p>{/each}
  {#if !full && !ro}<p class="more">Pacto is reading the {MAP_WORDS.doc}: gates are added and removed here once it answers.</p>{/if}
  {#if ro}<p class="more">{@render roLine()}</p>{/if}
  {@render review()}
  {#if place === 'dialog'}<div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>{/if}
{:else if G}
  {#if cur && !g}<p><button type="button" class="btn sm" data-gback="1" onclick={() => (cur = null)}>← The step</button></p>{/if}
  <ul class="rows"><li><span class="t1">{G.rule || G.label}</span></li>{#if G.type === 'vuln' && vulnRuleWords(G.rule || '')}<li><span class="more">{vulnRuleWords(G.rule || '')}</span></li>{/if}</ul>
  {#if r}<dl class="kvg"><dt>Set in</dt><dd>{G.block ? `the gate block ${G.block} on the ${MAP_WORDS.doc}${G.stages ? `, run by the ${plural(G.stages, 'Stage')} into ${r.name}` : ''}` : G.stages ? `the ${plural(G.stages, 'Stage')} into ${r.name}` : `the Stages into ${r.name}`}</dd>{#if G.type === 'vuln'}<dt>Scans</dt><dd>Judged on the signed SBOM, scan and VEX statements attached to each image: a refusal is <span class="mono">VulnerabilityBlocksPromotion</span>; an image with no SBOM or a scan too old waits for a person (<span class="mono">VulnerabilityUnknown</span>, <span class="mono">ScanTooOld</span>).</dd>{/if}{#if per.length}<dt>Per ladder</dt><dd>{#each per as l, i (l.id)}{#if i}<br>{/if}{l.name}: {edgeGate(X, r, from, l).map((x) => x.label).join(', ') || 'no gate'}{/each}</dd>{/if}{#if fixed}<dt>Change it</dt><dd>{fixed}{#if stageOwned && stages.length} {#each stages.slice(0, 3) as sv, i (sv)}{#if i}, {/if}<a href="#/stages/{encodeURIComponent(sv)}/{encodeURIComponent(r.id)}" data-gstage={sv}>{sv} → {r.name}</a>{/each}{#if stages.length > 3} and {stages.length - 3} more{/if}{/if}</dd>{/if}<dt>Here now</dt><dd>{here.length ? here.map((t) => `${t.svc} ${t.ver}`).join(', ') : 'nothing'}</dd></dl>
    {#if G.type === 'vuln'}<h3 class="h4">Verdicts <span class="more">severity {sev}, scans within {ageWords(age)}</span></h3><ul class="rows vg-rows">{#each here as t (t.id)}<li><span class="t1"><a href="#/services/{encodeURIComponent(t.svc)}">{t.svc}</a> {t.ver}</span><span class="s">{t.why}{#each advIds(t.why) as id (id)}{' · '}<a href="#/vulnerabilities/{encodeURIComponent(id)}?do=exception" data-gexc={id}>{id}: add an exception</a>{/each}</span></li>{:else}<li class="more">Nothing waits at this gate.</li>{/each}</ul>{/if}
  {:else}<p class="more">Would hold {held === 'unknown' ? 'an unknown number of changes' : plural(held, 'change')} now.</p><h4 class="h4">Where it is used <span class="more">{uses.length} · the environments whose way in it guards</span></h4><ul class="rows">{#each uses as u (u.key)}<li><a class="t1" href={mFHref(`env:${u.b}/gate:${u.key}`)}>on the way into {nm(u.b)} in ladder {u.name}</a>{#if D && mapSet(u.g)}<span class="r">{#if canChange(PLATFORM)}<button type="button" class="btn sm" data-grm="{u.lid}|{G.type}" aria-label="Remove from {nm(u.a)} → {nm(u.b)} in {u.name}" onclick={() => removeAt([u])}>Remove</button>{/if}</span>{/if}</li>{:else}<li class="more">Not on any ladder yet: drag it onto a line.</li>{/each}</ul>{#if fixed}<p class="more">{fixed}</p>{/if}{/if}
  {@render review()}
  {#if ro}<p class="more">{@render roLine()}</p>{/if}
  <div class="actions">{#if lift}<button type="button" class="btn" data-glift="{r?.id ?? ''}|{G.type}|{from}" onclick={liftGate}>Set on the platform map</button>{/if}{#if G.type === 'vuln' && !G.block && !ro}<a class="btn" href="#/settings?q=vulnerabilities" data-gvset="1" onclick={() => closeDialog()}>Change the threshold</a>{/if}{#if ed}<button type="button" class="btn" data-gedit="{r?.id ?? ''}|{G.type}|{from}" onclick={editGate}>Edit gate</button>{#if r && D && onStep.some((u) => mapSet(u.g))}{#if canChange(PLATFORM)}<button type="button" class="btn" data-gremove="{r.id}|{G.type}|{from}" onclick={() => removeAt(onStep.filter((u) => mapSet(u.g)))}>Remove from this step</button>{/if}{/if}{/if}{#if del}<DelMenu items={[del]} />{/if}{#if G.type === 'vuln'}<a class="btn" href="#/vulnerabilities">Open vulnerabilities</a><AgentPrompt spec={vSpec} />{/if}{#if place === 'dialog'}<button type="button" class="btn" data-dclose="1">Close</button>{/if}</div>
{/if}
