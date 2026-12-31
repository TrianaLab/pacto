// The story bundle carries its own copy of a decision's address; it must read as the app's, or no story step finds its link.
import { describe, it, expect } from 'vitest';
import { decisionHref } from './frames.ts';
import { decisionHref as appHref } from '../app/kit/kit.ts';

describe('story decisionHref', () => {
  it('is the app\'s address to the letter, with and without a namespace', () => {
    for (const [ns, name] of [['prod', 'payments-service-promote-1'], ['', 'ladder-a b']]) expect(decisionHref(ns, name)).toBe(appHref(ns, name));
  });
});
