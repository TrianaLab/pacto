<script lang="ts">
  // The simulated sign-in of a host that signs people in itself (the browser demo's pacto:signin), loaded only when it
  // opens: sign in again as the same person, or switch to another. A request with done is a publish waiting on it
  // (data/freshSignIn.ts): done(true) once the person signed in again, done(false) on Cancel or any other close. It says
  // what it signs (req.why) and, with host, is drawn inside the dialog or drawer whose control asked, above that control's
  // row, never on top of it (cold test 5 C10); the host closing publishes nothing. Without host it is the shared dialog,
  // and the dialog the publish was asked from (under) comes back. A request without done goes on at its hash.
  import Dialog from './Dialog.svelte';
  import { closeDialog, ui, type Dialog as Dlg, type SignInReq } from './ui.svelte.ts';
  import { actor } from '../lib/session.svelte.ts';
  let { req, under, host = null }: { req: SignInReq; under: Dlg | null; host?: HTMLElement | null } = $props();
  const w = window as unknown as { __pactoPeople?: [string, string, string][]; __pactoAs?: string; __pactoSetPersona?: (n: string, fresh: boolean) => Promise<string> };
  const as = w.__pactoAs ?? '';
  // the name the header shows (r4 M5): the session's, else the person's name in the host's list, never the bare id
  const name = actor().name || w.__pactoPeople?.find((p) => p[0] === as)?.[1] || as;
  const label = $derived(req.fresh ? `Sign in again to sign ${req.why || 'this change'}` : 'Switch person');
  // R18-37: the copy names the action that asks (a removal is no publish): 'every removal', else 'every signed change'
  const every = $derived(req.why ? `every ${req.why.replace(/^(this|the|a|an) /i, '')}` : 'every signed change');
  let picked = false;
  // closed any other way (Escape, the backdrop, a link): a publish waiting on it publishes nothing
  // (the props read once: closing the dialog takes them away)
  $effect(() => { const done = req.done; return () => { if (!picked) done?.(false); }; });
  function pick(id: string) {
    const r = req, back = under, from = r.from as HTMLElement | null | undefined;
    picked = true;
    if (host) { ui.signin = null; if (from?.isConnected && from !== document.body) from.focus(); } else if (r.done && back) ui.dialog = back; else closeDialog();
    const go = () => { if (r.done) r.done(!!id); else if (r.hash && location.hash !== r.hash) location.hash = r.hash; };
    if (id && w.__pactoSetPersona) void w.__pactoSetPersona(id, r.fresh).then(go, go); else go();
  }
  // inside the host: above the row of the control that asked, else at the host's end; it goes when the host goes
  function inside(el: HTMLElement, h: HTMLElement) {
    const own = (req.from as HTMLElement | null | undefined)?.closest<HTMLElement>('.actions');
    const row = own && h.contains(own) ? own : [...h.querySelectorAll<HTMLElement>('.actions')].at(-1);
    if (row) row.before(el); else (h.querySelector(':scope > .body') ?? h).append(el);
    // above a row that ends its box (a drawer's actions stay stuck at its foot), the box scrolls to its end, so the row
    // stands after the sign-in and never over its buttons
    const box = row?.parentElement;
    if (box && row === box.lastElementChild) box.scrollTop = box.scrollHeight; else el.scrollIntoView?.({ block: 'nearest' });
    el.querySelector<HTMLElement>('h2')?.focus();
    const gone = new MutationObserver(() => { if (!h.isConnected && ui.signin?.host === h) ui.signin = null; });
    gone.observe(document.body, { childList: true, subtree: true });
    return { destroy: () => { gone.disconnect(); el.remove(); } };
  }
  const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); pick(''); } };
</script>

{#snippet body()}<h2 tabindex="-1">{label}</h2><p class="more">{req.fresh ? `Pacto signs ${every} with a fresh sign-in, so it asks each time. A real install sends you to your company login; this demo signs you in again as ${name}.` : 'Each person here is already signed in, and a person on the asked team decides with that sign-in.'}</p><div class="actions">{#if req.fresh}<button type="button" class="btn primary" value={as} data-testid="demo-signin-submit" onclick={() => pick(as)}>Sign in again as {name}</button>{:else}{#each w.__pactoPeople ?? [] as [id, nm, who] (id)}<button type="button" class="btn" value={id} data-testid="demo-persona-{id}" aria-current={id === as ? 'true' : undefined} title={who} onclick={() => pick(id)}>{nm}</button>{/each}{/if}<button type="button" class="btn" data-testid="demo-signin-cancel" onclick={() => pick('')}>Cancel</button></div>{/snippet}
{#if host}<!-- svelte-ignore a11y_no_noninteractive_element_interactions --><section id="pacto-signin" class="callout" role="group" aria-label={label} data-testid="demo-signin" use:inside={host} onkeydown={esc}>{@render body()}</section>
{:else}<Dialog {label}><div id="pacto-signin" data-testid="demo-signin">{@render body()}</div></Dialog>{/if}
