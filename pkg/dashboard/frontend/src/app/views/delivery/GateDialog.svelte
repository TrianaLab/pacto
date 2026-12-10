<script lang="ts">
  // One gate, seen and edited in one place (#600 M15i): a gate on Delivery's map, on a ladder's step and Build's gate
  // chip all open it. On a step (r, from) it is that gate there: its rule, where it is set, its rule per ladder and what
  // waits at it (Here now). Without a step it is the gate block itself: where it is used, and a removal for each step plus
  // its delete. Its title names the gate's kind ("soak staging → production"); readiness keeps its minimum, the figure the
  // step is judged by.
  import Gico from './Gico.svelte';
  import { edgeGate, mFHref, type MapX } from './delivery.ts';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import DelMenu from '../../kit/DelMenu.svelte';
  import type { DelItem } from '../../kit/del.ts';
  import { closeDialog } from '../../ui.svelte.ts';
  import type { Gate, Rung } from '../../data/api/delivery.ts';
  import { ageWords, vulnRuleWords } from '../../data/api/vulns.ts';
  import { advIds } from '../../kit/vocab.ts';
  let { X, g, r = null, from = '', place = 'dialog' }: { X: MapX; g: Gate; r?: Rung | null; from?: string; place?: 'dialog' | 'card' } = $props();
  const nm = (id: string) => X.rungs.find((x) => x.id === id)?.name || id;
  const k = $derived(r ? X.rungs.indexOf(r) : -1);
  const here = $derived(r ? X.toks.filter((t) => t.k === k && t.at === 'c' && (!from || t.from === from)) : []);
  // every step that names this gate, over every ladder
  const uses = $derived(X.ladders.flatMap((l) => l.path.slice(1).map((b, i) => ({ key: `${l.id}:${l.path[i]}>${b}`, name: l.name, a: l.path[i], b })).filter((u) => (l.gates[`${u.a}>${u.b}`] ?? []).some((x) => x.type === g.type))));
  // the vulnerability gate's threshold and scan age, from the rule the server writes (vulns.ts vGatesOf reads it the same way)
  const sev = $derived(g.rule.match(/at or above (\w+)/)?.[1] ?? 'unknown');
  const age = $derived(g.rule.match(/no older than (\S+)/)?.[1] ?? '168h');
  const into = $derived(r?.name ?? 'production');
  const vSpec = $derived(promptOf({ kind: 'gate', name: `vulnerabilities into ${into}`, goal: `Explain why each change waits at the vulnerability gate into ${into}`, payoff: 'owners know whether to upgrade, record a VEX statement or ask for an exception', ev: [g.rule, ...here.map((t) => `${t.svc} ${t.ver}: waits at the gate`)], codes: ['VulnerabilityBlocksPromotion', 'VulnerabilityUnknown', 'ScanTooOld'], cmd: 'pacto delivery explain', mcp: 'pacto_delivery_explain, then pacto_fleet_affected', steps: ['Read each verdict with pacto_delivery_explain.', 'For a block, name the advisory and the fixed version with pacto_fleet_affected.', 'Report per change: upgrade, VEX statement or exception, and who decides.'] }));
  // Edit and Remove (#600 M13c2, M15b): a step names its gate blocks (the read carries the name the published platform map
  // gives each, g.block), so Edit opens the create-a-gate form prefilled with this gate's rule and replans that block;
  // Remove plans the platform map without the gate on this step, then deletes the gate block once no step names it. The
  // helpers load with the Build chunk on open. A gate no block sets says where it is changed instead: waves a Stage declares
  // are its own, a progressive gate block on the map is edited here.
  const lad = $derived(!r ? '' : X.ladders.find((l) => l.path.some((x, i) => i && x === r.id && (!from || l.path[i - 1] === from) && l.gates[`${l.path[i - 1]}>${x}`]?.some((y) => y.type === g.type)))?.id ?? '');
  let blk = $state<{ edit: { name: string; rule: object } | null; href: string; dels: DelItem[]; del: DelItem | null } | null>(null);
  $effect(() => {
    const [gt, rule, gb, rid, f, label, rn, us] = [g.type, g.rule, g.block, r?.id ?? '', from, g.label, r?.name ?? '', uses];
    // the removal plans the whole published platform map (every environment with its offerings and assignments), never
    // the page's view of it, which a team filter narrows: a map planned from that would drop what the view leaves out
    void import('../../data/api/arrives.ts').then(async (A) => {
      const e = A.gateEdit({ type: gt, rule, block: gb }); if (!e && rid) { blk = null; return; }
      // a gate no block sets still names the block its delete would remove, as the platform map writes a new one
      const bn = e?.name ?? (gb || A.slugName(gt));
      const full = await A.readMap(); if (!full) { blk = null; return; }
      const remove = (to: string, fr: string, toName: string): DelItem[] => { const rm = A.gateRemoval(full, to, fr, gt); return rm.steps.length ? [{ key: `gate:${to}|${gt}|${fr}`, label: rid ? 'Remove gate' : `Remove from ${nm(fr)} → ${toName}`, verb: 'Remove', kind: 'gate', name: `${label} into ${toName}`, usesLabel: 'Impact', sensitive: true, change: rm.change,
        uses: [...rm.steps.map((x) => `it leaves ${x}`), rm.stillUsed ? `the gate block ${bn} stays: another step names it` : `the gate block ${bn} is deleted once no step names it`],
        ...(rm.stillUsed ? {} : { then: { kind: 'policy', name: bn, action: 'delete' } }) }] : []; };
      // without a step: a removal for each step that names it (one per step, however many ladders take it), and the gate
      // block's delete, refused while a step names it
      blk = { edit: e, href: A.cfHref('gate', 2), dels: rid ? remove(rid, f, rn) : [...new Map(us.flatMap((u) => remove(u.b, u.a, nm(u.b))).map((x) => [x.key, x])).values()],
        del: rid ? null : { key: 'gateblock:' + gt, label: 'Delete gate', verb: 'Delete', kind: 'gate', name: bn, uses: us.map((u) => `on the way into ${nm(u.b)} in ladder ${u.name}`), usesLabel: 'Where it is used', change: { kind: 'policy', name: bn, action: 'delete' } } };
    });
  });
  function edit() {
    if (!blk?.edit) return;
    try { sessionStorage.setItem('pacto-cf-gate', JSON.stringify({ name: blk.edit.name, edit: blk.edit.name, seg: r?.id ?? '', segLad: lad, rules: [blk.edit.rule] })); } catch { /* storage off: the form opens empty */ }
    // the address names the gate edited and the page to return to, so a later new gate never opens as this edit
    const back = location.hash.split('?')[0];
    closeDialog(); location.hash = `${blk.href}&${new URLSearchParams({ edit: blk.edit.name, ...(back ? { back } : {}) })}`;
  }
  const fixed = $derived(g.type === 'check' ? 'Every promotion runs the contract check; no gate block sets it, so there is nothing to edit or remove.'
    : g.type === 'verify' || g.type === 'soak' ? 'Each Stage sets its own verify gates and the window they judge: change them in the service\'s delivery declaration.'
    : g.type === 'vuln' ? 'Each Stage sets its own vulnerability gate, its minSeverity and maxScanAge in spec.gates.vulnerabilities: change them in the service\'s delivery declaration.'
    : (g.type === 'waves' || g.type === 'budget') && !g.block ? 'Each Stage sets its own waves and error budget: change them in the service\'s delivery declaration.' : '');
  // without a step: what it would hold now over every step it guards; unknown when one of its verdicts there is
  const held = $derived.by((): number | 'unknown' => { let n = 0; for (const l of X.ladders) for (const [sg, gs] of Object.entries(l.gates)) { const x = gs.find((y) => y.type === g.type); if (!x) continue; if (x.state === 'unknown') return 'unknown'; if (x.state === 'holding') n += l.held?.[sg] ?? 0; } return n; });
  const per = $derived(from && r ? X.ladders.filter((l) => l.path.some((x, i) => i && l.path[i - 1] === from && x === r.id)) : []);
