// R11-25 (RC63): one stable header per object. Every tab of a tabbed object page (tabs={svcTabs(..)}) draws the owner line
// and the object's Change door, so switching to Changes never drops them; this fails a tabbed header without them.
import { describe, it, expect } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';

describe('a tabbed object page keeps one header on every tab', () => {
  it('every PageHeader with svcTabs names the owner and draws the Change door', () => {
    const files = (fs.readdirSync(__dirname, { recursive: true }) as string[]).filter((f) => f.endsWith('.svelte'));
    const bad: string[] = [];
    for (const f of files) {
      const s = fs.readFileSync(path.join(__dirname, f), 'utf8');
      if (!/tabs=\{svcTabs\(/.test(s)) continue;
      const head = s.slice(s.indexOf('<PageHeader'), s.indexOf('tabs={svcTabs('));
      if (!/\bowner=/.test(head)) bad.push(`${f}: no owner line`);
      if (!/data-svc-change/.test(s)) bad.push(`${f}: no Change door`);
    }
    expect(bad).toEqual([]);
  });
});
