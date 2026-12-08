<script lang="ts">
  // The mockup's gateDialog(): one gate on a step, its rule, where it is set, its rule per ladder and what waits at it. What
  // waits names the changes at the gate (Here now); the gate draws no state of its own beside them, as the mockup's. On a step
  // its title names the gate's kind (the mockup's "soak staging → production", "vuln audit → production"); readiness keeps its
  // minimum, the figure the step is judged by.
  import Gico from './Gico.svelte';
  import { edgeGate, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { closeDialog } from '../../ui.svelte.ts';
  import type { Gate, Rung } from '../../data/api/delivery.ts';
  import { ageWords } from '../../data/api/vulns.ts';
  let { X, g, r, from }: { X: MapX; g: Gate; r: Rung; from: string } = $props();
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;
  const k = $derived(X.rungs.indexOf(r));
  const here = $derived(X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)));
  // the vulnerability gate's threshold and scan age, from the rule the server writes (vulns.ts vGatesOf reads it the same way)
  const sev = $derived(g.rule.match(/at or above (\w+)/)?.[1] ?? 'unknown');
  const age = $derived(g.rule.match(/no older than (\S+)/)?.[1] ?? '168h');
  const vSpec = $derived(promptOf({ kind: 'gate', name: `vulnerabilities into ${r.name}`, goal: `Explain why each change waits at the vulnerability gate into ${r.name}`, payoff: 'owners know whether to upgrade, record a VEX statement or ask for an exception', ev: [g.rule, ...here.map((t) => `${t.svc} ${t.ver}: waits at the gate`)], codes: ['VulnerabilityBlocksPromotion', 'VulnerabilityUnknown', 'ScanTooOld'], cmd: 'pacto delivery explain', mcp: 'pacto_delivery_explain, then pacto_fleet_affected', steps: ['Read each verdict with pacto_delivery_explain.', 'For a block, name the advisory and the fixed version with pacto_fleet_affected.', 'Report per change: upgrade, VEX statement or exception, and who decides.'] }));
  // Edit and Remove (#600 M13c2, M15b): a step names its gate blocks (the read carries the name the published platform map
  // gives each, g.block), so Edit opens the create-a-gate form prefilled with this gate's rule and replans that block;
  // Remove plans the platform map without the gate on this step, then deletes the gate block once no step names it. The
  // helpers load with the Build chunk on open. A gate no block sets says where it is changed instead: waves a Stage declares
  // are its own, a progressive gate block on the map is edited here.
  const lad = $derived(X.ladders.find((l) => l.path.some((x, i) => i && x === r.id && (!from || l.path[i - 1] === from) && l.gates[`${l.path[i - 1]}>${x}`]?.some((y) => y.type === g.type)))?.id ?? '');
  let blk = $state<{ edit: { name: string; rule: object }; href: string; dels: DelItem[] } | null>(null);
  $effect(() => {
    const [gt, rule, gb, rid, f, label, rn] = [g.type, g.rule, g.block, r.id, from, g.label, r.name];
    // the removal plans the whole published platform map (every environment with its offerings and assignments), never
    // the page's view of it, which a team filter narrows: a map planned from that would drop what the view leaves out
    void import('../../data/api/arrives.ts').then(async (A) => {
      const e = A.gateEdit({ type: gt, rule, block: gb }); if (!e) { blk = null; return; }
      const full = await A.readMap(); if (!full) { blk = null; return; }
      const rm = A.gateRemoval(full, rid, f, gt);
      blk = { edit: e, href: A.cfHref('gate', 2), dels: rm.steps.length ? [{ key: `gate:${rid}|${gt}|${f}`, label: 'Remove gate', verb: 'Remove', kind: 'gate', name: `${label} into ${rn}`, usesLabel: 'Impact', sensitive: true, change: rm.change,
        uses: [...rm.steps.map((x) => `it leaves ${x}`), rm.stillUsed ? `the gate block ${e.name} stays: another step names it` : `the gate block ${e.name} is deleted once no step names it`],
        ...(rm.stillUsed ? {} : { then: { kind: 'policy', name: e.name, action: 'delete' } }) }] : [] };
    });
  });
  function edit() {
    if (!blk) return;
    try { sessionStorage.setItem('pacto-cf-gate', JSON.stringify({ name: blk.edit.name, edit: blk.edit.name, seg: r.id, segLad: lad, rules: [blk.edit.rule] })); } catch { /* storage off: the form opens empty */ }
    closeDialog(); location.hash = blk.href;
  }
  const fixed = $derived(g.type === 'check' ? 'Every promotion runs the contract check; no gate block sets it, so there is nothing to edit or remove.'
    : g.type === 'verify' || g.type === 'soak' ? 'Each Stage sets its own verify gates and the window they judge: change them in the service\'s delivery declaration.'
    : (g.type === 'waves' || g.type === 'budget') && !g.block ? 'Each Stage sets its own waves and error budget: change them in the service\'s delivery declaration.' : '');
  const per = $derived(from ? X.ladders.filter((l) => l.path.some((x, i) => i && l.path[i - 1] === from && x === r.id)) : []);
</script>

<h2 tabindex="-1" class="lm-dh"><Gico k={g.type} /> {from && g.type !== 'readiness' ? g.type : g.label} <span class="more">{from ? `${nm(from)} → ` : 'into '}{r.name}</span></h2><ul class="rows"><li><span class="t1">{g.rule || g.label}</span></li></ul><dl class="kvg"><dt>Set in</dt><dd>{g.block ? `the gate block ${g.block} on the platform map${g.stages ? `, run by the ${plural(g.stages, 'Stage')} into ${r.name}` : ''}` : g.stages ? `the ${plural(g.stages, 'Stage')} into ${r.name}` : `the Stages into ${r.name}`}</dd>{#if g.type === 'vuln'}<dt>Scans</dt><dd>Judged on the signed SBOM, scan and VEX statements attached to each image: a refusal is <span class="mono">VulnerabilityBlocksPromotion</span>; an image with no SBOM or a scan too old waits for a person (<span class="mono">VulnerabilityUnknown</span>, <span class="mono">ScanTooOld</span>). <a href="#/settings?open=security">Vulnerability settings</a></dd>{/if}{#if per.length}<dt>Per ladder</dt><dd>{#each per as l, i (l.id)}{#if i}<br>{/if}{l.name}: {edgeGate(X, r, from, l).map((x) => x.label).join(', ') || 'no gate'}{/each}</dd>{/if}{#if fixed}<dt>Change it</dt><dd>{fixed}</dd>{/if}<dt>Here now</dt><dd>{here.length ? here.map((t) => `${t.svc} ${t.ver}`).join(', ') : 'nothing'}</dd></dl>{#if g.type === 'vuln'}<h3 class="h4">Verdicts <span class="more">severity {sev}, scans within {ageWords(age)}</span></h3><ul class="rows vg-rows">{#each here as t (t.id)}<li><span class="t1"><a href="#/services/{encodeURIComponent(t.svc)}">{t.svc}</a> {t.ver}</span><span class="s">{t.why}</span></li>{:else}<li class="more">Nothing waits at this gate.</li>{/each}</ul>{/if}<div class="actions">{#if blk}<button type="button" class="btn" data-gedit="{r.id}|{g.type}|{from}" onclick={edit}>Edit gate</button><DelMenu items={blk.dels} />{/if}{#if g.type === 'vuln'}<a class="btn" href="#/settings?open=security">Edit threshold</a><a class="btn" href="#/vulnerabilities">Open vulnerabilities</a><AgentPrompt spec={vSpec} />{/if}<button type="button" class="btn" data-dclose="1">Close</button></div>
