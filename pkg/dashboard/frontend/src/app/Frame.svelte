<script lang="ts">
  // The shell; frame.test.ts holds its markup, character for character apart from Svelte syntax, to frame.fixture.html. The frame's own behaviour (the
  // grouped sidebar, the User menu, theme, sidebar collapse, the phone drawer, the keyboard shortcuts, the dialog focus trap) lives here. Figures arrive
  // as props from the data layer; a figure it cannot answer is left out.
  import { personHref } from './data/shell/identity.ts';
  import { tick, type Snippet } from 'svelte';
  import { hostPeople } from './data/approvalRule.ts';
  import { setTheme } from '../lib/theme.ts';
  import { bootParam } from './data/bootParam.ts';
  import { sharedMode, frame } from './data/frame.svelte.ts';
  import { wordOf as levelSaid } from './data/states.ts';
  import Waiting, { booting } from './kit/Waiting.svelte';
  import { humanText } from './kit/human.ts';
  // R14-33: the platform's command key (⌘ K on Apple devices, Ctrl K elsewhere)
  import { modKey, isApple } from './kit/words.ts';
  import { ui, nav, prompts, palette, copyText, openSearch, closeSearch, closeDialog, openDialog, navKey, pathOf, toast, toastLive, clearToast, nextAction, themeOf, THEME_KEY, type AgentTool, type PromptSpec, type SignInReq } from './ui.svelte.ts';
  import Dialog from './Dialog.svelte';
  import { leaveAsk, preloadArea } from './router.ts';
  import { builderHref, builderNavPath, isBuilderHash } from './kit/doors.ts';
  // the palette loads when it opens (Ctrl K, the search box): it stays out of the first load's budget
  const Palette = () => import('./Palette.svelte');
  // the dialogs load when they open, each through the one chunk read (kit/Chunk.svelte), so a file that does not arrive says so
  const LAZY = { help: () => import('./ShortcutsDialog.svelte'), connect: () => import('./ConnectDialog.svelte'), agents: () => import('./AgentsDialog.svelte'), code: () => import('./CodeDialog.svelte'), act: () => import('./kit/ActionConfirm.svelte'), signin: () => import('./SignInDialog.svelte'), glossary: () => import('./GlossaryDialog.svelte') };
  import Chunk from './kit/Chunk.svelte';
  import FactFig from './kit/FactFig.svelte';
  import type { FactKnown } from './data/fact.svelte.ts';
  import PromptDialog from './PromptDialog.svelte';
  import ToastAct from './kit/ToastAct.svelte';
  import Act from './kit/Act.svelte';
  import UpdBar from './UpdBar.svelte';
  import { shortcutAllowed } from '../lib/live.svelte.ts';
  import { signOut as endSession } from './data/shell/session.ts';
  import { session, hostSignsIn, signIn, actor } from '../lib/session.svelte.ts';
  import { AGENTS_PROPOSE } from './kit/words.ts';
  import { confirmWant, may, canAct, ownWant, MINE, viewOnlyFor } from './kit/acting.ts';
  import { doorHref } from './kit/scope.ts';
  import { live } from '../lib/live.svelte.ts';

  type Props = {
    version?: string;
    // undefined while the session has not answered: the top bar shows a neutral placeholder, never Menu or ? (cold test 5 M9)
    user?: { email: string; name: string } | null;
    level?: string;
    attention?: FactKnown | null;
    // the scope the attention count is for, in words ('the payments team')
    attLabel?: string;
    // what the count's last change added and removed, in words (cold test 16 C14), on the badge's title and its label
    attChange?: string;
    sources?: { current: number; total: number; down?: number } | null;
    overview?: boolean;
    agents?: () => { tools: AgentTool[]; page?: PromptSpec };
    home?: Snippet;
    children?: Snippet;
  };
  let {
    version = '', user, level = '', attention = null, attLabel = '', attChange = '', sources = null, overview = false,
    agents = () => (P ? { tools: P.agtFor(pathOf().split('/').filter(Boolean)), page: P.promptOf(P.pageSpec()) } : { tools: [] }), home, children,
  }: Props = $props();
  // the agent prompts load after the first paint (the first-load budget, TestFirstLoadBudget), before anyone can ask for one
  let P: typeof import('./kit/prompts.ts') | null = null;
  const loadPrompts = () => import('./kit/prompts.ts').then((m) => (P = m));
  $effect(() => { void loadPrompts(); });

  // R5-39: the sidebar reads the one address state every page reads (nav.hash), never a copy that lags behind it, so the
  // section marked is the page loading, never Home while another route loads
  const path = $derived((void nav.hash, pathOf()));
  // an agent's session: the Acting as badge stays in the top bar and no control a person alone may use is enabled
  const agent = $derived(actor().agent);
  // R14-01 (RC85): who is signed in while it reads says Loading once; once Pacto stopped answering (frame.unreachable) and
  // this tab never read a person, the menu is the plain Menu, never a skeleton that waits for ever
  const who = $derived(user === undefined && frame.unreachable ? null : user);
  // the guard loads with an agent's session only (the first-load budget, server_test.go): a person's never carries it,
  // and the server refuses an agent's person-only writes on its own while it loads
  $effect(() => { if (!agent) return; let off: (() => void) | undefined, gone = false; void import('./kit/agentGuard.ts').then((m) => { if (!gone) off = m.installAgentGuard(document.body); }); return () => { gone = true; off?.(); }; });
  // R18-34: the new-service builder is the New service door's page, not Build's: its sidebar item is the one marked
  // audit r3 W33 (RC25): a door that names its origin (from=offerings) keeps that section marked, so the builder opened from
  // Offerings never marks New service
  const current = $derived(!path.split('/').filter(Boolean).length ? 'home' : (/^\/?build\/(service|new)\/?$/.test(path) || isBuilderHash(location.hash)) ? (void path, ((o) => (o ? navKey(o) : 'new-service'))(builderNavPath(location.hash))) : navKey(path));
  // the sidebar marks the section a page sits in (cold test 2, M8): page on the section's own page, true on a page inside
  // it (a service under Home, a Stage under Delivery), drawn apart so Home never reads as the page you are on
  const atRoot = $derived((() => { const g = path.split('/').filter(Boolean); return !g.length || (g.length === 1 && g[0] === current) || current === 'new-service'; })());
  // R10-14 (RC02): the New service door's one permission result (a create on the reader's own team's objects)
  const newSvc = $derived((void session.data, void session.loaded, canAct(MINE, 'fleetCreateServiceAccept', 'a new service')));
  const cur = (k: string) => (current !== k ? undefined : atRoot ? 'page' : 'true');

  // Theme (ui.svelte.ts themeOf, flow audit M1): the person's choice, else the system's setting, followed live until
  // they pick; public/host.js applied the same rule before first paint.
  const os = matchMedia?.('(prefers-color-scheme: dark)');
  let theme = $state(themeOf(localStorage.getItem(THEME_KEY), bootParam('theme'), document.documentElement.dataset.theme === 'dark'));
  $effect(() => setTheme(theme));
  // #706 M6: the builder's chunk loads ahead, from a door to it (hover or focus) and once the first page is idle
  const buildDoor = (e: Event) => { if ((e.target as Element | null)?.closest?.('a[href^="#/build"]')) preloadArea('build'); };
  $effect(() => { const idle = (globalThis as { requestIdleCallback?: (f: () => void) => number }).requestIdleCallback; const id = idle ? idle(() => preloadArea('build')) : setTimeout(() => preloadArea('build'), 2000); return () => { if (!idle) clearTimeout(id); }; });
  $effect(() => {
    if (!os?.addEventListener) return;
    const f = (e: MediaQueryListEvent) => { if (!localStorage.getItem(THEME_KEY)) theme = e.matches ? 'dark' : 'light'; };
    os.addEventListener('change', f);
    return () => os.removeEventListener('change', f);
  });
  // the palette's Switch theme
  $effect(() => { const t = () => toggleTheme(); window.addEventListener('pacto:theme', t); return () => window.removeEventListener('pacto:theme', t); });
  function toggleTheme() {
    theme = theme === 'light' ? 'dark' : 'light';
    localStorage.setItem(THEME_KEY, theme);
  }

  // Sidebar collapses to icons: remembered, collapsed by default below 1180px, "[" toggles it.
  const navPref = () => { const s = localStorage.getItem('pacto-nav'); return s ? s === 'c' : innerWidth < 1180; };
  let navC = $state(navPref());
  // R10-35 (RC74): the sidebar folds only on the person's own toggle ("[" or its button), on every page the builder
  // included: opening a page never collapses it without asking, and their choice is the one session state every route reads
  $effect(() => { void nav.hash; navC = navPref(); });
  function setNavC(c: boolean) {
    navC = c;
    localStorage.setItem('pacto-nav', c ? 'c' : 'e');
  }
  let navOpen = $state(false);
  // the User menu: who you are, Switch person, Theme, Pacto mode, Connect an agent, Glossary and Sign out
  let menuOpen = $state(false);
  // the toast's band in the top bar, between the search and the menu on the right; below the bar where it has no room
  let topEl = $state<HTMLElement>(), band = $state(''), below = $state(false), searchL = 0;
  $effect(() => {
    const t = topEl; if (!t) return;
    const fit = () => { const s = t.querySelector('#top-search')?.getBoundingClientRect(), r = t.querySelector('.top-r')?.getBoundingClientRect(); if (!s || !r) return; searchL = Math.round(s.left); below = r.left - s.right - 24 < 300; band = `--toast-l: ${Math.round(s.right + 12)}px; --toast-r: ${Math.round(innerWidth - r.left + 12)}px`; };
    const ro = new ResizeObserver(fit); ro.observe(t); for (const x of t.children) ro.observe(x); fit();
    return () => ro.disconnect();
  });
  const toastOn = $derived(toastLive() || !!ui.act);
  // cold test 15 M2: a toast that wraps taller than the top bar would cover the person's menu, so it stands below the bar;
  // one that fits on the bar stays there, clear of the builder's drawing (cold test 5 C8). Measured in the band each time
  // its words change; one that wraps in the band first takes the search's place too, for as long as it shows, so a narrow
  // window keeps it on the bar instead of over the page
  let toastEl = $state<HTMLElement>(), tall = $state(false), toastTop = $state(''), toastWide = $state(''), toastAlt = $state(''), toastClamp = $state(false), toastBar = $state(false), placing = $state(false); // placing: it stands nowhere until its place is chosen, so it never flashes over a control
  // whether an enabled control outside the toast and the top bar lies under the toast's box
  // (bar: the top bar's own controls count too: a toast in the bar's band never lies over its search, a badge or the menu,
  // RC39 from W31)
  const covers = (t: HTMLElement, bar = false) => { const r = t.getBoundingClientRect(); return [...document.querySelectorAll<HTMLElement>('button, a[href], input, select, textarea, summary, [role=button], [role=tab]')].some((x) => { if (t.contains(x) || (!bar && x.closest('header.topbar')) || x.closest('[inert]') || (x as HTMLButtonElement).disabled) return false; const b = x.getBoundingClientRect(); return b.width > 0 && b.height > 0 && b.left < r.right - 2 && b.right > r.left + 2 && b.top < r.bottom - 2 && b.bottom > r.top + 2; }); };
  $effect(() => {
    void ui.toast; void ui.act; void band; const el = toastEl, t = topEl;
    if (!el || !t || !toastOn) return;
    tall = false; toastTop = ''; toastWide = ''; toastClamp = false; toastBar = false; placing = true;
    // one line (about 50 px) fits the 56 px bar when centred in it, so its foot never crosses the bar's edge onto the page
    // below; a second line does not fit and stands below the bar
    void tick().then(async () => {
      let room = t.offsetHeight - el.offsetHeight;
      if (room < 0 && searchL) { toastWide = `--toast-l: ${searchL}px`; await tick(); room = t.offsetHeight - el.offsetHeight; }
      // still taller than the bar: its words take one line there (the whole sentence in its title; the page says it too)
      // before it would stand over the page, where it covers what the reader presses
      if (room < 0) { toastClamp = true; await tick(); room = t.offsetHeight - el.offsetHeight; }
      tall = room < 0 || covers(el, true); if (tall) toastWide = '';
      toastTop = tall ? '' : `--toast-t: ${Math.floor(room / 2)}px`;
      // a toast below the bar never stands over a control the reader could press (it swallowed the side panel's Ask for
      // access): it tries the bottom left, then the top under the bar, and keeps the first place that covers none
      toastAlt = ''; await tick();
      // below the bar a toast would stand over the page, where controls come and go under it (a fold opened later): it takes
      // the search's place on the bar instead, one line, as long as it shows; with no search on the bar (a phone) it tries
      // the bottom left, then the top under the bar, and keeps the first place that covers no control
      if ((below || tall) && searchL) { toastBar = true; toastWide = `--toast-l: ${searchL}px`; toastClamp = true; await tick(); toastTop = `--toast-t: ${Math.max(0, Math.floor((t.offsetHeight - el.offsetHeight) / 2))}px`; }
      else if (below || tall) for (const alt of ['left', 'top']) { if (!covers(el)) break; toastAlt = alt; await tick(); }
      placing = false;
    });
  });
  // a toast closes as soon as what it is about changes
  $effect(() => { if (ui.toast && !toastLive()) clearToast(); });
  // the people a host that signs people in itself (the browser demo) offers to switch to: [id, name, who they are]
  // (the one people directory: the approvers a request names come from it too, data/approvalRule.ts). The menu shows
  // each one's role as a visible line (flow audit B7): the part of who they are before its first ';'
  // R9-37 (RC74): the people and who the tab acts as are one session record, re-read whenever the menu opens and after
  // the engine starts, recovers or switches person, so the menu never draws an empty Switch person over a list it has
  let hostRead = $state(0);
  $effect(() => {
    const again = () => hostRead++;
    for (const e of ['pacto:identity', 'pacto:recovered', 'pacto:refresh']) addEventListener(e, again);
    return () => { for (const e of ['pacto:identity', 'pacto:recovered', 'pacto:refresh']) removeEventListener(e, again); };
  });
  const people = () => (void hostRead, void menuOpen, hostPeople());
  // the Data sources item names how many data sources did not answer, in its own label and its dot's title
  const srcDown = $derived(sources?.down ? `${sources.down === 1 ? 'one data source' : `${sources.down} data sources`} did not answer` : '');
  const actingAs = () => (void hostRead, void menuOpen, (window as unknown as { __pactoAs?: string }).__pactoAs ?? '');
  function setPerson(id: string) {
    menuOpen = false;
    const set = (window as unknown as { __pactoSetPersona?: (n: string, fresh: boolean) => Promise<string> }).__pactoSetPersona;
    if (set) void set(id, false).then((err) => err && toast(`Switching person failed: ${err}`));
  }
  // the simulated sign-in of a host that signs people in itself (the browser demo's pacto:signin): a publish asked from a
  // dialog or drawer signs in inside it (cold test 5 C10); any other, in the shared dialog (SignInDialog)
  $effect(() => {
    const f = (e: Event) => {
      const req = (e as CustomEvent<SignInReq>).detail;
      // the dialog or drawer of the control that asked; a control a busy publish disabled lost focus, so the open one on top
      const host = req.done ? req.from?.closest<HTMLElement>('[role=dialog]') ?? [...document.querySelectorAll<HTMLElement>('[role=dialog][aria-modal=true]')].at(-1) : null;
      if (host) ui.signin = { req, host }; else openDialog({ kind: 'signin', req, under: ui.dialog });
    };
    window.addEventListener('pacto:signin', f);
    return () => window.removeEventListener('pacto:signin', f);
  });
  const openAgents = async () => { menuOpen = false; if (!P) await loadPrompts(); openDialog({ kind: 'agents', ...agents() }); };
  const openGlossary = (term = '') => { menuOpen = false; openDialog({ kind: 'glossary', term }); };
  // #/?glossary=<term> (the old #/glossary lands there) opens the Glossary over the page (flow audit C12): the address
  // keeps ?glossary= while it is open, so it can be shared, and GlossaryDialog takes it out when it closes
  function glossaryFromAddress() {
    const sp = new URLSearchParams(location.hash.split('?')[1] ?? '');
    if (!sp.has('glossary') || ui.dialog?.kind === 'glossary') return;
    const term = sp.get('glossary') ?? '';
    // after the address change is handled (an old #/glossary redirects first, and the page it redraws closes any open
    // dialog in the same turn): ponytail, a timeout, as Declare does
    setTimeout(() => openGlossary(term === '1' ? '' : term));
  }
  $effect(() => { glossaryFromAddress(); });
  $effect(() => {
    if (!menuOpen) return;
    queueMicrotask(() => document.querySelector<HTMLElement>('#user-menu [role=menuitem]')?.focus());
    const out = (e: MouseEvent) => { if (!(e.target as Element | null)?.closest?.('#user-menu, #user-btn')) menuOpen = false; };
    document.addEventListener('click', out, true);
    return () => document.removeEventListener('click', out, true);
  });
  // R6-20 (RC32): every link to a Home lens, on every page and dialog whoever drew it, opens through the one door rule
  // (kit/scope.ts doorHref): the lens keeps the reader's scope, so a Security link and the palette's Security land on the
  // same page state. The link's own address is set before the browser follows it (a new tab gets it too).
  $effect(() => {
    const door = (e: MouseEvent) => {
      const a = (e.target as Element | null)?.closest?.('a[href^="#/?"]') as HTMLAnchorElement | null;
      const h = a?.getAttribute('href');
      if (a && h && /[?&]lens=/.test(h)) { const to = doorHref(h); if (to !== h) a.setAttribute('href', to); }
    };
    document.addEventListener('click', door, true);
    document.addEventListener('auxclick', door, true);
    return () => { document.removeEventListener('click', door, true); document.removeEventListener('auxclick', door, true); };
  });
  function onmenukey(e: KeyboardEvent) {
    const items = [...document.querySelectorAll<HTMLElement>('#user-menu [role=menuitem]')];
    const i = items.indexOf(document.activeElement as HTMLElement);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); items[(i + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length]?.focus(); }
  }

  $effect(() => {
    document.body.classList.toggle('nav-c', navC);
    document.body.classList.toggle('nav-open', navOpen);
    document.body.classList.toggle('ov', overview);
  });

  // a switch of person (the browser demo's Switch person, at the foot of the phone's drawer) closes the drawer it was in
  $effect(() => { const close = () => { navOpen = false; }; window.addEventListener('pacto:identity', close); return () => window.removeEventListener('pacto:identity', close); });
  function onhash() {
    navOpen = false;
    menuOpen = false;
    // a link inside a panel navigates: the panel closes
    if (ui.dialog) ui.dialog = null;
    glossaryFromAddress();
  }

  // a single-key shortcut never fires from a field: what the key was typed into, or what holds focus, takes text
  let gPrefix = 0;
  // Escape closes the topmost layer only: nothing under it hears the key, and whatever reads the page (the demo story)
  // learns a layer was dismissed, so it never takes the closing for an undo of what opened it
  function escaped(e: KeyboardEvent) { e.preventDefault(); e.stopImmediatePropagation(); window.dispatchEvent(new Event('pacto:layer-escaped')); }
  function onkeydown(e: KeyboardEvent) {
    // R5-36 (RC66): the phone's navigation drawer is an overlay like any other: Escape closes it and focus returns to its toggle
    if (navOpen && e.key === 'Escape') { escaped(e); navOpen = false; document.getElementById('menu-btn')?.focus(); return; }
    if (menuOpen && e.key === 'Escape') { escaped(e); menuOpen = false; document.getElementById('user-btn')?.focus(); return; }
    // the palette opened and has not drawn yet (its first open loads it): what is typed goes into its query, never to a page
    // shortcut behind it, and an Enter waits for its results (cold test 11 B1)
    if (ui.palette && !document.getElementById('sq') && !e.metaKey && !e.ctrlKey && !e.altKey) {
      if (e.key === 'Escape') { escaped(e); closeSearch(); return; }
      else if (e.key === 'Enter') palette.enter = true;
      else if (e.key === 'Backspace') palette.typed = palette.typed.slice(0, -1);
      else if (e.key.length === 1) palette.typed += e.key;
      else return;
      e.preventDefault(); e.stopImmediatePropagation(); return;
    }
    // focus stays inside an open dialog, palette, drill or drawer; Escape closes the dialog or the palette
    const d = document.querySelector('#dlg-root .dlg, #search .spal, .drill, .drawer');
    if (d) {
      if (e.key === 'Tab') {
        // a closed details' summary is a stop too, and so is a control drawn over the dialog ([data-over-dialog], the demo's coach line)
        const f = [...d.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), summary, input:not([disabled]), select, textarea, [tabindex="0"]'), ...document.querySelectorAll<HTMLElement>('[data-over-dialog] :is(a[href], button:not([disabled]))')].filter((x) => x.offsetParent);
        if (f.length) {
          const i = f.indexOf(document.activeElement as HTMLElement);
          if (e.shiftKey && i <= 0) { e.preventDefault(); f.at(-1)!.focus(); } else if (!e.shiftKey && i === f.length - 1) { e.preventDefault(); f[0].focus(); }
        }
      }
      if (e.key === 'Escape' && ui.dialog && !(e.target as Element | null)?.closest?.('[aria-expanded="true"][aria-haspopup], [role=combobox][aria-expanded="true"]')) { escaped(e); closeDialog(); return; }
      if (e.key === 'Escape' && ui.palette) { escaped(e); closeSearch(); return; }
    }
    if ((e.key === 'k' || e.key === 'K') && (e.metaKey || e.ctrlKey)) { e.preventDefault(); e.stopImmediatePropagation(); openSearch(); return; }
    // Escape on a drawer navigates to its close link, from a field in it too, unless it closes an open list inside it first
    // (a dropdown's own Escape)
    if (e.key === 'Escape' && !(e.target as Element | null)?.closest?.('[aria-expanded="true"][aria-haspopup], [role=combobox][aria-expanded="true"]')) {
      const a = document.querySelector<HTMLAnchorElement>('.drawer header a');
      if (a) { location.hash = a.getAttribute('href') ?? '#/'; return; }
      // a drawer that closes in place (ChangeFlow's Review and publish) closes through its own Close button: it once stayed
      // open over the next dialog, since only a drawer whose open state is the address heard Escape (r13)
      const b = document.querySelector<HTMLButtonElement>('.drawer header button[aria-label="Close"]');
      if (b) { escaped(e); b.click(); return; }
    }
    if (!shortcutAllowed(e)) return;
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
    if (Date.now() - gPrefix < 1200 && e.key === 'm') { location.hash = '#/'; gPrefix = 0; return; }
    // on Home with your team (me-mode) j and k walk the queue beside the map, from its highlighted item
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
  // a link away from a page with work that is not published asks first (router.ts guardLeave, cold test 5 M14)
  let leave = $state({ why: '', to: '' });
  // a reload or closing the tab asks the same guard, in the browser's own words (cold test 5 B1)
  // a submitted action in its Undo window is held on the server already: leaving asks nothing for it (cold test 13 B1)
  const unloading = (e: BeforeUnloadEvent) => { if (leaveAsk('')) e.preventDefault(); };
  function onclick(e: MouseEvent) {
    const t = e.target as HTMLElement;
    nextAction(t);
    const a = t.closest<HTMLAnchorElement>('a[href^="#/"]');
    if (a && !e.defaultPrevented && !e.button && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && a.target !== '_blank') {
      const to = a.getAttribute('href')!, why = leaveAsk(to);
      if (why) { e.preventDefault(); e.stopPropagation(); leave = { why, to }; openDialog({ kind: 'custom', label: 'Leave without publishing?', body: leaveDlg }); return; }
    }
    if (t.closest('[data-dclose]')) closeDialog();
    if (t.closest('[data-sclose]')) closeSearch();
    if (t.closest('[data-connect]')) { e.preventDefault(); openDialog({ kind: 'connect' }); return; }
    if (t.closest('[data-agents]')) { e.preventDefault(); openAgents(); return; }
    const c = t.closest<HTMLElement>('.drawer-bg[data-close]');
    if (c) location.hash = c.dataset.close ?? '#/';
  }
  // Sign out ends the session (POST /auth/logout) and goes to the identity provider's logout page when it names one
  async function signOut() {
    // a host that signs people in itself (the browser demo) switches who you are: there is no session to end
    if (hostSignsIn()) { signIn(location.hash); return; }
    try { const next = await endSession(); if (/^https?:\/\//i.test(next)) location.assign(next); else location.reload(); }
    catch (e) { toast(`Signing out failed: ${(e as Error)?.message || e}`); }
  }
</script>


{#snippet leaveDlg()}<p data-leave-why>{leave.why}</p>
  <p class="actions"><button type="button" class="btn" data-dclose data-leave-stay>Stay</button><button type="button" class="btn primary" data-leave-go onclick={() => { closeDialog(); location.hash = leave.to; }}>Leave</button></p>{/snippet}

<svelte:window onhashchange={onhash} onkeydowncapture={onkeydown} onclickcapture={onclick} onbeforeunload={unloading} />

<a class="skip" href="#main">Skip to content</a>
<div id="shell-wrap" inert={ui.dialog != null || ui.palette || ui.drill}>
<header class="topbar" bind:this={topEl}>
  <button class="icon-btn menu-btn" id="menu-btn" aria-label={navOpen ? 'Close navigation' : 'Open navigation'} aria-controls="side" aria-expanded={navOpen} onclick={() => (navOpen = !navOpen)}><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 7h16M4 12h16M4 17h16"/></svg></button>
  <a class="logo" href="#/"><svg class="logo-mark" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 6 5 12l5 6"/><path d="M14 6l5 6-5 6"/><circle cx="12" cy="12" r="1.9" fill="currentColor" stroke="none"/></svg>Pacto {#if version}<span class="ver">v{version}</span>{/if}</a>
  <button class="top-search" id="top-search" type="button" aria-label="Search or run a command… {modKey()} K" aria-keyshortcuts={isApple() ? 'Meta+K' : 'Control+K'} title="Search or run a command ({modKey()} K)" onclick={openSearch}><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg><span>Search or run a command…</span><kbd>{modKey()} K</kbd></button>
  <div class="top-r">
    <UpdBar />
    <button type="button" class="icon-btn" id="help-btn" aria-haspopup="dialog" aria-label="Help: the glossary and keyboard shortcuts" title="Help: the glossary and keyboard shortcuts" onclick={() => openGlossary()}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M9.5 9a2.5 2.5 0 0 1 5 .5c0 1.7-2.5 2-2.5 3.5M12 17h.01"/></svg></button>
 {#if !agent && viewOnlyFor(may({ owner: '\u0000', verb: 'edit' })) && user}<span class="pill" id="view-only" role="status" title="You can read every page. A person on the owning team makes each change: each page names them.">You have view-only access</span>{/if}
    {#if agent}<span class="pill w" id="acting-as" role="status" title={AGENTS_PROPOSE}>Acting as {actor().name} (agent)</span>{/if}
    <button class="who" id="user-btn" type="button" aria-haspopup="menu" aria-expanded={menuOpen} aria-controls="user-menu" aria-busy={who === undefined ? 'true' : undefined} aria-label={who === undefined ? 'Your menu: reading who you are' : user === undefined ? 'Your menu: Pacto could not read who you are' : user ? `Your menu: signed in as ${user.name}` : 'Your menu: nobody is signed in'} title={user ? `Signed in as ${user.email}` : 'Your menu'} onclick={() => (menuOpen = !menuOpen)}>{#if who === undefined}<i aria-hidden="true" class="who-sk"></i><span aria-hidden="true" data-who-loading>Loading…</span>{:else}<i aria-hidden="true" data-initial={user?.name ? user.name.slice(0, 1).toUpperCase() : undefined}>{#if !user?.name}<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="8" r="4"/><path d="M4 21c1-4 4-6 8-6s7 2 8 6"/></svg>{/if}</i><span>{user ? user.name : 'Menu'}</span>{/if}<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></button>
    {#if menuOpen}<!-- svelte-ignore a11y_no_noninteractive_element_interactions --><div class="umenu" id="user-menu" role="menu" aria-label="Your menu" tabindex="-1" onkeydown={onmenukey}>
      <!-- maintainer finding 2026-12-24: one section per job, each under its label and a divider (kit.css .m-sec); a row is
           a name over one short line that never wraps into the next row (the full line is the row's title) -->
      {#if user}<div class="m-sec" role="group" aria-labelledby="um-me"><p class="m-h" id="um-me">Your profile</p><a role="menuitem" href={personHref(user.email)} onclick={() => (menuOpen = false)}><span class="m-t"><b>{user.name || user.email}</b>{#if user.name && user.email !== user.name}{' '}<!-- R17-20 (RC38): the login stays the login (data-raw: the page's humanizer would say it as the name again) --><span class="m-sub" data-raw>{user.email}</span>{/if}</span></a></div>{/if}
      {#if people().length}<div class="m-sec" role="group" aria-labelledby="um-sw"><p class="m-h" id="um-sw">Switch person</p>{#each people() as [id, name, who] (id)}<button type="button" role="menuitem" data-person={id} aria-current={id === actingAs() ? 'true' : undefined} title={who} onclick={() => setPerson(id)}><span class="um-check" aria-hidden="true">{id === actingAs() ? '✓' : ''}</span><span class="m-t">{name}{' '}<span class="m-sub um-role">{who}</span></span></button>{/each}</div>
      {:else if booting()}<div class="m-sec" role="group" aria-labelledby="um-sw"><p class="m-h" id="um-sw">Switch person</p><p class="more um-wait" role="status">The people appear once Pacto has started in your browser.</p></div>
      {:else if user && sharedMode(session.data) && hostSignsIn()}<div class="m-sec" role="group" aria-labelledby="um-sw"><p class="m-h" id="um-sw">Switch person</p><button type="button" role="menuitem" onclick={() => { menuOpen = false; signIn(location.hash); }}>Switch person</button></div>{/if}
      <div class="m-sec" role="group" aria-labelledby="um-th"><p class="m-h" id="um-th">Theme</p><button type="button" role="menuitem" id="theme" onclick={toggleTheme}>Switch to {theme === 'light' ? 'dark' : 'light'} theme</button></div>
      {#if level}<div class="m-sec" role="group" aria-labelledby="um-lv"><p class="m-h" id="um-lv">Pacto mode</p><a role="menuitem" id="prof-level" href="#/settings?q=level" title={`${levelSaid('pacto.level', level) ?? ''}. Change it in Settings`} onclick={() => (menuOpen = false)}><span class="m-t">{level}{' '}<span class="m-sub um-role">{levelSaid('pacto.level', level) ?? ''}</span></span></a></div>{/if}
      <div class="m-sec" role="group" aria-label="Agents and session"><button type="button" role="menuitem" onclick={() => { menuOpen = false; openDialog({ kind: 'connect' }); }}>Connect an agent</button>
      {#if user && sharedMode(session.data) && !hostSignsIn()}<button type="button" role="menuitem" data-signout="1" onclick={() => { menuOpen = false; void signOut(); }}>Sign out</button>{/if}</div>
    </div>{/if}
  </div>
</header>
<div id="ctx" role="region" aria-label="Selection" aria-live="polite" hidden></div>
<div class="shell">
  <!-- #706 M6: a door to the builder preloads its chunk on hover or focus -->
  <nav class="side" id="side" aria-label="Dashboard" onpointerover={buildDoor} onfocusin={buildDoor}>
    <button type="button" class="side-col side-top" id="nav-col" aria-controls="side" aria-expanded={!navC} title="{navC ? 'Expand' : 'Collapse'} the sidebar ( [ )" data-tip={navC ? 'Expand the sidebar' : ''} onclick={() => setNavC(!navC)}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16M15 10l-2 2 2 2"/></svg><span class="nl">{navC ? 'Expand the sidebar' : 'Collapse'}</span></button>
    <div role="group" aria-labelledby="nav-g-work"><p class="side-h" id="nav-g-work">Your work</p>
    <a data-tip="Home" href="#/" data-route="home" aria-label={attention ? `Home, ${attention.total} ${attention.total === 1 ? 'thing' : 'things'} to do${attLabel ? ` for ${attLabel}` : ''}${attChange ? `. Last change: ${attChange}` : ''}` : undefined} title={attention && attChange ? `${attention.total} to do. Last change: ${attChange}` : undefined} aria-current={cur('home')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 11 12 4l9 7v9H3z"/></svg><span class="nl">Home</span>{#if attention}{' '}<span class="count" id="nav-att" aria-hidden="true" data-fig="todo.own" data-fig-scope="person" data-fig-value={attention.state === 'known' ? attention.total : undefined}><FactFig f={attention} bare /></span>{/if}</a>
    <a data-tip="Delivery" href="#/delivery" data-route="delivery" aria-current={cur('delivery')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 21h18V4h-4v5h-5v5H7v4H3z"/></svg><span class="nl">Delivery</span></a>
    <a data-tip="Offerings" href="#/offerings" data-route="offerings" aria-current={cur('offerings')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m12 3 9 5-9 5-9-5z"/><path d="m3 13 9 5 9-5"/></svg><span class="nl">Offerings</span></a>
    <!-- cold test 17 C13: a person starts a service from Your work, never only from Build under Platform; the same builder Build's New service opens -->
    <!-- R10-14 (RC02): the door reads the one permission result: a view-only person, who can create nothing, is not sent to a
         page that offers only to change what runs; the view-only pill above says who makes changes -->
    <!-- R14-01 (RC85): a permission Pacto could not read (the engine failed or still starts) never refuses here: kit/Act lets
         a door open its page, whose own Review and publish reads the answer -->
    {#if !viewOnlyFor(newSvc)}<Act action={ownWant('request', 'a new service')} data-tip="New service" href={builderHref()} data-nav-new="service" aria-current={cur('new-service')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg><span class="nl">New service</span></Act>{/if}
    </div>
    <div role="group" aria-labelledby="nav-g-plat"><p class="side-h" id="nav-g-plat">Platform</p>
    <a data-tip="Build" href="#/build" data-route="build" aria-current={cur('build')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="13" width="8" height="8" rx="1"/><rect x="13" y="13" width="8" height="8" rx="1"/><rect x="8" y="3" width="8" height="8" rx="1"/></svg><span class="nl">Build</span></a>
    <a data-tip="Metrics" href="#/metrics" data-route="metrics" aria-current={cur('metrics')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/></svg><span class="nl">Metrics</span></a>
    </div>
    <div role="group" aria-labelledby="nav-g-admin"><p class="side-h" id="nav-g-admin">Admin</p>
    <a data-tip="Data sources" href="#/sources" data-route="sources" aria-current={cur('sources')} aria-label={srcDown ? `Data sources: ${srcDown}` : undefined}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/></svg><span class="nl">Data sources</span>{#if srcDown}<span class="dot" id="nav-src-down" title={srcDown[0].toUpperCase() + srcDown.slice(1)}></span>{/if}</a>
    <a data-tip="Audit log" href="#/audit" data-route="audit" aria-current={cur('audit')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M9 6h11M9 12h11M9 18h11"/><path d="m3 6 1.5 1.5L7 5M3 12h3M3 18h3"/></svg><span class="nl">Audit log</span></a>
    <a data-tip="Settings" href="#/settings" data-route="settings" aria-current={cur('settings')}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg><span class="nl">Settings</span></a>
    </div>
  </nav>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" id="scrim" hidden={!navOpen} onclick={() => (navOpen = false)}></div>
  <main id="main" tabindex="-1">
    <section class="view" class:on={overview} id="v-overview" data-view="overview">{@render home?.()}</section>
    <section class="view" class:on={!overview} id="v-app" data-view="app"><div class="page" id="app">{@render children?.()}</div></section>

  </main>
</div>
</div>
<div id="dlg-root">{#if ui.dialog}{@const d = ui.dialog}
  {#if d.kind === 'help'}<Chunk load={LAZY.help}>{#snippet children(M)}<M.default />{/snippet}</Chunk>
  {:else if d.kind === 'connect'}<Chunk load={LAZY.connect}>{#snippet children(M)}<M.default />{/snippet}</Chunk>
  {:else if d.kind === 'glossary'}<Chunk load={LAZY.glossary}>{#snippet children(M)}<M.default term={d.term} />{/snippet}</Chunk>
  {:else if d.kind === 'agents'}<Chunk load={LAZY.agents}>{#snippet children(M)}<M.default tools={d.tools} page={d.page} />{/snippet}</Chunk>
  {:else if d.kind === 'prompt'}<PromptDialog spec={d.spec} />
  {:else if d.kind === 'code'}<Chunk load={LAZY.code}>{#snippet children(M)}<M.default code={d.code} file={d.file ?? 0} />{/snippet}</Chunk>
  {:else if d.kind === 'act'}<Chunk load={LAZY.act}>{#snippet children(M)}<M.default id={d.id} plan={d.plan} action={confirmWant(d.id, d.plan, d.ref, { phase: d.phase, by: d.by })} />{/snippet}</Chunk>
  {:else if d.kind === 'signin'}<Chunk load={LAZY.signin}>{#snippet children(M)}<M.default req={d.req} under={d.under} />{/snippet}</Chunk>
  {:else}<Dialog label={d.label} slide={d.slide}>{@render d.body()}</Dialog>{/if}
{/if}{#if ui.signin}{@const s = ui.signin}<Chunk load={LAZY.signin}>{#snippet children(M)}<M.default req={s.req} under={null} host={s.host} />{/snippet}</Chunk>{/if}</div><div id="search">{#if ui.palette}<Chunk load={Palette}>{#snippet pending()}<!-- typing before the palette's chunk lands is kept (flow audit B3) --><div class="spal spal2" role="dialog" aria-modal="true" aria-label="Search and commands"><div class="sp-in"><!-- svelte-ignore a11y_autofocus --><input id="sq-wait" type="search" aria-label="Search or run a command" autocomplete="off" spellcheck="false" autofocus bind:value={palette.typed}></div><Waiting say="Loading search…" /></div>{/snippet}{#snippet children(P)}<P.default />{/snippet}</Chunk>{/if}</div>
<div role="region" aria-label="Notifications"><div id="toast" bind:this={toastEl} hidden={!toastOn} data-below={(toastOn && (below || tall) && !toastBar) || undefined} data-alt={(toastOn && toastAlt) || undefined} data-clamp={(toastOn && toastClamp) || undefined} data-placing={(toastOn && placing) || undefined} title={toastOn && toastClamp ? ui.toast : undefined} style={toastOn ? [band, toastWide, toastTop].filter(Boolean).join('; ') : undefined} role="status">{#if ui.act}<ToastAct msg={ui.act.msg} id={ui.act.id} />{:else if toastLive()}{#if ui.tx.href}<a href={ui.tx.href} data-toast-link onclick={clearToast}>{humanText(ui.toast)}</a>{:else}<span class="toast-t">{humanText(ui.toast)}</span>{/if}{#if ui.tx.act}<button type="button" class="btn sm" data-toast-act onclick={() => { const run = ui.tx.act?.[1]; clearToast(); run?.(); }}>{ui.tx.act[0]}</button><button type="button" class="btn sm" data-toast-close aria-label="Dismiss" title="Dismiss" onclick={clearToast}>×</button>{/if}{/if}</div></div>
<div id="live-sum" class="visually-hidden" aria-live="polite" role="status">{live.announced}</div>
