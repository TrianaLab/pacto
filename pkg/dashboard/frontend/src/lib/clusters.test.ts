import { describe, it, expect } from 'vitest';
import { approveCommand } from './clusters.ts';

describe('approveCommand', () => {
  const KEY = '91ab'.repeat(16);
  it('names the key the person checked', () => {
    expect(approveCommand('9f1c4e2a', '', KEY, '')).toBe(`pacto cluster approve 9f1c4e2a --key sha256:${KEY}`);
    // The command runs as copied only with the registry the hub read (R3-1).
    expect(approveCommand('9f1c4e2a', '', KEY, 'ghcr.io/acme/pacto-targets')).toBe(`pacto cluster approve 9f1c4e2a --key sha256:${KEY} --registry ghcr.io/acme/pacto-targets`);
  });
  it('adds the display name, quoting anything that is not a plain word', () => {
    expect(approveCommand('9f1c4e2a', 'eu-prod', KEY, '')).toBe(`pacto cluster approve 9f1c4e2a --key sha256:${KEY} --name eu-prod`);
    expect(approveCommand('9f1c4e2a', "eu prod; rm -rf ~ 'x'", KEY, '')).toBe(`pacto cluster approve 9f1c4e2a --key sha256:${KEY} --name 'eu prod; rm -rf ~ '\\''x'\\'''`);
  });
});

