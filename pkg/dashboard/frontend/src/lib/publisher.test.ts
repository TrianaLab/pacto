import { describe, it, expect } from 'vitest';
import { publishersLine, publisherTip, rowPublisherTip } from './publisher.ts';

describe('publisher mark words', () => {
  it('lists the labels and counts the rest', () => {
    expect(publishersLine(['acme', 'trianalab'])).toBe('acme, trianalab');
    expect(publishersLine(['acme'], 1200)).toBe('acme +1,200 more');
    expect(publishersLine(undefined)).toBe('');
  });

  it('says who signed and how the signature reads, unknown when nothing was read', () => {
    expect(publisherTip({ status: 'verified', signer: 'me@x', issuer: 'https://i' })).toMatch(/^Signed by me@x, issuer https:\/\/i\. Signature verified: /);
    expect(publisherTip(null)).toMatch(/^No signer read\. Signature unknown: /);
    expect(rowPublisherTip(['acme'], undefined, undefined)).toMatch(/^Signed by acme\. Signature unknown: /);
  });
});
