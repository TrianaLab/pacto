<script lang="ts">
  import { heldFigure } from '../data/facts.registry.ts';
  import Calm from './Calm.svelte';
  import { moreFig, figAttrs } from '../data/figures.ts';
  // delMenu and delDialog (frontend-06): one lifecycle for everything a person can remove, beside the header
  // actions and never the primary. Opening the dialog plans the change through the kernel (data/blockFlow); its refusals
  // (VersionInUse, a person needed, a change the kind does not take) show with their code, and a plan with no refusal
  // asks to confirm (its own step), then publishes the plan you reviewed by its intent digest, signed as you or saved as
  // a draft a person accepts; what only a person clears reads in the catalog's words (personLine), never as a code. Then the
  // page reads again, so what was removed leaves it at once. Nothing is pretended: what the server answers is what the
  // dialog says. extra: more menu items (Copy reference, Show in Audit log) folded into the same "⋯".
  import type { Snippet } from 'svelte';
  import AgentPrompt from '../AgentPrompt.svelte';
  import Copyable from './Copyable.svelte';
  import OwnerLine from './OwnerLine.svelte';
  import MenuButton from './MenuButton.svelte';
  import { getContext } from 'svelte';
  import { may as mayAct } from './acting.ts';
  import { openDialog } from '../ui.svelte.ts';
  import { promptOf } from './prompts.ts';
  import { ApiError } from '../data/errors.ts';
  import { forget } from '../data/core.ts';
  import { createBlockFlow, publishedSaid as said } from '../data/blockFlow.svelte.ts';
  import { resultOf } from '../data/changeFlow.ts';
  import { refusalOf, personLine, type Refusal as RefusalT } from '../data/errors.ts';
  import Refusal from './Refusal.svelte';
  import { cliOf, delOwner, asksOf, askLabel, delTitle, namesItself, type DelItem } from './del.ts';

  // owner: the team that may remove these items (delOwner). Who may not reads the owner line and asks for the change
  // instead, so no destructive item shows to them.
  // flat: the menu sits inside the page header's More (PageHeader dels), so its items are that menu's last rows; who may
  // not remove them asks from the header's owner line instead
  // of: the object it acts on when a page draws several menus ('the adapter cnpg'), so each has its own accessible name
  let { items, extra, sm = false, owner, flat = false, of = '' }: { items: DelItem[]; extra?: Snippet; sm?: boolean; owner?: string; flat?: boolean; of?: string } = $props();
  const ownerOf = (l: DelItem[]) => delOwner(l, owner);
  const own = $derived(ownerOf(items));
  // a header that shows the owner line (PageHeader owner) keeps it there: the menu then offers only the ask
  const headed = getContext<(() => boolean) | undefined>('pacto:ph-owner');
  // the one permission result (kit/acting may) for removing what o owns: an owner Pacto does not read answers by its one
  // rule (noOwner), never a local default
  const removes = (o: string) => mayAct({ owner: o, verb: 'remove' }).allowed;
  const may = $derived(removes(own));
  // a page's own trigger (open) of an item it may not remove opens the owner line and its ask, never the removal
  const mayRemove = (i: DelItem) => removes(ownerOf([i]));
  const asks = $derived(asksOf(items));
  let x = $state<DelItem | null>(null);
  // the removal itself is offered only to whom the one decision lets publish it; anyone else asks through the owner line's
  // ask (a draft), so these flows never turn into a proposal of their own (R4-04)
  const flow = createBlockFlow(() => (x?.change ? [x.change] : []), { propose: () => '' });
  const after = createBlockFlow(() => (x?.then ? [x.then] : []), { named: true, propose: () => '' });
  let actErr = $state<RefusalT | null>(null);
  let acting = $state(false);
  let done = $state('');
  // the Confirm step (cold test 5 C13): the item's button asks first, and only Yes publishes
  let ask = $state(false);
  // the kernel checks what uses a removed block before anything else it refuses: a plan refused for another reason found
  // nothing that relies on it (0), and only an in-use refusal with no list, or no plan at all, leaves the count unknown
  let counted = $state(false);
  // functions, never $derived: the dialog lives in the Frame and outlives a DelMenu that sat in another dialog (a gate's)
  const refused = () => actErr ?? flow.errs[0] ?? after.errs[0] ?? null;
  // a refused plan answered as an error still carries its draft and intent digest
  const plan = () => { const f = flow.plans[0]; return f?.plan ?? (f?.error instanceof ApiError ? f.error.blockPlan : undefined) ?? null; };
  const busy = () => flow.busy || after.busy || acting;
  // a refusal for something in use lists every place the kernel counts (VersionInUse names the consumers), so the list
  // and the refusal agree
  const usesFrom = (e: unknown, alt?: string[]) => {
    const u = e instanceof ApiError && e.impact.length ? e.impact : alt;
    if (u?.length && x) x = { ...x, uses: u };
  };
  // open is also the page's own trigger (a × on a chip, a map node's ⋯ item): bind:this and call it
  export async function open(i: DelItem) {
    x = i; actErr = null; done = ''; ask = false; counted = false; flow.reset(); after.reset();
    openDialog({ kind: 'custom', label: delTitle(i), body: dlg });
    if (!i.change || !mayRemove(i)) return;
    await flow.preview();
    const p = flow.plans[0], r = flow.errs[0];
    usesFrom(p?.error, p?.plan?.refusals?.length ? p.plan.impact?.map((a) => a.service) : undefined);
    counted = !p?.error && !(r && /InUse$/.test(r.code));
  }
  async function confirm(i: DelItem) {
    acting = true; actErr = null;
    try {
      if (i.act) { done = await i.act(); forget(); window.dispatchEvent(new Event('pacto:refresh')); return; }
      if (!(await flow.publish())) { usesFrom(flow.error); return; }
      // a deletion that published says what it did, never "<name> <tag> is published." alone, which reads as the
      // version still being there; a draft it saved stays a draft
      const p0 = flow.published[0], msg = p0.draft ? said(p0) : flow.unconfirmed.includes(p0.ref) ? resultOf(p0, true).text : `${pastOf(i.verb)} ${i.name}. The change is published.`;
      if (i.then) {
        await after.preview();
        if (after.errs.length || !(await after.publish(true))) return;
        done = `${msg} ${i.then.kind} ${i.then.name}: ${said(after.published[0])}`;
      } else done = msg;
      // a removal that takes the page's subject away ends on its Done step (cold test 11 C21), whose Continue lands where
      // the person can go on, never over "not found"
    } catch (e) { actErr = refusalOf(e); } finally { acting = false; }
  }
  const pastOf = (v: string) => ({ Withdraw: 'Withdrew', Reset: 'Reset' } as Record<string, string>)[v] ?? (v.endsWith('e') ? v + 'd' : v + 'ed');
  const decl = (i: DelItem) => `# ${i.verb.toLowerCase()} ${i.kind} ${i.name}\n${i.change ? cliOf(i.change) : ''}`;
  const spec = (i: DelItem) => promptOf({ kind: 'deletion', name: `${i.kind} ${i.name}`, goal: `Prepare this deletion: ${i.what ?? i.label.toLowerCase()} (${i.kind} ${i.name})`, person: true, personAct: `${i.label.toLowerCase()} ${i.name}`, ev: i.uses.length ? i.uses : ['nothing uses it'], codes: refused() ? [refused()!.code] : [], cmd: i.change ? cliOf(i.change) : `pacto fleet get service:${i.name.split(' ')[0]}`, mcp: 'pacto_block_plan', steps: ['List everything that uses it and check the list is current.', refused() ? `Resolve ${refused()!.code} first: ${refused()!.message}` : 'Draft the declaration change.', 'Stop before publishing: a person confirms the deletion.'] });
  // the step the dialog shows (r4 M14), each named as the button that takes it (cold test 10 C19, cold test 11 C21): Check
  // while Pacto checks what uses it, Confirm, Sign (the sign-in that signs it), then Done
  const STEPS = ['Check', 'Confirm', 'Sign', 'Done'];
  // the count of what uses it shows once Pacto checked, never 0 beside "checking" (cold test 10 C19), and stays as checked
  // while the removal is written (cold test 11 C21)
  const checked = (i: DelItem) => !i.change || counted || i.uses.length > 0 || !!refused();
  // why only a person approves, with only the causes that apply (cold test 10 C19): the shared removal rule (pkg/block
  // destructive) cites a code whose words name a stateful offering whatever is removed, so a removal says its own cause
  const personSaid = (p: { needsPerson?: string[] | null; needsPersonWhy?: string }, i: DelItem) => {
    const why = (p.needsPersonWhy ?? '').split('; ');
    return personLine({ needsPerson: p.needsPerson, needsPersonWhy: (p.needsPerson ?? []).map((c, k) => (c === 'DestructiveNeedsPerson' ? `it ${i.verb.toLowerCase()}s the ${i.kind} ${i.name}, which only a person decides` : why[k])).filter(Boolean).join('; ') });
  };
  const stepAt = () => (done ? 3 : ask ? 2 : refused() || flow.plan || (x?.act && !busy()) ? 1 : 0);
  const pick = (e: Event, i: DelItem) => { (e.currentTarget as Element).closest('.ovm')?.removeAttribute('open'); void open(i); };
  const fold = $derived(items.length >= 3 || (!!extra && items.length > 0));
