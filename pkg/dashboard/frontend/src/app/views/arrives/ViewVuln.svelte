<script lang="ts">
  import type { Fact, FactRow } from '../../data/fact.svelte.ts';
  import { svcKeyOfRow, rowText } from '../../data/factRows.ts';
  import { glyphOf, toneOf, wordOf } from '../../data/states.ts';
  import FactList from '../../kit/FactList.svelte';
  import LoadError from '../../kit/LoadError.svelte';
  import Empty from '../../kit/Empty.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { human } from '../../kit/human.ts';
  import { copyText } from '../../ui.svelte.ts';
  // viewVuln() (#600, M10c) on fleet-affected (515-S15): one advisory, the revisions that carry it grouped
  // by where they run, their owners and consumers, what to do, the vulnerability gate into production and the table.
  // Every row is the server's verdict from signed evidence: a revision with no SBOM or no fresh scan is Unknown, never
  // safe. Pacto writes no VEX statement or notification here: a VEX statement is a document you download and commit
  // (VexForm), each other action shows the exact declaration or command and the agent prompt, and a person signs.
  // Exceptions are planned and published from their drawer (ExceptionForm); the revision drawer opens it on its own one.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { builderHref } from './arrives.ts';
  import Act from '../../kit/Act.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import TodoRail from '../../kit/TodoRail.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Focus, { type FocusNode } from '../../kit/Focus.svelte';
  import VRing, { type RingHit } from './VRing.svelte';
  import Tv from '../../kit/Tv.svelte';
  import Legend from '../../kit/Legend.svelte';
  import Table from '../../kit/Table.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Drawer from '../../kit/Drawer.svelte';
  import Sw from '../../kit/Sw.svelte';
  import Copyable from '../../kit/Copyable.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import ExceptionForm from './ExceptionForm.svelte';
  import VexForm from './VexForm.svelte';
  import { type Aud, vFacts, vLine, found, perService, pkgOf, revOf, whereOf, reasonWords, scanAge, sevWords, scanAgeWords, type AffectedItem, type VGate, type ProductAffected } from '../../data/flows/reads.ts';
  import { vulnFacts, vState, vulnHeading, ownerRevisions, vulnBar, exceptable, gateStrip } from '../../data/flows/vuln.ts';
  import { EMPTY_LINE } from '../../data/flows/words.ts';
  import { promptOf, promptCtx } from '../../kit/prompts.ts';
  import { plural, withQ, q, localStamp, short } from '../../kit/kit.ts';
  import { SECW } from '../../kit/vocab.ts';
  let { id, adv, gates, aud = null }: { id: string; adv: ProductAffected | null; gates: VGate[] | null; aud?: Aud | null } = $props();
  // a crumb never writes the reader's scope (round 3 W11, RC32): the Security lens opens at the scope they have
  const VLENS = '#/?lens=security';
  // a drawer address names one drawer: opening or closing one clears the other's key
  const vHref = (o: Record<string, string> = {}) => withQ('#/vulnerabilities/' + encodeURIComponent(id), { focus: '', do: '', exc: '', ...o });
  const p = $derived(q());
  const f = $derived(p.get('focus') || '');
  const d = $derived(p.get('do') || '');
  // R7-02 (RC12): every figure and state word here reads the advisory's one set of facts (data/flows/vuln.ts)
  const F = $derived(vulnFacts(adv));
  const L = $derived(F.all.rows);
  const hits = $derived(F.hits);
  const unk = $derived(F.unknown.rows);
  const S = $derived(F.services.rows);
  const A = $derived(F.affected.rows);
  // the advisory's counts, served (pkg/facts cve.*)
  const c = $derived(vFacts(id));
  const line = $derived(adv ? vLine(c) : '');
  const top = $derived(hits.find((it) => it.severity) ?? hits[0]);
  const sev = $derived(top?.severity ?? 'unknown');
  const pkg = $derived(top?.packages?.[0]?.name ?? 'unknown package');
  const fix = $derived(top?.fixedIn ?? '');
  const purl = $derived((top?.packages?.[0]?.purl ?? '').replace(/@[^@]*$/, ''));
  // an advisory's severity as its tone, the server's (pkg/facts States advisory.severity, RC06)
  const sevTone = $derived(toneOf('advisory.severity', sev));
  const st = (it: AffectedItem) => vState(it).tone;
  const owner = (it: AffectedItem) => it.owner || 'no owner declared';
  const where = (it: AffectedItem) => whereOf(it) || 'published, not deployed';
  const svcHref = (it: AffectedItem) => '#/services/' + encodeURIComponent(it.service);
  const vgroups = $derived(F.groups);
  // who depends on them: the served cve.consumers (pkg/facts: every service that depends on a revision the advisory affects,
  // never the first 50), drawn from its rows; a consumer the advisory's page read keeps its owner and the service it calls
  const CF = $derived(fact('cve.consumers', { object: id })), MS = $derived(fact('cve.missingSbom', { object: id }));
  // RC12: the consumers drawn and tabled are a page of the served cve.consumers rows (kit/FactList), dressed by the page read
  const consOf = (rows: readonly FactRow[]) => rows.map(svcKeyOfRow).map(({ name }) => F.consumers.rows.find((x) => x.name === name) ?? { name, owner: '', via: '' });
  type Cons = ReturnType<typeof consOf>;
  const specOf = (cons: Cons) => ({
    center: { label: pkg, sub: `${id} · ${sev}${fix ? ` · fixed in ${fix}` : ''}`, tone: sevTone, href: vHref({ focus: 'pkg' }) },
    lt: 'Revisions that carry it', rt: `Who depends on them (${factSaid(CF)})`, rtFig: CF?.state === 'known' ? { key: 'cve.consumers', total: CF.total } : undefined,
    left: S.concat(unk.slice(0, 3)).map((it): FocusNode => { const v = vState(it); return { label: v.unknown ? it.service : `${it.service} ${revOf(it)}`, ent: 'svc:' + it.service, sub: v.unknown ? `${owner(it)} · never safe` : v.vex ? `VEX not affected · ${owner(it)}` : `${where(it)} · ${owner(it)}`, grp: v.group, tone: v.tone, muted: v.vex, href: vHref({ focus: 'svc:' + it.service }), mark: true,
      edge: v.unknown ? { label: `Unknown: ${reasonWords(it.reason)}`, style: 'dot' } : v.vex ? { label: `${pkgOf(it)}, not affected`, style: 'dash' } : { label: `carries ${pkgOf(it)}`, tone: v.tone } }; }),
    right: cons.map((x): FocusNode => ({ label: x.name, sub: x.via ? `${x.owner || 'no owner'} · calls ${x.via}` : x.owner || 'no owner', tone: 'warn', ent: 'svc:' + x.name, href: '#/services/' + encodeURIComponent(x.name), edge: { label: x.via ? `calls ${x.via}` : 'depends on it', tone: 'warn' } })),
  });
  // the ring: the same revisions and consumers as the focus diagram, which draws them below 760 px
  const ring = $derived(S.concat(perService(unk).slice(0, 3)).map((it): RingHit => { const v = vState(it); return { svc: it.service, rev: revOf(it), st: v.ring, where: v.where, ver: pkgOf(it), on: whereOf(it), owner: owner(it), exc: it.coveredBy === 'exception', why: reasonWords(it.reason) }; }));
  // the bar draws Unknown at most 3 wide; every title and label says the answer's own count
  const bar = $derived(vulnBar(c));
  const segs = $derived(bar.segs);
  const segMax = $derived(bar.max);
  // R15-fields: the gate into production renders the verdicts the server serves on each running revision (pkg/delivery
  // VulnerabilityVerdict, the promotion gate's own rule) and its production flag; the Code view shows that Stage's declaration
  const strip = $derived(gateStrip(F.running));
  const GE = $derived(strip.env);
  const vg = $derived(strip.rows);
  const G0 = $derived(GE ? (gates ?? []).find((g) => g.into === GE.environment) : undefined);
  const cmd = $derived(`pacto fleet affected ${id} -o yaml`);
  const readSpec = $derived(promptOf({ kind: 'advisory', name: id, goal: `Find every revision that carries ${id}, where it runs, its owner and its consumers`, payoff: 'the advisory is answered in minutes, with Unknown named instead of hidden', ev: [line, adv ? `as of ${adv.asOf}, ${adv.completeness}` : ''], codes: ['VulnerabilityUnknown', 'ScanTooOld'], cmd, mcp: `pacto_fleet_affected {query: "${id}"}`, scope: 'read-only', steps: ['Call pacto_fleet_affected; read asOf and completeness first.', 'Group the revisions by where they run; name each owner and the consumers that call them.', 'List VEX "not affected" separately and call a revision with no SBOM Unknown, never safe.'] }));
  const notifySpec = $derived(promptOf({ kind: 'advisory', name: id, goal: `Tell the owners of the ${factSaid(c.aff)} it affects about ${id}`, payoff: 'each owner knows what to upgrade, where it runs and who depends on it', ev: [line, ...(c.owners.state === 'known' ? c.owners.rows.map((o) => `owner ${o}`) : [`owners ${factSaid(c.owners)}: read them with pacto_fleet_affected`])], codes: [], cmd, mcp: `pacto_fleet_affected {query: "${id}"}`, scope: 'read-only', steps: ['Read the affected list with pacto_fleet_affected.', `Write each owner once with their revisions, where they run, the fixed version${fix ? ` (${pkg} ${fix})` : ''} and their consumers, through your own channel.`, 'Skip revisions a VEX statement marks not affected; ask the owner of an Unknown revision for an SBOM.'] }));
  const planSpec = (it?: AffectedItem) => promptOf({ kind: 'service', name: it ? it.service : id, goal: it ? `Plan the upgrade of ${pkgOf(it)} in ${it.service}` : `Plan the upgrade of every service affected by ${id}`, payoff: `the fixed revision reaches production through the same gates${fix ? `; ${pkg} ${fix} closes ${id}` : ''}`, ev: [it ? `${it.service} ${revOf(it)} carries ${pkgOf(it)}` : line], codes: ['VulnerabilityBlocksPromotion'], cmd: it ? `pacto block plan service/${it.service}` : cmd, mcp: 'pacto_block_plan', steps: [`The owner bumps ${pkg}${fix ? ` to ${fix}` : ''} and rebuilds; then you plan the contract bump with pacto_block_plan.`, 'Show the plan and its impact; a person publishes it. The production gate then passes on its own.'] });
  const vexSpec = $derived(promptOf({ kind: 'vex-statement', name: id, goal: `Write a VEX statement for ${id} on a revision its owner says is not affected`, payoff: 'the affected list, the service page and the gate stop flagging a revision that does not run the vulnerable code', ev: [`${id} in ${pkg}`, "the owner's reason, in their words"], codes: [], cmd: 'pacto ci scan', mcp: 'pacto_fleet_affected', steps: ["Write the OpenVEX document in the contract directory's vex/ folder: the package, status not_affected and one justification.", "Quote the owner's reason; never invent one.", 'pacto ci scan attaches it to the image signed; only a trusted publisher counts, and the newest statement wins.'] }));
  const excFor = $derived(A.find((it) => !it.coveredBy) ?? A[0]);
  const excCmd = $derived(`pacto block plan service/${excFor?.service ?? '<service>'} --accept-vulnerability ${id} --until <date> --reason '<reason>'`);
  const excSpec = $derived(promptOf({ kind: 'vulnerability-exception', name: id, goal: `Prepare an exception that lets ${excFor?.service ?? 'a service'} pass the production gate despite ${id}`, payoff: 'a deliberate, time-boxed decision instead of a disabled gate', ev: [`${id} blocks ${excFor?.service ?? 'the service'} at the gate (VulnerabilityBlocksPromotion)`, "the owner's mitigation and the date it expires, at most 30 days ahead"], codes: ['VulnerabilityBlocksPromotion'], cmd: excCmd, mcp: 'pacto_block_plan {accept_vulnerability: {id, until, reason}}', person: true, personAct: `accept ${id}`, steps: ['Draft the exception with pacto_block_plan accept_vulnerability: the advisory, a reason and an expiry.', 'Do not sign it: only a person who owns the service signs the exception.', 'Hand the draft to that person.'] }));
  const vexDoc = (it: AffectedItem) => JSON.stringify({ '@context': 'https://openvex.dev/ns/v0.2.0', statements: [{ vulnerability: { name: id }, products: [{ '@id': it.packages?.[0]?.purl || '<package purl>' }], status: 'not_affected', justification: 'vulnerable_code_not_in_execute_path', impact_statement: '<the owner\'s reason>' }] }, null, 2);
  const fit = $derived(/^(svc|edge):/.test(f) ? L.find((it) => it.service === f.slice(f.indexOf(':') + 1)) : undefined);
  const dep = $derived.by(() => { if (!f.startsWith('dep:')) return null; const [cn, via] = f.slice(4).split('>'); const c0 = F.consumers.rows.find((x) => x.name === cn && x.via === via); const h = L.find((it) => it.service === via); return c0 && h ? { c: c0, h } : null; });
  // the Code view: the same answer pacto fleet affected prints (JSON is YAML), read-only, beside what
  // each action writes: the VEX statement, the exception's plan and the gate the Stages declare
  const code = $derived(adv ? { title: id, ref: 'read-only fleet answer', cmd, mcp: 'pacto_fleet_affected', files: [
    { name: 'affected.yaml', kind: 'pacto fleet affected, read-only', text: JSON.stringify(adv, null, 2) },
    ...(A[0] ? [{ name: `vex/${id.toLowerCase()}.openvex.json`, kind: "OpenVEX document (the contract directory's vex/ folder; the next publish attaches it signed)", text: vexDoc(A[0]) }] : []),
    { name: 'exception.yaml', kind: 'service block plan with acceptVulnerability (an exception; a person who owns the service signs it)', text: `# the block plan body (POST /api/block/plan, pacto_block_plan); a person who owns the service signs it\n# ${excCmd}\nkind: service\nname: ${excFor?.service ?? '<service>'}\nacceptVulnerability:\n  id: ${id}\n  until: <date, at most 30 days ahead>\n  reason: <the owner's mitigation>` },
    ...(G0 ? [{ name: 'gate.yaml', kind: `Stage gate (the way into ${G0.into})`, text: `# the Stages into ${G0.into}: ${G0.rule}\nspec:\n  gates:\n    vulnerabilities:\n      minSeverity: ${G0.th.severity ?? "<the installation's>"}\n      maxScanAge: ${G0.th.maxScanAge ?? "<the installation's>"}` }] : []),
  ] } : null);
  // V36 (RC22): Notify gives each owner a message to send through their own channel, copied in one click
  const notifyText = (o: string) => `${id} affects ${ownerRevisions(F, o)}${fix ? `. ${pkg} ${fix} fixes it` : ''}. ${location.origin}${location.pathname}${vHref()}`;
  // R7-36: the exception drawer is titled by what it opens on (pick), never "Add an exception" over a Withdraw
  const excMode = $derived((p.get('exc') || '').split(':')[0]);
  const excTitle = $derived(excMode === 'withdraw' ? `Withdraw the exception for ${id}` : excMode === 'update' ? `Change the expiry of the exception for ${id}` : `Add an exception for ${id}`);
