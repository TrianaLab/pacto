<script lang="ts">
  // The approved mockup's shell (452-post-C-dashboard.approved-2026-11-27.html, lines 1845-2004), markup character for
  // character apart from Svelte syntax; frame.test.ts holds it to frame.fixture.html. The frame's own behaviour (theme,
  // sidebar collapse, the phone drawer, Start here, Live, the keyboard shortcuts, the dialog focus trap) is ported from the
  // mockup's top-level handlers. Figures arrive as props from the data layer; a figure it cannot answer is left out.
  import type { Snippet } from 'svelte';
  import { ui, prompts, copyText, openSearch, closeSearch, closeDialog, openDialog, navKey, pathOf, toast, type AgentTool, type PromptSpec } from './ui.svelte.ts';
  import Dialog from './Dialog.svelte';
  import Palette from './Palette.svelte';
  import ShortcutsDialog from './ShortcutsDialog.svelte';
  import ConnectDialog from './ConnectDialog.svelte';
  import AgentsDialog from './AgentsDialog.svelte';
  import PromptDialog from './PromptDialog.svelte';
  import CodeDialog from './CodeDialog.svelte';
  import ActionConfirm from './kit/ActionConfirm.svelte';
  import ToastAct from './kit/ToastAct.svelte';
  import UpdBar from './UpdBar.svelte';
  import { api } from '../lib/api.ts';
  import { session, hostSignsIn, signIn } from '../lib/session.svelte.ts';
  import { live } from '../lib/live.svelte.ts';
  import { agtFor, pageSpec, promptOf } from './kit/prompts.ts';

  type Props = {
    version?: string;
    user?: { email: string; name: string } | null;
    level?: string;
    portal?: { name: string; host: string } | null;
    attention?: number | null;
    inbox?: number | null;
    sources?: { current: number; total: number } | null;
    paused?: boolean;
    overview?: boolean;
    agents?: () => { tools: AgentTool[]; page?: PromptSpec };
    home?: Snippet;
    children?: Snippet;
  };
  let {
    version = '', user = null, level = '', portal = null, attention = null, inbox = null, sources = null,
    paused = $bindable(new URLSearchParams(location.search).get('live') === '0'), overview = false,
    agents = () => ({ tools: agtFor(pathOf().split('/').filter(Boolean)), page: promptOf(pageSpec()) }), home, children,
  }: Props = $props();

  // The browser demo's controls (its guided tours) have a place in the shell: a host that sets __pactoDemoSlot is handed
  // the slot inside Start here, and the strip that takes its place once Start here is dismissed, as each mounts. Rendered
  // from the first paint, so the controls the host fills in later never push the page down.
  const demoHost = (window as unknown as { __pactoDemoSlot?: (el: HTMLElement, where: string) => void }).__pactoDemoSlot;
  const demoSlot = (el: HTMLElement, where: string) => { demoHost?.(el, where); };
  let path = $state(pathOf());
  const current = $derived(overview ? 'home' : navKey(path));

  // Theme: dark unless the reader chose light (public/theme.js applies it before first paint); ?theme= overrides it.
  let theme = $state(document.documentElement.dataset.theme === 'light' ? 'light' : 'dark');
  const qTheme = new URLSearchParams(location.search).get('theme');
  if (qTheme === 'light' || qTheme === 'dark') theme = qTheme;
  $effect(() => {
    document.documentElement.dataset.theme = theme;
  });
  function toggleTheme() {
    theme = theme === 'light' ? 'dark' : 'light';
    localStorage.setItem('pacto-theme', theme);
  }

  // Sidebar collapses to icons: remembered, collapsed by default below 1180px, "[" toggles it.
  const saved = localStorage.getItem('pacto-nav');
  let navC = $state(saved ? saved === 'c' : innerWidth < 1180);
  function setNavC(c: boolean) {
    navC = c;
    localStorage.setItem('pacto-nav', c ? 'c' : 'e');
  }
  let navOpen = $state(false);
  let hint = $state(!localStorage.getItem('pacto-hint-scope'));

  $effect(() => {
    document.body.classList.toggle('nav-c', navC);
    document.body.classList.toggle('nav-open', navOpen);
    document.body.classList.toggle('ov', overview);
  });

  // a switch of person (the browser demo's Switch person, at the foot of the phone's drawer) closes the drawer it was in
  $effect(() => { const close = () => { navOpen = false; }; window.addEventListener('pacto:identity', close); return () => window.removeEventListener('pacto:identity', close); });
  function onhash() {
    path = pathOf();
    navOpen = false;
    // a link inside a panel navigates: the panel closes
    if (ui.dialog) ui.dialog = null;
  }

  const typing = () => {
    const a = document.activeElement as HTMLElement | null;
    return !!a && (/INPUT|TEXTAREA|SELECT/.test(a.tagName) || a.isContentEditable);
  };
  let gPrefix = 0;
  function onkeydown(e: KeyboardEvent) {
    // focus stays inside an open dialog, palette, drill or drawer; Escape closes the dialog or the palette
    const d = document.querySelector('#dlg-root .dlg, #search .spal, .drill, .drawer');
    if (d) {
      if (e.key === 'Tab') {
        const f = [...d.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input, select, textarea, [tabindex="0"]')].filter((x) => x.offsetParent);
        if (f.length) {
          const i = f.indexOf(document.activeElement as HTMLElement);
          if (e.shiftKey && i <= 0) { e.preventDefault(); f.at(-1)!.focus(); } else if (!e.shiftKey && i === f.length - 1) { e.preventDefault(); f[0].focus(); }
        }
      }
      if (e.key === 'Escape' && ui.dialog && !(e.target as Element | null)?.closest?.('[aria-expanded="true"][aria-haspopup], [role=combobox][aria-expanded="true"]')) { e.preventDefault(); e.stopImmediatePropagation(); closeDialog(); return; }
      if (e.key === 'Escape' && ui.palette) { e.preventDefault(); e.stopImmediatePropagation(); closeSearch(); return; }
    }
    if ((e.key === 'k' || e.key === 'K') && (e.metaKey || e.ctrlKey)) { e.preventDefault(); e.stopImmediatePropagation(); openSearch(); return; }
    // Escape on a drawer navigates to its close link, from a field in it too, unless it closes an open list inside it first
    // (a dropdown's own Escape)
    if (e.key === 'Escape' && !(e.target as Element | null)?.closest?.('[aria-expanded="true"][aria-haspopup], [role=combobox][aria-expanded="true"]')) {
      const a = document.querySelector<HTMLAnchorElement>('.drawer header a');
      if (a) { location.hash = a.getAttribute('href') ?? '#/'; return; }
    }
    if (typing()) return;
    if (e.key === '/') { e.preventDefault(); e.stopImmediatePropagation(); openSearch(); return; }
    if (e.key === '?') { e.preventDefault(); openDialog({ kind: 'help' }); return; }
    if (e.key === '[' && !e.metaKey && !e.ctrlKey && !e.altKey && innerWidth >= 1024) { e.preventDefault(); setNavC(!navC); return; }
    if (e.key === 'a' && !e.metaKey && !e.ctrlKey && !e.altKey && !ui.dialog && !ui.palette) {
      const a = document.activeElement as HTMLElement | null;
      const host = a?.closest('.mq-i, .prob-row, .dcard, .ap-row, li, .actions, .banner, .empty, section');
      const b = (a?.matches('[data-ap-prev]') ? a : null) ?? host?.querySelector<HTMLElement>('[data-ap-prev]');
      const s = (b && prompts.get(b.dataset.apPrev ?? '')) || agents().page;
      if (s) { e.preventDefault(); copyText(s.text); }
      return;
    }
    if (e.key === 'g') { gPrefix = Date.now(); return; }
    if (Date.now() - gPrefix < 1200 && 'mof'.includes(e.key)) { location.hash = ({ m: '#/?scope=me', o: '#/', f: '#/feed' } as Record<string, string>)[e.key]; gPrefix = 0; return; }
    // on Home with your team (me-mode) j and k walk the queue beside the map, from its highlighted item, as the mockup's do
    if ((e.key === 'j' || e.key === 'k') && document.body.classList.contains('me-mode') && !ui.drill) {
      const L = [...document.querySelectorAll<HTMLElement>('#me-queue .mq-main')];
      if (!L.length) return;
      e.preventDefault();
      const c = L.indexOf((document.activeElement as HTMLElement | null)?.closest?.<HTMLElement>('.mq-main') as HTMLElement);
      const on = L.findIndex((x) => x.closest('.mq-on'));
      L[c < 0 ? (e.key === 'j' ? Math.max(0, on) : L.length - 1) : Math.max(0, Math.min(L.length - 1, c + (e.key === 'j' ? 1 : -1)))].focus();
      return;
    }
    if (e.key === 'j' || e.key === 'k') {
      const rows = [...document.querySelectorAll<HTMLElement>('.prob-row')];
      if (!rows.length) return;
      const i = rows.indexOf(document.activeElement as HTMLElement);
      rows[Math.max(0, Math.min(rows.length - 1, i + (e.key === 'j' ? 1 : -1)))].focus();
    }
  }
  function onclick(e: MouseEvent) {
    const t = e.target as HTMLElement;
    if (t.closest('[data-dclose]')) closeDialog();
    if (t.closest('[data-sclose]')) closeSearch();
    if (t.closest('[data-connect]')) { e.preventDefault(); openDialog({ kind: 'connect' }); return; }
    if (t.closest('[data-agents]')) { e.preventDefault(); openDialog({ kind: 'agents', ...agents() }); return; }
    const c = t.closest<HTMLElement>('.drawer-bg[data-close]');
    if (c) location.hash = c.dataset.close ?? '#/';
  }
  // Sign out ends the session (POST /auth/logout) and goes to the identity provider's logout page when it names one
  async function signOut() {
    // a host that signs people in itself (the browser demo) switches who you are: there is no session to end
    if (hostSignsIn()) { signIn(location.hash); return; }
    try { const next = await api.signOut(); if (/^https?:\/\//i.test(next)) location.assign(next); else location.reload(); }
    catch (e) { toast(`Signing out failed: ${(e as Error)?.message || e}`); }
  }
</script>

<svelte:window onhashchange={onhash} onkeydowncapture={onkeydown} onclickcapture={onclick} />

<a class="skip" href="#main">Skip to content</a>
<div id="shell-wrap" inert={ui.dialog != null || ui.palette || ui.drill}>
<header class="topbar">
  <button class="icon-btn menu-btn" id="menu-btn" data-tour="menu" aria-label="Open navigation" aria-controls="side" aria-expanded={navOpen} onclick={() => (navOpen = !navOpen)}><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 7h16M4 12h16M4 17h16"/></svg></button>
  <a class="logo" href="#/"><svg class="logo-mark" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 6 5 12l5 6"/><path d="M14 6l5 6-5 6"/><circle cx="12" cy="12" r="1.9" fill="currentColor" stroke="none"/></svg>Pacto {#if version}<span class="ver">v{version}</span>{/if}</a>
  <button class="top-search" id="top-search" type="button" title="Search or run a command (Ctrl K)" onclick={openSearch}><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg><span>Search or run a command…</span><kbd>Ctrl K</kbd></button>
  <div class="top-r">
    <button class="btn live" id="live-toggle" type="button" aria-pressed={!paused} title="Live data: the page follows what Pacto observes. Press to pause or resume." onclick={() => (paused = !paused)}>{paused ? 'Paused' : 'Live'}</button>
    <button class="btn connect" id="connect-btn" type="button" title="What an agent can do on this page, and how to connect one" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'agents', ...agents() })}><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M9 7V3M15 7V3M7 7h10v4a5 5 0 0 1-10 0zM12 16v5"/></svg><span>Agents</span></button>
    <button class="icon-btn" id="theme" aria-label="Switch to {theme === 'light' ? 'dark' : 'light'} theme" onclick={toggleTheme}><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 13A9 9 0 1 1 11 3a7 7 0 0 0 10 10z"/></svg></button>
    {#if user}<span class="who" title="Signed in as {user.email} through the cluster's OIDC; reads are scoped to what {user.name} can list"><i>{user.name.slice(0, 1).toUpperCase()}</i><span>{user.email}</span></span>{/if}
  </div>
</header>
<div id="ctx" role="region" aria-label="Selection" aria-live="polite" hidden></div>
<div class="shell">
  <nav class="side" id="side" aria-label="Dashboard">
    <button type="button" class="side-col side-top" id="nav-col" aria-controls="side" aria-expanded={!navC} title="{navC ? 'Expand' : 'Collapse'} the sidebar ( [ )" data-tip={navC ? 'Expand the sidebar' : ''} onclick={() => setNavC(!navC)}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16M15 10l-2 2 2 2"/></svg><span class="nl">{navC ? 'Expand the sidebar' : 'Collapse'}</span></button>
    <a data-tip="Home" href="#/" data-route="home" aria-current={current === 'home' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 11 12 4l9 7v9H3z"/></svg><span class="nl">Home</span>{#if attention != null}<span class="count" id="nav-att" title="Errors and warnings in the attention list"><span class="visually-hidden">{', '}</span>{attention}</span>{/if}</a>
    <a data-tip="Build" href="#/build" data-route="build" aria-current={current === 'build' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="13" width="8" height="8" rx="1"/><rect x="13" y="13" width="8" height="8" rx="1"/><rect x="8" y="3" width="8" height="8" rx="1"/></svg><span class="nl">Build</span></a>
    <a data-tip="Offerings" href="#/offerings" data-route="offerings" aria-current={current === 'offerings' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m12 3 9 5-9 5-9-5z"/><path d="m3 13 9 5 9-5"/></svg><span class="nl">Offerings</span></a>
    <a data-tip="Delivery" href="#/delivery" data-route="delivery" aria-current={current === 'delivery' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 21h18V4h-4v5h-5v5H7v4H3z"/></svg><span class="nl">Delivery</span>{#if inbox != null}<span class="count n" id="nav-inbox" aria-label="{inbox} decisions waiting">{inbox}</span>{/if}</a>
    <a data-tip="Metrics" href="#/metrics" data-route="metrics" aria-current={current === 'metrics' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/></svg><span class="nl">Metrics</span></a>
    <div class="side-bot">
      <a data-tip="Data sources" href="#/sources" data-route="sources" aria-current={current === 'sources' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/></svg><span class="nl">Data sources</span>{#if sources}<span class="frac" title="Data sources that answered in the last window">{sources.current} of {sources.total}</span><span class="visually-hidden">{' current'}</span>{/if}</a>
      <a data-tip="Audit log" href="#/audit" data-route="audit" aria-current={current === 'audit' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M9 6h11M9 12h11M9 18h11"/><path d="m3 6 1.5 1.5L7 5M3 12h3M3 18h3"/></svg><span class="nl">Audit log</span></a>
      <a data-tip="Settings" href="#/settings" data-route="settings" aria-current={current === 'settings' ? 'page' : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg><span class="nl">Settings</span></a>
    </div>
    <div class="side-foot">
      {#if user}<span class="prof side-mob">Signed in as <b>{user.email}</b></span>{/if}
      {#if user && session.data?.mode === 'shared'}<button type="button" class="apv" data-signout="1" data-tour="switch-person" onclick={signOut}>{hostSignsIn() ? 'Switch person' : 'Sign out'}</button>{/if}
      <button type="button" class="apv side-mob" data-theme-toggle="1" onclick={toggleTheme}>Switch theme</button>
      {#if level}<a class="prof" id="prof-level" href="#/settings?q=level" title="How much Pacto writes: observe, govern or platform; change it in Settings">Level <b>{level}</b></a>{/if}
      {#if portal}<span class="prof" title="{portal.name} at {portal.host} was detected; entity pages link to it">Portal <b>{portal.name}</b></span>{/if}
    </div>
  </nav>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" id="scrim" hidden={!navOpen} onclick={() => (navOpen = false)}></div>
  <main id="main" tabindex="-1">
  <nav id="hint" class="hint" aria-label="Start here" hidden={!hint}><b>Start here</b><ol><li><a href="#/">Home</a> lists what needs you and groups the fleet by domain, team or cluster</li><li><a href="#/build">Build</a> is where you create offerings, golden paths, environments and gates; teams request from Offerings</li><li><b>Showing</b> on Home, Delivery and Metrics filters by team; <b>Waiting for you</b> stays on top of Home</li></ol>{#if demoHost}<span class="demo-slot" data-demo-slot="hint" use:demoSlot={'hint'}></span>{/if}<button type="button" class="btn sm" id="hint-x" onclick={() => { localStorage.setItem('pacto-hint-scope', '1'); hint = false; }}>Got it</button></nav>
  {#if demoHost && !hint}<nav id="pacto-demo-band" class="hint" aria-label="Demo" data-demo-slot="band" use:demoSlot={'band'}></nav>{/if}
  <UpdBar />
    <section class="view" class:on={overview} id="v-overview" data-view="overview">{@render home?.()}</section>
    <section class="view" class:on={!overview} id="v-app" data-view="app"><div class="page" id="app">{@render children?.()}</div></section>

  </main>
</div>
</div>
<div id="dlg-root">{#if ui.dialog}{@const d = ui.dialog}
  {#if d.kind === 'help'}<ShortcutsDialog />
  {:else if d.kind === 'connect'}<ConnectDialog />
  {:else if d.kind === 'agents'}<AgentsDialog tools={d.tools} page={d.page} />
  {:else if d.kind === 'prompt'}<PromptDialog spec={d.spec} />
  {:else if d.kind === 'code'}<CodeDialog code={d.code} file={d.file ?? 0} />
  {:else if d.kind === 'act'}<ActionConfirm id={d.id} plan={d.plan} />
  {:else}<Dialog label={d.label} slide={d.slide}>{@render d.body()}</Dialog>{/if}
{/if}</div><div id="search">{#if ui.palette}<Palette />{/if}</div>
<div role="region" aria-label="Notifications"><div id="toast" hidden={!ui.toast && !ui.act} role="status">{#if ui.act}<ToastAct msg={ui.act.msg} id={ui.act.id} />{:else}{ui.toast}{/if}</div></div>
<div id="live-sum" class="visually-hidden" aria-live="polite" role="status">{live.announced}</div>
