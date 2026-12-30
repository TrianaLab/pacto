import { describe, it, expect } from 'vitest';
import { changeItemsOf, attachDefaults, attachesTo, type Canvas } from './canvas.ts';
import type { Off } from '../../data/api/offerings.ts';

const pg = { n: 'postgresql', v: '17.2.0', fam: 'database', tune: [{ k: 'version', kind: 'enum', vals: ['16', '17', '18'], def: '17', p: { path: 'version', required: true } }, { k: 'class', kind: 'enum', vals: ['small', 'medium'], p: { path: 'class', required: true } }] } as unknown as Off;

describe('an attachable takes the values its target recommends (r5 C5, M1)', () => {
  const backup = { n: 'backup', fam: 'backup', tune: [{ k: 'method', kind: 'enum', vals: ['csiSnapshot', 'fileCopy', 'databaseNative'], def: 'csiSnapshot' }] } as unknown as Off;
  it('from the target catalog category or family, never a block name', () => {
    expect(attachDefaults(backup, { cat: 'database', fam: 'relational' })).toEqual({ method: 'databaseNative' });
    expect(attachDefaults(backup, { cat: 'storage', fam: 'object' })).toEqual({});
    expect(attachDefaults(backup, undefined)).toEqual({});
  });
  it('says the targets of an attachable with or', () => {
    expect(attachesTo('backup', [{ attachable: 'backup', target: 'bucket', input: 'x' }, { attachable: 'backup', target: 'postgresql', input: 'y' }])).toBe('bucket or postgresql');
  });
});

describe('the review sentences say what the diff changes (r5 C9, r4 C19)', () => {
  it('an edited published block says each field from its published value to the new one', () => {
    const c: Canvas = { env: 'test', nodes: [{ id: 's', kind: 'service', name: 'fee', start: { k: 'existing' }, pub: true }, { id: 'p', kind: 'offering', name: 'cache', offering: 'redis', pub: true, changed: true, values: { memoryMiB: '512', evictionPolicy: 'allkeys-lru' } }], edges: [{ id: 'e', kind: 'claim', from: 's', to: 'p', pub: true }] };
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru' } }).map((i) => i.text)).toEqual(['Changes memory of cache from 256 MiB to 512 MiB']);
    c.nodes[1].values = { memoryMiB: '512', evictionPolicy: 'noeviction' };
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru' } }).map((i) => i.text)).toEqual(['Changes cache: memory from 256 MiB to 512 MiB and eviction policy from least recently used keys first to nothing: writes fail when it is full']);
    c.nodes[1].values = { memoryMiB: '256', evictionPolicy: 'allkeys-lru', class: 'small' };
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru' } }).map((i) => i.text), 'a field it had no value for').toEqual(['Changes class of cache from not set to small']);
    expect(changeItemsOf(c, []).map((i) => i.text), 'published values not read yet').toEqual(['Changes the settings of cache']);
    expect(changeItemsOf(c, [], { cache: { memoryMiB: '256', evictionPolicy: 'allkeys-lru', class: 'small' } }).map((i) => i.text), 'no field differs: the names it is read under changed').toEqual(['Changes how fee reads cache']);
  });
});