</script>

{#snippet closeFoot()}<a class="btn" href={vHref()}>Close</a>{/snippet}
<!-- R9-21: one Ask an agent per screen (kit/agentEntry), so the plan drawer's covers every row, in its foot, never the first row only -->
{#snippet planFoot()}<AgentPrompt spec={planSpec()} /><a class="btn" href={vHref()}>Close</a>{/snippet}
<Crumb parts={[['Security', VLENS], [id]]} />
{#if !adv}
  <PageHeader title={id} /><LoadError f={{ kind: 'failed', text: `Pacto could not read who ${id} affects: the vulnerability read did not answer, so every revision is unknown, never safe.`, act: 'Try again' }} retry={() => location.reload()} /><p class="more"><a href={VLENS}>Show the Security lens</a></p>
{:else if !found(adv)}
  <!-- R12-12 (RC60): an advisory no signed SBOM carries is the one not-found state, never the raw word notFound -->
  <PageHeader title={id} asOf={adv.asOf} /><Empty title="No signed SBOM carries {id}" why={adv.summary.unknown ? `Either no image carries it, or the images that might are Unknown (${plural(adv.summary.unknown, 'revision')} with no SBOM or no fresh scan).` : 'Pacto reads no image that carries it.'} act={{ label: 'Show the Security lens', href: VLENS }} data-notfound="vulnerability"><a href="#/sources">Check the data sources</a></Empty>
{:else}
  <PageHeader title={id} asOf={adv.asOf} code={code || null} ask={readSpec}>{#snippet status()}<span class="sev-b sev-{sev}">{sev}</span>{/snippet}{#snippet sub()}{pkg}{fix ? ` · fixed in ${fix}` : ''} · {adv.completeness === 'complete' ? 'complete' : 'partial: a revision Pacto could not read may be affected'}{/snippet}</PageHeader>
  <!-- the model and its actions: What to do stands in the rail beside the model (TodoRail), with the to-dos this advisory
       raises (a failing security check on a service that carries it) -->
  <TodoRail of={{ name: id, keep: (x) => /:security$/.test(x.key) && A.some((it) => it.service === x.svc) }}>{#snippet acts()}
  <section aria-labelledby="v-act"><h3 class="h4" id="v-act">What to do</h3>
    <div class="actions vacts"><button type="button" class="btn primary" onclick={() => (location.hash = vHref({ do: 'notify' }))}>Notify <FactFig f={c.owners} /></button><AgentPrompt spec={notifySpec} /><a class="btn" href={vHref({ do: 'plan' })}>Plan the upgrade</a><AgentPrompt spec={planSpec()} /><a class="btn" href={vHref({ do: 'vex' })}>{SECW.vexDl}</a><AgentPrompt spec={vexSpec} /><a class="btn" href={vHref({ do: 'exception' })}>Add an exception</a><AgentPrompt spec={excSpec} /></div><p class="more">An exception needs a person who owns the service; an agent prepares it.</p>
  </section>
  {/snippet}{#snippet drawing()}
  {#snippet drawn(cons: Cons)}<VRing {id} {line} {pkg} {fix} {sev} sevTone={sevTone} hits={ring} {cons} href={(focus) => vHref({ focus })} /><div class="vfocus-w"><Focus spec={specOf(cons)} /></div>{/snippet}
  <Fig question="Who does {id} affect, where does it run, and who depends on it?" answer="{line}. Select a box, a dot or a line for details." key={false}>
    <FactList k="cve.consumers" at={{ object: id }} per={12} page="vcp" label="who depends on the revisions that carry {id}">{#snippet list(rows)}{@render drawn(consOf(rows))}{/snippet}{#snippet none()}{@render drawn([])}{/snippet}</FactList>
  </Fig>
  <!-- the counts stand under the figure, so the isometric drawing (which hides the 2D body) keeps them on screen -->
  <div class="vc-strip"><span class="vl-bar" role="img" aria-label={line}>{#each segs.filter((s) => s.n) as s (s.cls)}<i class="vl-s {s.cls}" style="inline-size:calc({((s.w / segMax) * 100).toFixed(2)}% - 2px)" title="{s.t}: {s.n}"></i>{/each}</span><!-- R17-01 (rule 7, cve.affected=sum): the legend's buckets are the served parts of the services it affects, every one
       drawn (in production, running elsewhere, not running), so they add up to "3 services affected"; with no environment
       read, the running ones are one bucket whose environment is unknown --><Legend cls="vl-key" items={[...(c.prod.state === 'known' || c.prod.state === 'loading' ? [['prod', c.prod, 'in production'], ['stg', c.elsewhere, 'running elsewhere']] as [string, Fact, string][] : [['stg', c.run, 'running, environment unknown']] as [string, Fact, string][]), ['none', c.none, 'not running'], ['vex', c.vex, 'not affected (VEX)'], ['unk', c.unk, 'Unknown']] as [string, Fact, string][]} key={(x) => x[0]}>{#snippet sample(x)}<i class="vl-s vl-{x[0]}"></i>{/snippet}{#snippet label(x)}<FactFig f={x[1]} bare /> {x[2]}{/snippet}</Legend><span class="vl-n"><b {...figAttrs('cve.consumers', id)} data-fig-value={CF?.state === 'known' ? CF.total : undefined}><FactFig f={CF} bare /></b> consumers{#if adv?.summary.missingSbom} · <b {...figAttrs('cve.missingSbom', id)} data-fig-value={MS?.state === 'known' ? MS.total : undefined}><FactFig f={MS} /></b> it cannot judge for want of an SBOM{/if}</span></div>
  {/snippet}</TodoRail>
  <section class="sec" aria-labelledby="v-rows"><h2 class="h4" id="v-rows">Revisions that carry it <span class="more" data-vheading>{vulnHeading(F)}</span></h2>
    <!-- the grouping (#639): where each revision runs, then VEX, then what Pacto could not read, never safe -->
    {#each vgroups as g (g.label)}<h3 class="vgrp">{g.label} <span class="more">{g.said}</span></h3><ul class="rows">{#each g.items as it (it.service)}{@const vs = vState(it)}{#if vs.unknown}<li><span class="t1"><a href={svcHref(it)}>{it.service}</a></span><span class="r"><Sw status="unknown" word="Unknown, never safe" /></span><span class="s">{reasonWords(it.reason)} · runs in {where(it)} · owner {owner(it)}</span></li>{:else}<li><span class="t1"><a href={svcHref(it)}>{it.service}</a> {revOf(it)}</span><span class="r"><Sw status={vs.sw} word={vs.word} /></span><span class="s">{pkgOf(it)} · runs in {where(it)} · owner {owner(it)} · {plural(it.consumers.total, 'consumer')}{it.exception ? ` · ${SECW.covered}, ${SECW.expires} ${it.exception.until}` : it.coveredBy === 'exception' ? ` · ${SECW.covered}` : ''}</span></li>{/if}{/each}</ul>{/each}
  </section>
  {#if GE}<section class="sec" aria-labelledby="v-gate"><h2 class="h4" id="v-gate">At the gate into {GE.environment} <span class="more">{sevWords({ severity: GE.minSeverity })} or above, scans no older than {scanAgeWords({ maxScanAge: GE.maxScanAge })}</span></h2>
    <ul class="vg-strip">{#each vg as r (r.it.service)}{@const mk = [toneOf('verdict.result', r.g.result), wordOf('vulnGate.verdict', r.g.result)]}<li class="vg-b vg-{r.g.result.toLowerCase()}" data-code={r.g.code || undefined}><a href={svcHref(r.it)}><span class="vg-h"><span class="g g-{mk[0]}" aria-hidden="true">{glyphOf(mk[0])}</span><b title={r.it.service}>{r.it.service}</b><span>{revOf(r.it)}</span></span><span class="vg-v">{mk[1]}: {r.g.message}</span></a></li>{/each}</ul>
    <p class="more"><a href="#/delivery">Where the gate sits</a> · <a href="#/settings?open=security">Thresholds per environment</a></p></section>{/if}
  {#if adv.gatesUnread}<p class="more" data-gates-unread>{adv.gatesUnread}</p>{/if}
  {#if aud}<AuditSection {...aud} ref="vulnerability/{id}" />{/if}
  <Tv><Table cols={[{ l: 'Service', w: '22%', v: (it) => it.service }, { l: 'Revision', w: '12%', v: (it) => revOf(it) }, { l: 'State', w: '16%', v: (it) => vState(it).word }, { l: 'Where', w: '22%', v: (it) => where(it) }, { l: 'Package', w: '12%', v: (it) => pkgOf(it) || 'Unknown' }, { l: 'Owner', w: '16%', v: (it) => owner(it) }]} rows={L.map((it) => ({ ...it, _muted: vState(it).vex }))} label="Affected revisions" page={+(p.get('page') || 1)} /><FactList k="cve.consumers" at={{ object: id }} per={50} page="cpage" label="Consumers">{#snippet list(rows)}<Table cols={[{ l: 'Consumer', w: '40%', v: (x) => x.name }, { l: 'Owner', w: '30%', v: (x) => x.owner || 'no owner' }, { l: 'Calls', w: '30%', v: (x) => x.via }]} rows={consOf(rows)} label="Consumers" per={50} />{/snippet}</FactList>{#if F.more}<p class="more">More revisions past this page: Ask an agent, at the top of the page, lists them all.</p>{/if}</Tv>
  <Cli s={cmd} mcp="pacto_fleet_affected" />
  {#if f === 'pkg'}<Drawer title={pkg} closeHref={vHref()} foot={closeFoot}><dl class="kvg"><dt>advisory</dt><dd>{id} · <Sw status={sevTone} word={sev} /></dd>{#if purl}<dt>package</dt><dd><Copyable full={purl} /></dd>{/if}{#if fix}<dt>fixed in</dt><dd>{fix}</dd>{/if}<dt>matched</dt><dd>{line}</dd></dl></Drawer>
  {:else if dep}<Drawer title="{dep.c.name} calls {dep.h.service}" closeHref={vHref()}>{#snippet foot()}<a class="btn" href={'#/services/' + encodeURIComponent(dep.c.name)}>Open {dep.c.name}</a><a class="btn" href={vHref()}>Close</a>{/snippet}<p>{dep.c.name} calls {dep.h.service} {revOf(dep.h)}, which carries {pkgOf(dep.h)}. If {dep.h.service} stops, {dep.c.name} loses that dependency.</p><dl class="kvg"><dt>consumer owner</dt><dd>{dep.c.owner || 'no owner'}</dd><dt>provider owner</dt><dd>{owner(dep.h)}</dd><dt>where</dt><dd>{where(dep.h)}</dd></dl></Drawer>
  {:else if fit}<Drawer title="{fit.service} {vState(fit).unknown ? '' : revOf(fit)}" closeHref={vHref()}>{#snippet foot()}{#if vState(fit).open}<a class="btn primary" href={vHref({ do: 'plan' })}>Plan the upgrade</a>{/if}<a class="btn" href={svcHref(fit)}>Open {fit.service}</a><a class="btn" href={vHref()}>Close</a>{/snippet}
    <dl class="kvg"><dt>state</dt><dd>{human(fit.status)}{fit.reason ? ` (${reasonWords(fit.reason)})` : ''}</dd><dt>revision</dt><dd>{revOf(fit)}</dd>{#if fit.revision.digest}<dt>digest</dt><dd><Copyable full={fit.revision.digest} shown={short(fit.revision.digest)} /></dd>{/if}<dt>RunsIn</dt><dd>{(fit.runsIn ?? []).map((r) => `${r.environment || '?'} on ${r.cluster || r.target}`).join(', ') || 'published, not deployed'}{fit.runsInTotal > (fit.runsIn ?? []).length ? ` and ${plural(fit.runsInTotal - (fit.runsIn ?? []).length, 'more target')}` : ''}</dd><dt>owner</dt><dd>{owner(fit)}</dd>{#if pkgOf(fit)}<dt>package</dt><dd>{pkgOf(fit)}{fit.fixedIn ? `, fixed in ${fit.fixedIn}` : ''}</dd>{/if}{#if fit.vex}<dt>VEX</dt><dd>{human(fit.vex.status)}{fit.vex.justification ? `: ${human(fit.vex.justification)}` : ''}</dd>{/if}{#if fit.exception}<dt>exception</dt><dd data-fitexc>{SECW.expires} {fit.exception.until}, signed by {fit.exception.signer}{fit.exception.reason ? ` · ${fit.exception.reason}` : ''} · <a href={vHref({ do: 'exception', exc: 'update:' + fit.service })}>Change expiry</a> · <a href={vHref({ do: 'exception', exc: 'withdraw:' + fit.service })}>Withdraw</a></dd>{:else if fit.coveredBy === 'exception'}<dt>exception</dt><dd>{SECW.covered} · <a href={vHref({ do: 'exception' })}>Open the exceptions</a></dd>{/if}{#if fit.lastScan}<dt>last scan</dt><dd>{localStamp(fit.lastScan)}{scanAge(fit.lastScan, promptCtx.asOf) ? `, ${scanAge(fit.lastScan, promptCtx.asOf)}` : ''}{fit.scanner ? ` by ${fit.scanner}` : ''}</dd>{/if}<dt>consumers</dt><dd>{(fit.consumers.items ?? []).map((x) => x.service.replace(/^service:/, '')).join(', ') || 'none'}{fit.consumers.total > (fit.consumers.items ?? []).length ? ` and ${plural(fit.consumers.total - (fit.consumers.items ?? []).length, 'more consumer')}` : ''}</dd></dl></Drawer>
  {:else if d === 'plan'}<Drawer title="Plan the {pkg} upgrade" closeHref={vHref()} foot={planFoot}><p class="more">{fix ? `${pkg} ${fix} fixes ${id}. ` : ''}The owner bumps the package and rebuilds; then a contract bump goes through the same gates.</p><ul class="vplan">{#each A as it (it.service)}<li><p><a href={svcHref(it)}>{it.service}</a> {revOf(it)} <span class="tag">contract bump</span></p><div class="actions"><Act action={{ owner: it.owner, verb: 'request', what: `a change to ${it.service}` }} class="btn sm primary" href={builderHref({ svc: it.service, upgrade: fix ? `${pkg}@${fix}` : pkg, cve: id })} data-vplan-open={it.service}>Change {it.service}</Act></div></li>{/each}</ul><Cli s="pacto block plan service/<name>" mcp="pacto_block_plan" /></Drawer>
  {:else if d === 'vex'}<Drawer title="{SECW.vexDl} for {id}" closeHref={vHref()}>{#snippet foot()}<AgentPrompt spec={vexSpec} /><a class="btn" href={vHref()}>Close</a>{/snippet}<p class="more">A VEX statement says whether a revision is affected, and why. Pacto does not record it here: you download the OpenVEX document, commit it in the contract directory's <span class="mono">vex/</span> folder and the next CI scan attaches it to the image signed. Nothing changes until that scan runs; then the affected list shows a not affected revision muted.</p><VexForm {id} items={hits} /><Cli s="pacto ci scan" mcp="pacto_fleet_affected" /></Drawer>
  {:else if d === 'exception'}<Drawer title={excTitle} closeHref={vHref()}>{#snippet foot()}<AgentPrompt spec={excSpec} /><a class="btn" href={vHref()}>Close</a>{/snippet}<p class="callout info">An exception lets the revisions of one service that its review names pass the production gate despite a confirmed vulnerability, until it expires, at most 30 days ahead. Only a person who owns the service signs it; an agent writes a draft. The newest record wins: a new expiry replaces the exception and a withdrawal ends it.</p><!-- R17-08 (RC64): every affected revision, never one per service, so Exceptions in force names each revision the record covers, as its Result did --><ExceptionForm {id} items={exceptable(F.hits)} asOf={adv.asOf} pick={p.get('exc') || ''} /></Drawer>
  {:else if d === 'notify'}<Drawer title="Notify the owners about {id}" closeHref={vHref()}>{#snippet foot()}<AgentPrompt spec={notifySpec} /><a class="btn" href={vHref()}>Close</a>{/snippet}<p class="more">Pacto sends no message itself: each owner below gets their revisions, where they run and their consumers through your own channel.</p><ul class="rows">{#if c.owners.state !== 'known'}<li data-notify-owners-unknown><span class="t1">{c.owners.state === 'loading' ? 'Reading who owns the affected services…' : 'Pacto cannot tell who owns the affected services, so it lists nobody to notify yet.'}</span></li>{:else}{#each c.owners.rows.map(rowText) as o (o)}{@const msg = notifyText(o)}<li><span class="t1">{o}</span><span class="s">{ownerRevisions(F, o)}</span><span class="r"><button type="button" class="btn sm" data-notify-copy={o} onclick={() => copyText(msg, `Message for ${o} copied`)}>Copy the message</button></span></li>{:else}<li><span class="t1">{EMPTY_LINE.owners}</span></li>{/each}{/if}</ul></Drawer>{/if}
{/if}
