// R17-05 (RC85): a confirm dialog asks the very permission its opener asked. The raise plan names its floor's owners (none
// for pay-agent), so a Confirm asked of the plan's owner read "Pacto has not read which team owns it" under a header that
// names the owner, while the Who approves button that opened it was enabled. Every data-act control opens its confirm with
// its own object (data-act-ref) and state, and Confirm asks person.may of exactly that object.
import { it, expect, afterEach } from 'vitest';
import { installActing, actions, confirmWant, mayAsk, type ObjRef } from './acting.ts';
import { ui } from '../ui.svelte.ts';

afterEach(() => { ui.dialog = null; document.body.innerHTML = ''; });

it.each([
  ['raise:payments/pay-agent-prod:auto-nonbreaking', 'stage:pay-agent/prod'],
  ['approve:payments/op-1', 'stage:payments-service/prod'],
  ['op:payments/pay-agent-prod:restart', 'stage:pay-agent/prod'],
])('%s: Confirm asks the object of the control that opened it', async (id, ref) => {
  const was = actions.plan;
  // a plan that names no owner (the raise's floor had none)
  actions.plan = async () => ({ title: 'Ask', owner: '', plan: [], impact: '', why: '', signed: true, done: 'Asked' });
  const off = installActing();
  try {
    const b = document.createElement('button'); b.dataset.act = id; b.dataset.actRef = ref; document.body.append(b);
    b.click();
    await new Promise((r) => setTimeout(r, 0));
    const d = ui.dialog as { kind: string; id: string; plan: { owner?: string }; ref?: ObjRef; phase?: string; by?: string } | null;
    expect(d?.kind).toBe('act');
    const opener = mayAsk({ act: id, ref: ref as ObjRef });
    expect(mayAsk(confirmWant(d!.id, d!.plan, d!.ref, { phase: d!.phase, by: d!.by }))).toBe(opener);
  } finally { off(); actions.plan = was; }
});
