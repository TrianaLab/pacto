<script lang="ts">
  import Calm from './Calm.svelte';
  import { figAttrs } from '../data/figures.ts';
  // delMenu and delDialog (frontend-06): one lifecycle for everything a person can remove, beside the header
  // actions and never the primary. Opening the dialog plans the change through the kernel (data/blockFlow) and opens the
  // one Review and publish (kit/ChangeFlow, R5-04): its refusals (VersionInUse, a person needed, a change the kind does not
  // take) show there with their code, and a plan with no refusal publishes by its intent digest once the person signs in
  // again, signed as them or saved as a draft a person accepts; what only a person clears reads in the catalog's words
  // (personLine), never as a code. Then the page reads again, so what was removed leaves it at once. Nothing is pretended:
  // what the server answers is what the dialog says. extra: more menu items (Copy reference, Show in Audit log) folded
  // into the same "⋯".
  import type { Snippet } from 'svelte';
  import AgentPrompt from '../AgentPrompt.svelte';
  import Copyable from './Copyable.svelte';
  import OwnerLine from './OwnerLine.svelte';
  import MenuButton from './MenuButton.svelte';
  import { getContext, untrack } from 'svelte';
  import { openDialog } from '../ui.svelte.ts';
  import { promptOf } from './prompts.ts';
  import { ApiError, personLine } from '../data/errors.ts';
  import { createBlockFlow } from '../data/blockFlow.svelte.ts';
  import ChangeFlow from './ChangeFlow.svelte';
  import { when } from './acting.ts';
  import { cliOf, delOwner, mayDel, asksOf, askLabel, delTitle, namesItself, type DelItem } from './del.ts';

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
  // a draft's withdrawal asks the one author rule instead (del.ts mayDel)
  // RC85: three answers, never a boolean: remove, ask (refused: the owner line's ask) or reading (the answer has not
  // landed: the controls are busy, never the ask and never the removal)
  const removal = (i: DelItem) => when(mayDel(i, ownerOf([i])), { loading: 'reading', allowed: 'remove', refused: 'ask' });
  const mode = $derived(items.some((i) => removal(i) === 'ask') ? 'ask' : items.some((i) => removal(i) === 'reading') ? 'reading' : 'remove');
  const busy = $derived(mode === 'reading');
  // a page's own trigger (open) of an item it may not remove opens the owner line and its ask, never the removal
  const asks = $derived(asksOf(items));
  let x = $state<DelItem | null>(null);
  // the removal itself is offered only to whom the one decision lets publish it; anyone else asks through the owner line's
  // ask (a draft), so these flows never turn into a proposal of their own (R4-04)
  // owner: the team that owns what is removed (delOwner), the one person.may question its Publish asks (ChangeFlow): a
  // service's removal names its team, which no kind owner says
  const flow = createBlockFlow(() => (x?.change ? [x.change] : []), { propose: () => '', owner: () => (x ? ownerOf([x]) : '') });
  // the kernel checks what uses a removed block before anything else it refuses: a plan refused for another reason found
  // nothing that relies on it (0), and only an in-use refusal with no list, or no plan at all, leaves the count unknown
  let counted = $state(false);
  // functions, never $derived: the dialog lives in the Frame and outlives a DelMenu that sat in another dialog (a gate's)
  const refused = () => flow.errs.find((r) => r.code !== 'Reading') ?? null;
  // a refused plan answered as an error still carries its draft and intent digest
  const plan = () => { const f = flow.plans[0]; return f?.plan ?? (f?.error instanceof ApiError ? f.error.blockPlan : undefined) ?? null; };
  // a refusal for something in use lists every place the kernel counts (VersionInUse names the consumers), so the list
  // and the refusal agree
  const usesFrom = (e: unknown, alt?: string[]) => {
    const u = e instanceof ApiError && e.impact.length ? e.impact : alt;
    if (u?.length && x) x = { ...x, uses: u };
  };
  // open is also the page's own trigger (a × on a chip, a map node's ⋯ item): bind:this and call it
  export async function open(i: DelItem) {
    x = i; counted = false; flow.reset();
    openDialog({ kind: 'custom', label: delTitle(i), body: dlg });
    if (!i.change || removal(i) !== 'remove') return;
    await flow.preview();
    const p = flow.plans[0], r = flow.errs[0];
    usesFrom(p?.error, p?.plan?.refusals?.length ? p.plan.impact?.map((a) => a.service) : undefined);
    counted = !p?.error && !(r && /InUse$/.test(r.code));
  }
  // a refusal the publish answers (VersionInUse after a consumer appeared) lists what uses it too
  $effect(() => { if (flow.error) untrack(() => usesFrom(flow.error)); });
  // a deletion that published says what it did, never "<name> <tag> is published." alone, which reads as the version still
  // being there (ChangeFlow says a draft or an unconfirmed write in its own words)
  const doneSaid = (i: DelItem) => `${pastOf(i.verb)} ${i.name}. The change is published.`;
  // a removal that takes the page's subject away ends on its result, whose next step lands where the person can go on,
  // never over "not found" (cold test 11 C21)
  const away = (i: DelItem) => (i.away ? { text: `Once it is done, ${i.name} is no longer here: continue where you can go on.`, href: i.away, act: 'Continue' } : null);
  const pastOf = (v: string) => ({ Withdraw: 'Withdrew', Reset: 'Reset' } as Record<string, string>)[v] ?? (v.endsWith('e') ? v + 'd' : v + 'ed');
  const decl = (i: DelItem) => `# ${i.verb.toLowerCase()} ${i.kind} ${i.name}\n${i.change ? cliOf(i.change) : ''}`;
  const spec = (i: DelItem) => promptOf({ kind: 'deletion', name: `${i.kind} ${i.name}`, goal: `Prepare this deletion: ${i.what ?? i.label.toLowerCase()} (${i.kind} ${i.name})`, person: true, personAct: `${i.label.toLowerCase()} ${i.name}`, ev: i.uses.length ? i.uses : ['nothing uses it'], codes: refused() ? [refused()!.code] : [], cmd: i.change ? cliOf(i.change) : `pacto fleet get service:${i.name.split(' ')[0]}`, mcp: 'pacto_block_plan', steps: ['List everything that uses it and check the list is current.', refused() ? `Resolve ${refused()!.code} first: ${refused()!.message}` : 'Draft the declaration change.', 'Stop before publishing: a person confirms the deletion.'] });
  // the count of what uses it shows once Pacto checked, never 0 beside "checking" (cold test 10 C19), and stays as checked
  // while the removal is written (cold test 11 C21)
  const checked = (i: DelItem) => !i.change || counted || i.uses.length > 0 || !!refused();
  // why only a person approves, with only the causes that apply (cold test 10 C19): the shared removal rule (pkg/block
  // destructive) cites a code whose words name a stateful offering whatever is removed, so a removal says its own cause
  const personSaid = (p: { needsPerson?: string[] | null; needsPersonWhy?: string }, i: DelItem) => {
    const why = (p.needsPersonWhy ?? '').split('; ');
    return personLine({ needsPerson: p.needsPerson, needsPersonWhy: (p.needsPerson ?? []).map((c, k) => (c === 'DestructiveNeedsPerson' ? `it ${i.verb.toLowerCase()}s the ${i.kind} ${i.name}, which only a person decides` : why[k])).filter(Boolean).join('; ') });
  };
  const pick = (e: Event, i: DelItem) => { (e.currentTarget as Element).closest('.ovm')?.removeAttribute('open'); void open(i); };
  const fold = $derived(items.length >= 3 || (!!extra && items.length > 0));
