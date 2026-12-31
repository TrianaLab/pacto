// node --test (the gate leg): a detector waits for a page's reads through kit/Waiting's [data-waiting], the one loading
// state (Waiting.test.ts holds every loading line to it), never by its words: the line opens with a spinner glyph, so a
// /^Reading / match over its text never waited, and orphans.mjs read a service before its Data section drew its links
// (crawl 2026-12-31: orphan route services/*/data).
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'fs';

test('no detector waits on a loading line by its text', () => {
  const dir = new URL('.', import.meta.url);
  const bad = fs.readdirSync(dir).filter((f) => /\.(mjs|ts)$/.test(f) && f !== 'waiting.test.mjs').filter((f) => /\/\^Reading /.test(fs.readFileSync(new URL(f, dir), 'utf8')));
  assert.deepEqual(bad, []);
});