</script>

{#snippet dlg()}{#if x && !mayRemove(x)}
  <h2 tabindex="-1">{#if namesItself(x)}{x.heading}{:else}{x.heading ?? x.label} <span class="more">{x.name}</span>{/if}</h2><p><OwnerLine owner={ownerOf([x])} asks={x.change ? [{ label: askLabel(x), change: x.change }] : []} /></p><div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
{:else if x}{@const h = x.heading ?? x.label}{@const r = refused()}
  <h2 tabindex="-1">{#if namesItself(x)}{h}{:else}{h} <span class="more">{x.name}</span>{/if}</h2><ol class="del-steps">{#each STEPS as s2, i (s2)}<li aria-current={i === stepAt() ? 'step' : undefined}>{s2}</li>{/each}</ol>
  {#if x.note}<p class="callout warn" data-del-note>{x.note}</p>{/if}
  <h3 class="h4">{x.usesLabel}{#if checked(x)}{' '}<span class="more" {...figAttrs('delete.uses', x.key)}>{refused() && !x.uses.length && !counted ? 'unknown' : heldFigure('delete.uses', x.uses).total}</span>{/if}</h3>{#if x.uses.length}<ul class="rows del-uses">{#each x.uses.slice(0, 8) as u, i (i)}<li><span class="t1">{u}</span></li>{/each}{#if x.uses.length > 8}<li class="more">and {moreFig(x.uses, 8)} more</li>{/if}</ul>{:else if !refused()}{#if checked(x)}<Calm data-del-uses="checked">Nothing uses it.</Calm>{:else}<p class="more" data-del-uses="checking">Pacto is checking what uses it.</p>{/if}{/if}
  {#if x.stateful}<p class="more"><span class="g g-ok" aria-hidden="true">✓</span> deletionPolicy Orphan: the data stays.</p>{/if}
  {#if r}<Refusal {r} />{:else if done}<p class="callout ok" role="status"><span class="g g-ok" aria-hidden="true">✓</span> {done}</p>{:else if x.sensitive}<p class="more"><span class="g g-wait" aria-hidden="true">⧗</span> Sensitive: a second person approves before it applies.</p>{:else if flow.plan}<p class="more" role="status">Pacto found nothing that stops it.{personSaid(flow.plan, x) ? ` ${personSaid(flow.plan, x)}` : ''} You sign it as yourself.</p>{/if}
  <details class="md"><summary>Code</summary>{#if refused() && plan()?.intentDigest}<p class="more">The refused draft, intent digest <span class="mono">{plan()?.intentDigest}</span></p>{/if}<pre class="code">{plan()?.declarations || decl(x)}</pre></details>{#if x.cli}<details class="bmore"><summary>Or run it yourself</summary><dl class="kv"><dt>Command</dt><dd><Copyable full={x.cli} /></dd></dl></details>{/if}
  {#if ask && !r && !done && !busy()}<p class="callout warn" data-del-ask role="status">Sign to {x.label.toLowerCase()} {x.name}. This cannot be undone from here.</p>{/if}
  <div class="actions">{#if done && x.away}<a class="btn primary" href={x.away} data-del-continue="1">Continue</a>{:else if !refused() && !done}{#if ask}<button type="button" class="btn danger" data-del-confirm={x.key} disabled={busy()} aria-busy={busy() ? 'true' : undefined} onclick={() => confirm(x!)}>Sign and {x.label.toLowerCase()}</button><button type="button" class="btn" data-del-back="1" disabled={busy()} onclick={() => (ask = false)}>Back</button>{:else}<button type="button" class="btn danger" data-act-del={x.key} title={x.label} disabled={busy() || (!x.act && !flow.ready)} onclick={() => (ask = true)}>Confirm: {x.label.toLowerCase()}</button>{/if}{/if}<AgentPrompt spec={spec(x)} />{#if !(done && x.away)}<button type="button" class="btn" data-dclose="1">Close</button>{/if}</div>
{/if}{/snippet}

{#if flat}{@render extra?.()}{#if may}{#each items as i (i.key)}<button type="button" class="ovm-i" data-del={i.key} onclick={(e) => pick(e, i)}>{i.label}</button>{/each}{/if}
{:else if !may}{#if items.length}<OwnerLine owner={own} {asks} line={!headed?.()} {sm} {of} />{/if}{#if extra}<MenuButton label="⋯" aria={of ? `More actions for ${of}` : 'More actions'}>{@render extra()}</MenuButton>{/if}
{:else if !fold}{#each items as i (i.key)}<button type="button" class="btn {i.short ? 'sm' : sm ? 'ph-del sm' : 'ph-del'}" data-del={i.key} aria-label={i.short ? `${i.short} ${i.name}` : undefined} onclick={() => open(i)}>{i.short ?? i.label}</button>{/each}
{:else}<MenuButton label="⋯" aria={of ? `More actions for ${of}` : 'More actions'}>{@render extra?.()}{#each items as i (i.key)}<button type="button" class="ovm-i" data-del={i.key} onclick={(e) => pick(e, i)}>{i.label}</button>{/each}</MenuButton>{/if}
