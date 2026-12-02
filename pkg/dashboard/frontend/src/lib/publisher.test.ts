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
    expect(rowPublisherTip(['acme'], undefined, undefined)).toMatch(/^Signed by acme\. Signature unknown: no source checked/);
  });

  it('never names a sentinel as a signer, nor claims a check that did not run', () => {
    const notChecked = rowPublisherTip(['not checked'], 0, 'unknown');
    expect(notChecked).toBe("Providers not checked. Signature unknown: no source checked these signatures. The consumable list says whether you may use it.");
    expect(rowPublisherTip(['unsigned'], 0, 'unsigned')).toMatch(/^Providers unsigned\. No signature attached\. /);
    for (const tip of [notChecked, rowPublisherTip(['unsigned'], 0, 'unsigned')]) {
      expect(tip).not.toContain('Signed by');
      expect(tip).not.toContain('checked against');
    }
    expect(rowPublisherTip(['acme', 'not checked'], 0, 'unknown')).toMatch(/^Signed by acme; some providers not checked\. Signature unknown: /);
    expect(rowPublisherTip(['acme', 'signature invalid'], 0, 'unverified')).toMatch(/^Signed by acme; some providers signature invalid\. Signature unverified: checked against /);
    expect(publisherTip({ status: 'unknown' })).toMatch(/^No signer read\. Signature unknown: no source checked/);
  });
});