</script>

{#snippet head()}<Gico k={g.type} /> {from && g.type !== 'readiness' ? g.type : g.label} <span class="more">{r ? `${from ? `${nm(from)} → ` : 'into '}${r.name}` : `gate · ${g.label}`}</span>{/snippet}
{#if place === 'card'}<h3 class="h4 mt-ch lm-dh" id="mtc-h" tabindex="-1">{@render head()}</h3>{:else}<h2 tabindex="-1" class="lm-dh">{@render head()}</h2>{/if}<ul class="rows"><li><span class="t1">{g.rule || g.label}</span></li>{#if g.type === 'vuln' && vulnRuleWords(g.rule || '')}<li><span class="more">{vulnRuleWords(g.rule || '')}</span></li>{/if}</ul>{#if r}<dl class="kvg"><dt>Set in</dt><dd>{g.block ? `the gate block ${g.block} on the platform map${g.stages ? `, run by the ${plural(g.stages, 'Stage')} into ${r.name}` : ''}` : g.stages ? `the ${plural(g.stages, 'Stage')} into ${r.name}` : `the Stages into ${r.name}`}</dd>{#if g.type === 'vuln'}<dt>Scans</dt><dd>Judged on the signed SBOM, scan and VEX statements attached to each image: a refusal is <span class="mono">VulnerabilityBlocksPromotion</span>; an image with no SBOM or a scan too old waits for a person (<span class="mono">VulnerabilityUnknown</span>, <span class="mono">ScanTooOld</span>).</dd>{/if}{#if per.length}<dt>Per ladder</dt><dd>{#each per as l, i (l.id)}{#if i}<br>{/if}{l.name}: {edgeGate(X, r, from, l).map((x) => x.label).join(', ') || 'no gate'}{/each}</dd>{/if}{#if fixed}<dt>Change it</dt><dd>{fixed}</dd>{/if}<dt>Here now</dt><dd>{here.length ? here.map((t) => `${t.svc} ${t.ver}`).join(', ') : 'nothing'}</dd></dl>{#if g.type === 'vuln'}<h3 class="h4">Verdicts <span class="more">severity {sev}, scans within {ageWords(age)}</span></h3><ul class="rows vg-rows">{#each here as t (t.id)}<li><span class="t1"><a href="#/services/{encodeURIComponent(t.svc)}">{t.svc}</a> {t.ver}</span><span class="s">{t.why}{#each advIds(t.why) as id (id)}{' · '}<a href="#/vulnerabilities/{encodeURIComponent(id)}?do=exception" data-gexc={id}>{id}: add an exception</a>{/each}</span></li>{:else}<li class="more">Nothing waits at this gate.</li>{/each}</ul>{/if}
{:else}<p class="more">Would hold {held === 'unknown' ? 'an unknown number of changes' : plural(held, 'change')} now.</p><h4 class="h4">Where it is used <span class="more">{uses.length} · the environments whose way in it guards</span></h4><ul class="rows">{#each uses as u (u.key)}<li><a class="t1" href={mFHref(`env:${u.b}/gate:${u.key}`)}>on the way into {nm(u.b)} in ladder {u.name}</a></li>{:else}<li class="more">Not on any ladder yet: drag it onto a line.</li>{/each}</ul>{#if fixed}<p class="more">{fixed}</p>{/if}{/if}<div class="actions">{#if blk}{#if blk.edit}<button type="button" class="btn" data-gedit="{r?.id ?? ''}|{g.type}|{from}" onclick={edit}>Edit gate</button>{/if}<DelMenu items={blk.dels} />{#if blk.del}<DelMenu items={[blk.del]} />{/if}{/if}{#if g.type === 'vuln'}<a class="btn" href="#/vulnerabilities">Open vulnerabilities</a><AgentPrompt spec={vSpec} />{/if}{#if place === 'dialog'}<button type="button" class="btn" data-dclose="1">Close</button>{/if}</div>
