<script lang="ts">
  import { samePage } from '../router.ts';
  import { modal } from './modal.ts';
  import { fact } from '../data/facts.registry.ts';
  import { callerOfRow } from '../data/factRows.ts';
  // changeFlow() (#600 M16 phase 5): every change ends the same way. Edit, then Review and publish (the drawer: the change in
  // plain sentences, each with Remove from draft, what it changes in real counts, Before you publish, Who publishes and the
  // change folded as YAML), then the result, which names the published revision, says Changing until the store serves it
  // and links to its Audit log event and to the object's home. One verb per outcome (data/changeFlow.ts verbOf); a write
  // that waits for a second signature is never said Published. drawer: the review opens as a side panel over the page
  // (Build's unsaved changes); without it the review takes the place of the form (a dialog). Closing the panel is Keep editing.
  // commit: a change Pacto never publishes (an adoption's annotations): the review shows what a person commits in Git, open,
  // says so instead of Who publishes, and offers no publish.
  import { resultMark, isBlocked } from '../data/flows/states.ts';
  import { wordOf, toneOf, glyphOf } from '../data/states.ts';
  import { impactSaid, EMPTY } from '../data/flows/words.ts';
  import Empty from './Empty.svelte';
  import type { Snippet } from 'svelte';
  import { andList, plural, offWhy } from './kit.ts';
  import { objectAuditHref } from '../data/ax/events.ts';
  import type { Finding, Step } from './readiness.ts';
  import Act from './Act.svelte';
  import { lineDiff } from './lineDiff.ts';
  import { press as pressTry, pristine, isPending } from './validation.ts';
  import { isChanging, type createBlockFlow, type Hold } from '../data/blockFlow.svelte.ts';
  import { resultOf, verbOf, whoPublishes, publishLabel, planFiles, VIEW_ONLY_WHY, verdictOf, flowSteps } from '../data/changeFlow.ts';
  import { draftChanges, draftObjects } from '../data/draftStore.ts';
  import { refusalLine } from '../data/refusal.ts';
  import { envParts } from '../data/prereq.ts';
  import { actor } from '../../lib/session.svelte.ts';
  import { isViewOnly, may, objRef, when, writeDoor } from '../data/flows/perm.ts';
  import { proposeVerb, proposedSaid } from './propose.ts';
  import { attention } from '../data/attention.svelte.ts';
  import { draftHref } from '../data/flows/reads.ts';
  // the flow ChangeFlow renders: a block flow (data/blockFlow.svelte.ts) or a declaration (data/flows/declareFlow.svelte.ts), the
  // same plan-then-publish lifecycle. whoSays: the flow's own Who publishes when its write is no publish of the person's
  // (a declaration's draft); note: what the write said beside its result (a superseded draft withdrawn)
  type Flow = Pick<ReturnType<typeof createBlockFlow>, 'plans' | 'busy' | 'errs' | 'ready' | 'published' | 'unconfirmed' | 'proposeTo' | 'proposed' | 'joined' | 'reset' | 'preview' | 'publish'> & { hold?: Hold | null; owner?: string; given?: string; claims?: boolean; whoSays?: string; note?: string; verb?: string; off?: string };
  // of: the planned change a sentence describes (R7-21, RC64): a wizard's one change is said in several sentences, one per
  // field it collected; Review's heading names the step, never a count of what it lists (one figure, one place)
  // pendingLi: the host's <li> for one value not given yet (its words and its Select), else the refusal's message
  type Judged = { code?: string; path?: string; message?: string; of?: string };
  export type Sentence = { text: string; remove?: () => void; of?: string };
  // next: the label of the button that opens the review (a two-screen flow reads Next); what: the noun after the verb on the
  // publish button (Request database)
  // bases: the published file each planned block starts from, by name: Show the change reads as a diff against it, with
  // the whole file one click away (cold test 2, C3)
  // ver: the version the publish makes, which the publish button names (cold test 13 M3)
  // version: what the publish makes against what runs, one fact a line (cold test 17 C4: never one dense paragraph)
  // version: one line on why the version moves (the service builder's); from: a second thing to publish, chosen inside the
  // same review (the service builder's running preview: exactly what it runs), so there is one ship action
  // same: whether the preview runs what is planned now; removes: the temporary environment publishing it removes
  export type From = { label: string; note: string; ready: boolean; publish: () => unknown; same?: boolean; removes?: string };
  // done: what the change became once it reads back (Published only), when the object's own words say it better than
  // 'X is published' (an exception accepted until a date): never shown before the read-back confirms it (R4-01, RC03)
  // after: the next step once it is published (attention.svelte.ts nextOf), named and linked in the result; acts when it asks
  // an operation of its reader where it lands (nextOf's Approve or Place), else it is a page to read (data-next-role)
  // checks: what would be flagged after publishing, said before it (cold test 3, C9): a plain sentence and one fix each,
  // each a warning: what stops the publish is the plan's refusal alone (flow.errs), never a finding the page makes
  // next: a step that only happens after publishing, listed under Next step and never lowering the verdict (readiness.ts)
  export type Check = Finding;
  // then: the steps after publishing the host names (data/served Step: a next step, never a finding; it never lowers the verdict)
  // gateways: the shared gateways the change routes through, each with its owner: Who publishes says why their team need not sign
  // approve (R17-12, RC101): the review signs an approval (a member cluster's), its button that verb ('Approve and sign'):
  // Publish then asks person.may to decide the object, so a signature takes the same review and fresh sign-in as a publish
  type Props = { flow: Flow; kind: string; name: string; home: string; sentences: Sentence[]; edit: Snippet; approve?: string; request?: boolean; drawer?: boolean; commit?: string; next?: string; what?: string; version?: string; ver?: string; from?: From | null; bases?: Record<string, string>; checks?: Check[]; then?: Step[]; blocked?: string; pending?: readonly Judged[]; pendingLi?: Snippet<[Judged]>; tried?: ReadonlySet<string>; notes?: string[]; after?: { text: string; href: string; act: string; acts?: boolean } | null; steps?: boolean; gateways?: { name: string; owner: string }[]; done?: string; keep?: string; holds?: string; owner?: string; said?: number };
  let { flow, kind, name, home, sentences, edit, approve = '', request = false, drawer = false, commit = '', next = '', what = '', version = '', ver = '', from = null, bases = {}, checks = [], then = [], blocked = '', pending = [], tried = $bindable(new Set()), notes = [], after = null, gateways = [], steps = true, done = '', keep = '', holds = '', owner = '', said = 0, pendingLi }: Props = $props();
  // R10 R9-05 (RC02): the team that owns what the change edits (the kind's owner when the page names none): a view-only
  // person reads who can publish it and the ask (kit/Act, WhoCan) beside the disabled Review, never only 'ask them'
  // the host's owner, else the team the flow's planned changes name, else the kind's owner
  // R13-01 (RC85): a host that names no owner asks of the object itself (its ObjRef: kind and name), whose owner the server
  // reads, so Publish, Who publishes and the header read one answer (never the team the plan names, which is the NEW owner
  // of a Change owner, nor '' until a page read it)
  const ref = $derived(objRef(kind === 'external system' ? 'external' : kind, name));
  // RC84: the services that call what the change edits, named in What changes even when none of them needs a change: the
  // object's one served caller list (pkg/facts service.callers, external.callers), never a list its host assembles
  const CF = $derived(kind === 'external system' ? fact('external.callers', { object: name }) : kind === 'service' || kind === 'canvas' ? fact('service.callers', { object: name }) : null);
  // a kind no caller list serves has none; a list still read or that Pacto cannot tell is its state, never no caller
  const callers = $derived(CF?.state === 'known' ? CF.rows.map((r) => callerOfRow(r).name) : CF ? CF.state : []);
  // RC02: Publish is the one action component's, asked of the one permission selector: a change sent to the owning team
  // (a proposal, a draft a person accepts) is a request of them; any other publishes what its owner owns (own: a host that
  // names no owner still asks of the team its changes name, never of nobody, which person.may refuses as noowner)
  // a declaration of an object nobody owns yet (flow.claims) asks to own it: the one rule lets a person claim it, never an agent
  // host: the owner this Review and publish is given, or the one its flow was made with (createBlockFlow's owner: a removal
  // menu's), never the team the plan names; the owner class detector holds every caller to one of the two
  const host = $derived(owner || flow.given || '');
  const pubVerb = $derived(approve ? ('decide' as const) : !host && flow.claims ? ('own' as const) : flow.proposeTo || flow.verb ? ('request' as const) : ('publish' as const));
  const publishWant = $derived(host ? { owner: host, verb: pubVerb, what: name } : { ref, verb: pubVerb, what: name });
  // R9-05, R13-01 (RC02): Who publishes reads the publish's own permission answer, so it never says "You" beside a disabled
  // Publish: a refusal names who publishes, and a permission still read says so once
  const pm = $derived(may(publishWant));
  // who publishes, when it is not the person: a refusal's team, or (RC85) what Pacto still reads, never a refusal meanwhile
  const pubWho = $derived(when(pm, { loading: (l) => l.why, allowed: '', refused: (r) => (r.who ? `Team ${r.who}: you cannot publish it yourself.` : r.why) }));
  const notMine = $derived(pubWho !== '');
  // holds: who the changed object holds when the plan names no service it reaches (a gate: every Stage on its ladders),
  // said in What changes in place of 'No other service is affected' (R6-12: the gate's scope reaches the review)
  // keep: where Keep editing goes when the form is a page step of its own (a wizard's Choices), so the review has one way back
  const plans = $derived(flow.plans.map((p) => p.plan).filter((p) => !!p));
  const destroys = $derived(plans.flatMap((p) => p!.destroys ?? []));
  // R17-27 (RC96): a change that deletes draws the one destructive style on its publish, never the green of a publish
  const deletes = $derived(flow.plans.some((p) => (p.c as { action?: string }).action === 'delete'));
  // the plan's notes a person reads as lines; one the server marks a warning is a finding of the verdict instead, listed once
  const planNotes = $derived([...new Set(plans.flatMap((p) => (p.notes ?? []).filter((x) => !x.warning).map((x) => x.message)).filter(Boolean))]);
  // the one verdict (readiness.ts): the worst finding sets it, each finding once, a next step listed apart
  // R13-14 (RC64): the one verdict (data/changeFlow verdictOf) over the served findings, every plan note the server marks a
  // warning (R15-fields: its flag, never its words) and the viewer's outcome (a change sent to the owning team is ready to send for review)
  // a stop is only ever the plan's refusal (flow.errs): no finding the page makes can stop the publish (R15-fields)
  const ready = $derived(verdictOf({ findings: checks, planNotes: plans.flatMap((p) => p.notes ?? []), next: then, sends: !!flow.proposeTo || !!flow.verb, refused: flow.errs.length > 0 || flow.hold?.hold === 'moved' }));
  // minor 6 (cold test 11): every review has the same sections, Next step included: the steps the checks name, else the
  // next step once it is published (after), else that Pacto names none
  // root review 18, item 12: what follows the change once it is sent is the plan's own (BlockPlan after, decided by the
  // permission check the publish runs): its review by the team it goes to as a draft (R6-01, RC02), or by a person who may
  // sign, a service's new version delivered next (W16 RC50), or nothing more. One plan of a set that waits makes the set wait.
  const served = $derived(plans.map((p) => p.after).find((a) => a?.code === 'review') ?? plans[0]?.after ?? null);
  const waits = $derived(served?.code === 'review' ? { code: served.code, text: served.text } : null);
  const delivered = $derived(served?.code === 'deliver' && served.service ? { code: served.code, text: served.text, href: `#/services/${encodeURIComponent(served.service)}`, act: `Open ${served.service}`, service: served.service, version: served.version ?? '' } : null);
  const nextSteps = $derived<Step[]>(ready.next.length ? ready.next : waits ? [waits] : after ? [{ code: 'after', text: after.text, href: after.href, act: after.act }] : delivered ? [delivered] : served ? [{ code: served.code, text: served.text }] : []);
  const stops = $derived(isBlocked(ready));
  let useFrom = $state(false);
  // two identical options are no choice (cold test 6, M11): the change as planned now publishes, and the preview keeps
  // running until it is discarded
  $effect(() => { if (!from || from.same === true) useFrom = false; });
  // the drawer is drawn on the page itself, so no box around the form (a sticky bar, a card) clips it under the top bar
  const toBody = (el: HTMLElement) => { document.body.append(el); return { destroy: () => el.remove() }; };
  // the result never links to the page the person is on
  const away = (h: string) => !samePage(h);
  // an empty flow's review says there is nothing to publish, and names what it reviews (what): two flows on one view (a
  // producer's install and its identity binding) never draw two controls of the same name (duplicate-control)
  const nothing = $derived(`Nothing to ${commit ? 'commit' : 'publish'}`);
  // cold test 12 B8: the server's one permission check, read from the plan, so the button says what the server would refuse
  const denied = $derived(plans.find((p) => p.notPublishable)?.notPublishable ?? '');
  // cold test 13 C6: a new version of a service replaces the decision still waiting on an older one: the review says so
  // before Publish, and To decide keeps it listed as replaced, with no Approve (attention.svelte.ts)
  const replaces = $derived(kind === 'service' && !commit ? (attention()?.decide ?? []).filter((x) => x.svc === name && x.ver && !x.newer && x.acts.some(([a]) => /^(approve|accept):/.test(a))) : []);
  // V03 RC02: the one permission result reads here too: a view-only person is never told 'Who publishes: You'
  const person = $derived({ agent: actor().agent, view: isViewOnly(), plan: { needsPerson: plans.flatMap((p) => p.needsPerson ?? []), personKeys: plans.flatMap((p) => p.personKeys ?? []) } });
  // a flow that proposes (cold test 11 B5) ends by sending the change to the owning team, never by publishing it
  const proposal = $derived(flow.proposeTo ? { team: flow.proposeTo, why: '' } : null);
  const verb = $derived(proposal ? proposeVerb(proposal) : approve || flow.verb || verbOf({ request, ...person }));
  const reached = $derived([...new Set(plans.flatMap((p) => (p.impact ?? []).map((a) => a.service)))]);
  // cold test 14 C10: each service the change reaches with how, from the plan's own reason
  const reachedSaid = $derived(reached.map((svc) => { const why = plans.flatMap((p) => p.impact ?? []).find((a) => a.service === svc && a.why)?.why?.replace(/\.$/, ''); return why ? `${svc} (${why})` : svc; }));
  const grade = $derived(plans.find((p) => p.grade)?.grade);
  // R5-03 (RC64): the change folded as YAML is every file the plan publishes, the declarations and each other file (an
  // offering's producers.yaml, where its adapter lives), so Review shows every value the wizard put in the change
  const yaml = $derived(plans.map(planFiles).filter(Boolean).join('\n---\n'));
  // what the plan says it keeps elsewhere or leaves out (a golden path drafted from a portal template holds its contract
  // only), said in What changes so no collected value disappears without a word
  // an edit of a published block names the fields it changes against it (the plan's changed list), whatever page edits it
  const changedKeys = $derived([...new Set(plans.flatMap((p) => p.changed ?? []))]);
  const diff = $derived(plans.some((p) => bases[p.name ?? '']) ? plans.filter((p) => p.declarations).map((p) => { const was = bases[p.name ?? '']; if (!was) return p.declarations; const d = lineDiff(was, p.declarations!) || '  (no change to the file)'; return `${p.name}: what changes against the published file\n${d}`; }).join('\n---\n') : '');
  let whole = $state(false);
  // a Review pressed always answers in the review: its plans, its refusals, or the hold that keeps it from planning yet (a
  // read on its way says Checking, a draft another tab moved says so), never a press into nothing (r6 B4: Review pressed
  // while the postgresql block's consume entries were still read opened no drawer)
  const step = $derived(flow.published.length ? 2 : flow.plans.length || flow.busy || flow.errs.length || flow.hold ? 1 : 0);
  const res = $derived(flow.published[0] ? resultOf(flow.published[0], flow.unconfirmed.includes(flow.published[0].ref)) : null);
  const mk = $derived(resultMark(res ?? { state: 'Not confirmed' }));
  // R5-04 (RC50): the result is projected from the change as it was planned and published, never from the page after it:
  // a page that reads again once the write lands (an exception's next open service) changes name, home and done, so they
  // are fixed at the moment Publish is pressed, the name read from the planned change itself
  let at = $state<{ name: string; home: string; done: string } | null>(null);
  const press = () => { at = { name: (flow.plans[0]?.c as { name?: string } | undefined)?.name || name, home, done }; return useFrom && from ? from.publish() : flow.publish(); };
  $effect(() => { if (!flow.published.length && !flow.busy) at = null; });
  const rName = $derived(at?.name ?? name), rHome = $derived(at?.home ?? home), rDone = $derived(at ? at.done : done);
  // what the host says beside a publish about where it keeps the change: the browser demo has no server, so boot.js keeps
  // the writes in this browser and says so (cold test 3 B1); nothing on a real installation
  const kept = (window as unknown as { __pactoKeepsWrites?: string }).__pactoKeepsWrites || '';
  // said (review-from-plan): the number of changes whose sentences the plan itself says (plan.says). The Review then lists
  // those sentences alone, and until the plan answers it shows the shared planning state, never a sentence of the page's
  const planSaid = $derived<Sentence[]>(said ? plans.flatMap((p) => (p.says ?? []).map((text) => ({ text, of: p.name || name }))) : []);
  const shown = $derived(said ? planSaid : sentences);
  const n = $derived(said && !planSaid.length ? said : draftChanges(shown));
  // R11-07 (RC46): the list is one row per object changed, its field changes under it, so the drawer, its heading, the bar
  // and Send all say n (draftChanges' objects), never 4 rows under a figure of 3
  const objs = $derived(draftObjects(shown));
  const rev = $derived(flowSteps(!!commit)[1]);
  // the pristine rule's press (kit/validation press) is answered where it is pressed: every value not given yet stands here,
  // beside Review (and the host's other actions that press through the same tried set, the builder's Try), as a hint, and
  // a press that holds on it moves it into the alert, whatever the host draws elsewhere (path-graph 25 and 34: the
  // builder's list stood in a panel a selected block hides, so Review and Try held with nothing shown)
  const pp = $derived(pristine(pending.filter(isPending), tried));
  // removing a sentence edits the draft: the plan is read again for what is left
  const drop = (s: Sentence) => { s.remove?.(); flow.reset(); if (n > 1) void flow.preview(); };