</script>

{#snippet dlg()}{#if x && removal(x) === 'ask'}
  <h2 tabindex="-1">{#if namesItself(x)}{x.heading}{:else}{x.heading ?? x.label} <span class="more">{x.name}</span>{/if}</h2><p><OwnerLine owner={ownerOf([x])} asks={x.change ? [{ label: askLabel(x), change: x.change }] : []} /></p><div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
{:else if x && removal(x) === 'reading'}
  <h2 tabindex="-1">{#if namesItself(x)}{x.heading}{:else}{x.heading ?? x.label} <span class="more">{x.name}</span>{/if}</h2><p class="more" role="status" data-del-reading>{mayDel(x, ownerOf([x])).why}</p><div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div>
{:else if x}{@const h = x.heading ?? x.label}{@const p = flow.plan}
  <h2 tabindex="-1">{#if namesItself(x)}{h}{:else}{h} <span class="more">{x.name}</span>{/if}</h2>
  {#if x.note}<p class="callout warn" data-del-note>{x.note}</p>{/if}
  <h3 class="h4">{x.usesLabel}{#if checked(x)}{' '}{#if refused() && !x.uses[0] && !counted}<span class="more">unknown</span>{/if}{/if}</h3>{#if x.uses.length}<ul class="rows del-uses">{#each x.uses.slice(0, 8) as u, i (i)}<li><span class="t1">{u}</span></li>{/each}{#if x.uses.length > 8}<li class="more">and more</li>{/if}</ul>{:else if !refused()}{#if checked(x)}<Calm data-del-uses="checked">Nothing uses it.</Calm>{:else}<p class="more" data-del-uses="checking">Pacto is checking what uses it.</p>{/if}{/if}
  {#if x.stateful}<p class="more"><span class="g g-ok" aria-hidden="true">✓</span> deletionPolicy Orphan: the data stays.</p>{/if}
  {#if x.sensitive}<p class="more"><span class="g g-wait" aria-hidden="true">⧗</span> Sensitive: a second person approves before it applies.</p>{/if}
  <!-- the one Review and publish: the removal in a sentence, what it reaches, its refusals, who signs it and its result -->
  {#if x.change}<ChangeFlow {flow} kind={x.kind} name={x.name} home={location.hash} sentences={[{ text: delTitle(x) }]} edit={again} next="Confirm: {x.label.toLowerCase()}" notes={[...(p && personSaid(p, x) ? [personSaid(p, x)] : []), `${delTitle(x)}: this cannot be undone from here.`]} done={doneSaid(x)} after={away(x)} />{/if}
  <details class="md"><summary>Code</summary>{#if refused() && plan()?.intentDigest}<p class="more">The refused draft, intent digest <span class="mono">{plan()?.intentDigest}</span></p>{/if}<pre class="code">{plan()?.declarations || decl(x)}</pre></details>{#if x.cli}<details class="bmore"><summary>Or run it yourself</summary><dl class="kv"><dt>Command</dt><dd><Copyable full={x.cli} /></dd></dl></details>{/if}
  <div class="actions"><AgentPrompt spec={spec(x)} /><button type="button" class="btn" data-dclose="1">Close</button></div>
{/if}{/snippet}
<!-- Keep editing goes back to what the removal takes away (above), with nothing to edit: its review plans it again -->
{#snippet again()}<p class="more" data-del-again>A removal has no fields: review it again to publish it.</p>{/snippet}

{#if flat}{@render extra?.()}{#if mode !== 'ask'}{#each items as i (i.key)}<button type="button" class="ovm-i" data-del={i.key} disabled={busy} aria-busy={busy ? 'true' : undefined} onclick={(e) => pick(e, i)}>{i.label}</button>{/each}{:else}<!-- R13-22 (RC63): who may not remove asks from More too, the one place a destructive action sits, never as the header's lead button -->{#each items.filter((i) => i.change) as i (i.key)}<button type="button" class="ovm-i" data-del-ask={i.key} onclick={(e) => pick(e, i)}>Ask to {askLabel(i).charAt(0).toLowerCase() + askLabel(i).slice(1)}</button>{/each}{/if}
{:else if mode === 'ask'}{#if items.length}<OwnerLine owner={own} {asks} line={!headed?.()} {sm} {of} />{/if}{#if extra}<MenuButton label="⋯" aria={of ? `More actions for ${of}` : 'More actions'}>{@render extra()}</MenuButton>{/if}
{:else if !fold}{#each items as i (i.key)}<button type="button" class="btn {i.short ? 'sm' : sm ? 'ph-del sm' : 'ph-del'}" data-del={i.key} disabled={busy} aria-busy={busy ? 'true' : undefined} aria-label={i.short ? `${i.short} ${i.name}` : undefined} onclick={() => open(i)}>{i.short ?? i.label}</button>{/each}
{:else}<MenuButton label="⋯" aria={of ? `More actions for ${of}` : 'More actions'}>{@render extra?.()}{#each items as i (i.key)}<button type="button" class="ovm-i" data-del={i.key} disabled={busy} aria-busy={busy ? 'true' : undefined} onclick={(e) => pick(e, i)}>{i.label}</button>{/each}</MenuButton>{/if}
