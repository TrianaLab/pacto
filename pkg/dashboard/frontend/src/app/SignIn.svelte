<script lang="ts">
  // The one screen a dashboard people sign in to shows before they do (#600 M15c, in the dashboard's frame): the logo
  // and the button, which names the identity provider (OIDC unless the dashboard is told its
  // name). Signing in comes back to the page asked for. Where token sign-in is on, a field takes a Kubernetes bearer
  // token too, and a sign-in link from the chart's NOTES (#token=) signs in with the token it carried.
  import { signInWithToken as signInWith } from './data/shell/session.ts';
  import { session, loginUrl } from '../lib/session.svelte.ts';
  import { docsAt } from './kit/docs.ts';
  // the docs of token sign-in, of the installed release (kit/docs.ts docsAt, the one docs-version source)
  const tokenDocs = () => docsAt('integrations/kubernetes/access-and-security.md', 'token-sign-in');
  import { consumeSignInLink } from '../lib/signInLink.ts';
  import { form, formResult, required } from './kit/validation.ts';
  import Act from './kit/Act.svelte';

  let hash = $state(location.hash);
  const s = $derived(session.data);
  let token = $state('');
  // one validation result (round 3 M3): the token is required, and Sign in names it while it is empty
  const v = $derived(formResult([required('token', token, 'the token to sign in with')]));
  let busy = $state(false);
  let error = $state('');
  // Read once: the link's token is handed over a single time. A dashboard without token sign-in has nowhere to post it,
  // and a link the command printed without a token has nothing to post: both are said, nothing is sent.
  const link = consumeSignInLink();
  const linkNotice = !link ? ''
    : !session.data?.tokenLogin ? `This dashboard takes no sign-in links: sign in with ${session.data?.loginName || 'OIDC'}.`
    : !link.token ? 'the sign-in link carried no token: run the command again' : '';
  let linkExpired = $state(!linkNotice && !!link?.expired);
  if (link && !linkNotice && !link.expired) {
    busy = true;
    signInWith(link.token, { link: true })
      .then(() => { history.replaceState(null, '', location.pathname + '#/'); location.reload(); })
      .catch((err) => { error = err?.message || String(err); busy = false; });
  }

  async function signInWithToken(e: SubmitEvent) {
    e.preventDefault();
    // the submit stays enabled while it signs in (kit/Act busy): a second press while busy sends nothing
    if (busy) return;
    busy = true;
    error = '';
    linkExpired = false;
    try {
      await signInWith(token);
      location.reload();
    } catch (err) {
      error = (err as Error)?.message || String(err);
      busy = false;
    }
  }
</script>

<svelte:window onhashchange={() => { hash = location.hash; }} />

<main class="signin" data-testid="sign-in">
  <h1 class="signin-t"><svg class="logo-mark" width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 6 5 12l5 6"/><path d="M14 6l5 6-5 6"/><circle cx="12" cy="12" r="1.9" fill="currentColor" stroke="none"/></svg>Pacto</h1>
  {#if linkNotice}<p class="signin-err" role="alert" data-testid="sign-in-link-notice">{linkNotice}</p>{/if}
  {#if s?.login !== false}<a class="btn primary" href={loginUrl(hash || '#/')}>Sign in with {s?.loginName || 'OIDC'}</a>{/if}
  {#if s?.tokenLogin}
    <form class="signin-token" onsubmit={signInWithToken} data-testid="token-sign-in" use:form={v}>
      <label for="signin-token">Kubernetes token</label>
      <input id="signin-token" data-field="token" type="password" autocomplete="off" spellcheck="false" bind:value={token} required aria-describedby="signin-token-hint" />
      <p id="signin-token-hint" class="more">For a ServiceAccount, run <code>kubectl create token &lt;service-account&gt; -n &lt;namespace&gt; --audience pacto-dashboard</code>. A ServiceAccount reads the fleet only. For yourself, use the token your cluster's provider gives kubectl. <a href={tokenDocs()} target="_blank" rel="noopener noreferrer">How to get a token</a></p>
      <Act action="local" type="submit" class="btn" {busy}>Sign in with a token</Act>
      {#if linkExpired}<p class="signin-err" role="alert" data-testid="sign-in-link-expired">link expired, run the command again</p>{/if}
      {#if error}<p class="signin-err" role="alert">{error}</p>{/if}
    </form>
  {/if}
</main>

<style>
  .signin { min-height: 70vh; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--sp-5); padding: var(--sp-4); }
  .signin-t { display: flex; align-items: center; gap: var(--sp-3); margin: 0; font-family: var(--font-display); font-size: var(--text-3xl); }
  .signin-t svg { color: var(--c-accent); }
  .signin-token { display: flex; flex-direction: column; gap: var(--sp-2); width: min(24rem, 100%); }
  .signin-token p { margin: 0; }
  .signin-token code { overflow-wrap: anywhere; }
  .signin-err { color: var(--c-err); margin: 0; }
</style>
