import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { attentionCategoryLabel } from './entityLabels.ts';

describe('attentionCategoryLabel', () => {
  // The TS union in schema.ts is type-only, so the drift check reads the enum the
  // backend publishes: a new backend category fails here until it gets a chip.
  const spec = JSON.parse(readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'generated/openapi.json'), 'utf8'));
  const backend: string[] = spec.components.schemas.ProductAttentionItem.properties.category.enum;

  it('gives every backend category a plain-language name', () => {
    for (const c of backend) {
      expect(attentionCategoryLabel(c)).not.toBe(c);
      expect(attentionCategoryLabel(c)).toMatch(/^[A-Z]/);
    }
    expect(attentionCategoryLabel('non-compliant')).toBe('Not compliant');
    expect(attentionCategoryLabel('health')).toBe('Health check failing');
    expect(attentionCategoryLabel('readiness')).toBe('Readiness gate');
    expect(attentionCategoryLabel('undeclared')).toBe('Undeclared dependency');
    expect(attentionCategoryLabel('lifecycle')).toBe('Deprecated provider');
    expect(attentionCategoryLabel('provisioning')).toBe('Resource provisioning');
    expect(attentionCategoryLabel('cluster')).toBe('Member cluster');
    expect(attentionCategoryLabel('adoption')).toBe('No CI connected');
    expect(attentionCategoryLabel('vulnerability')).toBe('Open vulnerability');
    expect(backend).toContain('undeclared');
    expect(backend).toContain('readiness');
  });

  it('passes an unknown category through rather than inventing one', () => {
    expect(attentionCategoryLabel('brand-new')).toBe('brand-new');
    expect(attentionCategoryLabel(undefined)).toBe('Other');
  });
});


// a new attention category cannot ship unlabelled, and a label cannot outlive its category (#600 M15r)
describe('attention category labels', () => {
  it('name exactly the categories the server enum holds, both ways', async () => {
    // the words are the server's (pkg/facts States attention.category): its keys are the enum's, each word capitalised
    const ATTENTION_CATEGORY_LABEL = (await import('./generated/states.json')).default['attention.category'] as Record<string, { word: string }>;
    const spec = (await import('./generated/openapi.json')).default as unknown as { components: { schemas: { ProductAttentionItem: { properties: { category: { enum: string[] } } } } } };
    const wire = [...spec.components.schemas.ProductAttentionItem.properties.category.enum].sort();
    expect(Object.keys(ATTENTION_CATEGORY_LABEL).sort()).toEqual(wire);
    for (const w of Object.values(ATTENTION_CATEGORY_LABEL)) expect(w.word).toMatch(/^[A-Z]/);
  });
});
