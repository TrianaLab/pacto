// A finding a person reads is the server's (R15-fields): Review's verdict (kit/readiness.ts readiness, data/changeFlow.ts
// verdictOf) takes only a Finding, and a Finding is made here alone, from what a server route answered (a plan's note, a
// served prerequisite): its code, its words and its next step as served. No page computes one: the brand below is a
// symbol no other module can name, so an object literal never type-checks as a Finding (kit/readiness.typetest.ts), and
// the client-finding detector (kit/verdicts.testkit.ts findings, run by kit/fields.arch.test.ts) fails any cast to one and any
// argument here not traced to a served answer.
import type { components } from '../../lib/generated/schema.ts';

declare const SERVED: unique symbol;
export type Finding = {
  readonly code: string; readonly text: string; readonly fix?: string;
  // the finding's own action, drawn as a button labelled act (run) or a link (href): what a person does about it, never
  // part of the verdict
  readonly act?: string; readonly run?: () => void; readonly href?: string;
  readonly [SERVED]: true;
};
// what a server answers a finding as: a plan's note (pkg/block Note), or any served record with the same code, words and
// next step
export type Said = Pick<components['schemas']['Block.Note'], 'code' | 'message' | 'next' | 'person'>;
export type Act = { act?: string; run?: () => void; href?: string };

// fromServer: the one constructor of a Finding, the served words a person reads (the note's person sentence, else its
// message) and its next step
export const fromServer = (n: Said, ui: Act = {}): Finding =>
  ({ code: n.code, text: n.person || n.message, ...(n.next ? { fix: n.next } : {}), ...ui }) as Finding;
