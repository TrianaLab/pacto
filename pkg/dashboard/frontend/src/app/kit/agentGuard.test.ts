import { describe, it, expect } from 'vitest';
import { guard, installAgentGuard, PERSON_ONLY } from './agentGuard.ts';

describe('agent guard', () => {
  it('names the controls only a person may use', () => {
    for (const w of ['Publish', 'Review and publish', 'Approve', 'Reject', 'Reset overrides to default', 'Delete golden path', 'Remove from the fleet', 'Retire ladder', 'Accept']) expect(PERSON_ONLY.test(w), w).toBe(true);
    for (const w of ['Agent prompt', 'Why?', 'Copy reference', 'Next page', 'Close', 'Code', 'Promote', 'Roll back', 'Send for approval']) expect(PERSON_ONLY.test(w), w).toBe(false);
  });
  it('disables them with the reason and keeps them disabled while the page changes', async () => {
    document.body.innerHTML = '<main><button>Publish</button><button>Why?</button><button aria-label="Approve payments">✓</button></main><div id="user-menu"><button>Sign out</button></div>';
    expect(guard(document.body)).toBe(2);
    const [pub, why] = document.querySelectorAll('main button') as NodeListOf<HTMLButtonElement>;
    expect(pub.disabled && pub.title).toBe('Agents propose; a person publishes');
    expect(why.disabled).toBe(false);
    const off = installAgentGuard(document.body);
    pub.disabled = false;
    await new Promise((r) => setTimeout(r, 0));
    expect(pub.disabled, 'a page that enables it again is overruled').toBe(true);
    off();
    expect(pub.disabled).toBe(false);
  });
});
