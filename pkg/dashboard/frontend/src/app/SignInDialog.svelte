<script lang="ts">
  // The simulated sign-in of a host that signs people in itself (the browser demo's pacto:signin), drawn in the shared
  // dialog and loaded only when it opens: sign in again as the same person, or switch to another. A request with done is
  // a publish waiting on it (data/freshSignIn.ts): done(true) once the person signed in again, done(false) on Cancel or
  // any other close, and the dialog the publish was asked from comes back. A request without done goes on at its hash.
  import Dialog from './Dialog.svelte';
  import { closeDialog, ui, type Dialog as Dlg, type SignInReq } from './ui.svelte.ts';
  let { req, under }: { req: SignInReq; under: Dlg | null } = $props();
  const w = window as unknown as { __pactoPeople?: [string, string, string][]; __pactoAs?: string; __pactoSetPersona?: (n: string, fresh: boolean) => Promise<string> };
  const as = w.__pactoAs ?? '';
  const label = $derived(req.fresh ? 'Simulated sign-in' : 'Switch person');
  let picked = false;
  // closed any other way (Escape, the backdrop, a link): a publish waiting on it publishes nothing
  // (the props read once: closing the dialog takes them away)
  $effect(() => { const done = req.done; return () => { if (!picked) done?.(false); }; });
  function pick(id: string) {
    const r = req, back = under;
    picked = true;
    if (r.done && back) ui.dialog = back; else closeDialog();
    const go = () => { if (r.done) r.done(!!id); else if (r.hash && location.hash !== r.hash) location.hash = r.hash; };
    if (id && w.__pactoSetPersona) void w.__pactoSetPersona(id, r.fresh).then(go, go); else go();
  }
</script>

<Dialog {label}><div id="pacto-signin" data-testid="demo-signin"><h2 tabindex="-1">{label}</h2><p class="more">{req.fresh ? 'A real install sends you to your company login, and Pacto signs with the identity it returns.' : 'Each person here is already signed in, and a person on the asked team decides with that sign-in.'}</p><div class="actions">{#if req.fresh}<button type="button" class="btn primary" value={as} data-testid="demo-signin-submit" onclick={() => pick(as)}>Sign in again as {as}</button>{:else}{#each w.__pactoPeople ?? [] as [id, name, who] (id)}<button type="button" class="btn" value={id} data-testid="demo-persona-{id}" aria-current={id === as ? 'true' : undefined} title={who} onclick={() => pick(id)}>{name}</button>{/each}{/if}<button type="button" class="btn" data-testid="demo-signin-cancel" onclick={() => pick('')}>Cancel</button></div></div></Dialog>
