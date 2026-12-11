// Agents propose; a person publishes (#600 M16 phase 4). While an agent's session reads the dashboard, every control that
// would publish, approve, reject, sign, accept, reset or remove is disabled on every route, with the reason as its title;
// the server refuses the same writes on its own (AgentsMayNotApprove, a draft in place of a publish). What an agent may
// propose (a promotion, a rollback, a day-2 operation, Send for approval) stays: a person decides it.
// ponytail: one guard over the DOM by the control's words, not a prop on every write button; a write control whose
// words the list misses stays enabled, so the e2e (shell.spec.ts) walks every route as the agent.
/** What a person reads beside a control an agent may not use. */
export const AGENTS_PROPOSE = 'Agents propose; a person publishes';

export const PERSON_ONLY = /^(?:✓\s*)?(publish|review and publish|approve|reject|accept|sign|reset|delete|remove|retire|deprecate)\b/i;

const words = (e: HTMLElement) => (e.getAttribute('aria-label') || e.textContent || '').replace(/\s+/g, ' ').trim();

// guard disables the person-only controls under root and returns how many it disabled.
export function guard(root: ParentNode): number {
  let n = 0;
  for (const b of root.querySelectorAll<HTMLButtonElement>('button:not([disabled]), button[data-agent-guard]')) {
    if (b.closest('#user-menu, #pacto-signin, .crumb') || !PERSON_ONLY.test(words(b))) continue;
    if (!b.disabled) { b.disabled = true; n++; }
    b.dataset.agentGuard = '1';
    b.title = AGENTS_PROPOSE;
  }
  return n;
}

// installAgentGuard keeps root guarded while it changes; returns the uninstaller.
export function installAgentGuard(root: HTMLElement): () => void {
  guard(root);
  const o = new MutationObserver(() => guard(root));
  o.observe(root, { subtree: true, childList: true, attributes: true, attributeFilter: ['disabled'] });
  return () => {
    o.disconnect();
    for (const b of root.querySelectorAll<HTMLButtonElement>('button[data-agent-guard]')) { b.disabled = false; delete b.dataset.agentGuard; b.removeAttribute('title'); }
  };
}