</script>

{#snippet review()}
  {#if !drawer}<h3 class="h4">{rev}</h3>{/if}
  {#if said && !planSaid.length && n}<ol class="rows cf-sents" aria-label="The change" aria-busy="true"><li data-cf-checking data-tri="Checking"><span class="g g-wait spin" aria-hidden="true">⧗</span> <span class="t1">{impactSaid({ planning: true, reached: [], callers: [], name, holds, grade: '' })}</span></li></ol>
  {:else if !n}<Empty title={EMPTY.publish.title} why={EMPTY.publish.why} act={keep || home ? { label: 'Back to the change', href: keep || home } : null} data-cf-empty="1" />{:else}
  <ol class="rows cf-sents" aria-label="The change" data-cf-objects={n}>{#each objs as g (g[0].i)}<li data-cf-obj>{#each g as { s, i }, j (i)}<span class={j ? 's' : 't1'}>{s.text}</span>{#if s.remove}<button type="button" class="btn sm" data-cf-remove={i} onclick={() => drop(s)}>Remove from draft</button>{/if}{/each}</li>{/each}</ol>
  <h4 class="h4">What changes</h4>
  <!-- R17-08 (RC64): what a removal deletes, from the plan alone (plan.destroys: each data store the service's published
       head claims from a stateful offering), said first and as a warning -->
  {#if destroys.length}<p class="callout warn" data-cf-destroys>Removing it deletes {andList(destroys.map((d) => `the ${d.offering} data of ${d.configuration}`))}: the data in {destroys.length === 1 ? 'it is' : 'them is'} gone once the removal is published.</p>{/if}
  {#if version}<p class="cf-version" data-cf-version>{#each version.split('\n').filter(Boolean) as l, i (i)}{#if i}{' '}<br>{/if}{l}{/each}</p>{/if}{#each [...notes, ...planNotes] as x (x)}<p class="more" data-cf-note>{x}</p>{/each}{#if changedKeys.length}<p class="more" data-cfchanged="1">Changes {changedKeys.join(', ')}</p>{/if}
  <p data-cf-impact>{impactSaid({ planning: flow.busy && !plans.length, reached: reached.length ? reachedSaid : [], callers, name, holds, grade: grade ?? '' })}{#if replaces.length && plans.length}{' '}<span data-cf-replaces>Publishing replaces the decision waiting on {andList(replaces.map((x) => `${x.ver} to ${x.env}`))}: it stays listed as replaced, with no Approve.</span>{/if}</p>
  <h4 class="h4">Before you {commit ? 'commit' : 'publish'}</h4>
  <ul class="rows" aria-label="Before you {commit ? 'commit' : 'publish'}" role={flow.errs.length || flow.hold?.hold === 'moved' ? 'alert' : undefined}>{#if flow.hold?.hold === 'reading'}<li data-tri="Checking" data-cf-checking aria-busy="true"><span class="g g-wait spin" aria-hidden="true">⧗</span> <span class="t1">Checking… {flow.hold.why}</span></li>{:else if flow.hold}<li data-tri="Problem" data-cf-moved><span class="g g-err" aria-hidden="true">✕</span> <span class="t1">Problem: {flow.hold.why}</span></li>{/if}{#if flow.errs.length}{#each flow.errs as r (r.code + r.message)}<li data-tri="Problem" data-refusal data-code={r.code}><span class="g g-err" aria-hidden="true">✕</span> <span class="t1">Problem: {refusalLine(r)}</span></li>{/each}{:else if plans.length}<li data-tri={wordOf('readiness.state', ready.state)} data-cf-verdict={ready.state}><span class="g g-{toneOf('readiness.state', ready.state)}" aria-hidden="true">{glyphOf(toneOf('readiness.state', ready.state))}</span> <span class="t1">{ready.text}</span></li>{/if}{#each ready.findings as w (w.text)}<li data-tri="Warning" data-cf-check={w.code}><span class="t1"><span class="g g-warn" aria-hidden="true">▲</span> {#each envParts(w.text) as p, i (i)}{#if i % 2}<code class="mono">{p}</code>{:else}{p}{/if}{/each}{#if w.fix}{' '}{#if w.href}<a class="btn sm" href={w.href} data-cf-fix={w.code}>{w.fix}</a>{:else}<b>Fix:</b> {w.fix}{/if}{/if}{#if w.run && w.act}{' '}<button type="button" class="btn sm" data-cf-act={w.code} onclick={w.run}>{w.act}</button>{/if}</span></li>{/each}</ul>
  <!-- R4-06: while a problem stops the publish, the only next step is its fix (Before you publish names it) -->
  {#if !commit && !stops && nextSteps.length}<h4 class="h4">Next step</h4><ul class="rows" aria-label="Next step">{#each nextSteps as x (x.text)}<li data-cf-nextstep={x.code}><span class="t1"><span class="g g-wait" aria-hidden="true">→</span> {x.text}{#if x.href && x.act}{' '}<a href={x.href}>{x.act}</a>{/if}</span></li>{/each}</ul>{/if}
  {#if commit}{#if yaml}<details class="md" open><summary>What to commit (YAML)</summary><pre class="code">{yaml}</pre></details>{/if}
  <p data-cf-who>{commit}</p>{:else}{#if yaml}<details class="md"><summary>Show the change (YAML)</summary>{#if diff}<label class="more"><input type="checkbox" bind:checked={whole} data-cf-whole /> Show the whole file</label>{/if}<pre class="code" data-cf-yaml={diff && !whole ? 'diff' : 'file'}>{diff && !whole ? diff : yaml}</pre></details>{/if}
  {#if from?.same === true}<p class="more" data-cf-same>The temporary environment runs this same change: publishing publishes it, and the temporary environment keeps running until you discard it.</p>{:else if from}<fieldset class="fld" data-cf-from><legend>What to publish</legend><label class="chk"><input type="radio" name="cf-from" checked={!useFrom} onchange={() => (useFrom = false)} /> The change as it is planned now</label><label class="chk"><input type="radio" name="cf-from" checked={useFrom} onchange={() => (useFrom = true)} /> {from.label}</label>{#if from.same != null}<p class="more" data-cf-same>{from.same ? 'Both are the same change: the temporary environment runs what is planned now.' : 'They differ: the drawing changed after the temporary environment started.'}</p>{/if}{#if useFrom}<p class="more">{from.note}</p>{#if from.removes}<p class="callout warn" data-cf-gone>Publishing this removes the temporary environment {from.removes}.</p>{/if}{/if}</fieldset>{/if}
  <h4 class="h4">Who publishes</h4>
  <p data-cf-who>{proposal ? `Team ${proposal.team}: it waits in their Review, and they publish it.` : notMine ? pubWho : flow.whoSays || whoPublishes({ ...person, gateways })}</p>{#if !person.agent && !person.view && !proposal && !notMine}<p class="more" data-cf-signs>{verb.endsWith(" of") ? `${verb} ${rName}` : verb} asks you to sign in again: that sign-in signs the change.</p>{/if}{/if}{/if}
  <div class="actions">{#if n && !commit}<Act action={publishWant} class={deletes ? 'btn danger' : 'btn primary'} data-cf-publish="1" busy={!stops && !(useFrom && from) && !flow.ready} why={offWhy([stops || (!flow.busy && (flow.errs.length > 0 || flow.hold?.hold === 'moved')), 'Fix the problems above first.'], [!flow.proposeTo && denied, denied], [notMine, pm.why], [flow.off, flow.off ?? ''], [useFrom && from && !from.ready, 'It waits until the preview is ready.'])} onclick={press}>{publishLabel(verb, { n, what, name, ver, one: !steps })}</Act>{/if}{#if keep}<a class="btn" data-cf-keep="1" href={keep}>Keep editing</a>{:else}<button type="button" class="btn" data-cf-keep="1" onclick={() => flow.reset()}>Keep editing</button>{/if}</div>
{/snippet}

<!-- steps false: a flow that is one part of a larger form (the new environment form, U32) draws no stepper of its own;
     its review opens in the drawer -->
{#if steps}<ol class="del-steps cf-steps" aria-label="Change">{#each flowSteps(!!commit) as s, i (s)}<li aria-current={i === step ? 'step' : undefined}>{s}</li>{/each}</ol>{/if}
{#if res && flow.proposed}
  <div class="cf-result" role="status" data-cf-result="Proposed"><p class="callout ok"><span class="g g-ok" aria-hidden="true">✓</span> {proposedSaid({ team: flow.proposed }, flow.joined)}</p>
    <!-- R6-12: the draft is listed where the one draft rule (data/api/drafts.ts draftHref) lists drafts of its kind, so the
         result opens that page, never one where the draft is not listed -->
    <p class="actions"><a class="btn" href={draftHref({ kind, name: rName })} data-cf-review-link="1">See the draft</a></p></div>
{:else if res}
  <div class="cf-result" role="status" data-cf-result={res.state}><p class="callout {mk.cls}"><span class="g g-{mk.published ? 'ok' : 'wait'}" aria-hidden="true">{mk.glyph}</span> {isChanging(kind, rName) ? `Changing: ${rName} is being published` : mk.published && rDone ? rDone : res.text}</p>{#if flow.note}<p class="more" data-cf-note-result>{flow.note}</p>{/if}{#if kept}<p class="more" data-cf-kept>{kept}</p>{/if}
    <p class="actions">{#if after}<a class="btn primary" href={after.href} data-cf-next="1" data-next-role={after.acts ? 'act' : 'look'} title={after.text}>Next: {after.act}</a>{:else if delivered && away(delivered.href)}<a class="btn primary" href={delivered.href} data-cf-next="1" data-next-role="look" title={delivered.text}>Next: deliver {delivered.service} {delivered.version}</a>{/if}<a class="btn" href={objectAuditHref(res.object, res.digest ? { digest: res.digest } : {})} data-cf-audit="1">See in Audit log</a>{#if away(rHome)}<a class="btn" href={rHome} data-cf-home="1">Open {rName}</a>{/if}</p></div>
{:else if step === 1 && !drawer}{@render review()}
{:else}{@render edit()}
  <!-- cold test 14 C2: with nothing to publish, the next step the server holds sits in the reason's place, so a reload keeps it -->
  <div class="actions"><Act action={writeDoor(host ? { owner: host, verb: approve ? 'decide' : 'publish', what: name } : { ref, verb: approve ? 'decide' : 'publish', what: name })} class="btn{n && !person.view ? ' primary' : ''}" data-cf-review="1" data-cf-n={n} aria-label={!n && what ? `${nothing}: ${what}` : undefined} busy={flow.busy} whyId="cf-why" whyShared={!n && !!after} why={offWhy([blocked, blocked], [!n, 'Add or change something first.'], [person.view, VIEW_ONLY_WHY])} onclick={() => (tried = pressTry(pending, tried, () => flow.preview()))}>{n ? next || rev : nothing}</Act>{#if !n && after}<span class="more" id="cf-why" data-cf-next-standing>Add or change something first. Next: <a href={after.href} data-cf-next="1" title={after.text}>{after.act}</a></span>{/if}</div>
  {#snippet pendList(rs: Judged[])}{#each rs as r (r.code + '\u0000' + r.path + '\u0000' + r.message)}{#if pendingLi}{@render pendingLi(r)}{:else}<li>{r.message}</li>{/if}{/each}{/snippet}
  {#if pp.alert.length}<ul class="rows" role="alert" data-cf-pending-alert>{@render pendList(pp.alert)}</ul>{/if}{#if pp.hint.length}<ul class="rows" role="status" data-pending>{@render pendList(pp.hint)}</ul>{/if}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  {#if step === 1 && drawer}<div class="cf-portal" use:toBody><div class="drawer-bg" onclick={() => flow.reset()}></div><div class="drawer" role="dialog" aria-modal="true" use:modal aria-label={rev} data-cf-drawer="1"><header><h2 data-cf-n={n}>{rev}</h2><button type="button" class="icon-btn" aria-label="Close" onclick={() => flow.reset()}>✕</button></header><div class="body">{@render review()}</div></div></div>{/if}
{/if}
