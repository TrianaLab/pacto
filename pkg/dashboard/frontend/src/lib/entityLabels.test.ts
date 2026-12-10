import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { attentionCategoryLabel, provenanceLabel, attentionCause } from './entityLabels.ts';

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

describe('member cluster attention words', () => {
  it('words the REPOSITORY_NO_CI cause', () => {
    expect(attentionCause('REPOSITORY_NO_CI')).toMatch(/no CI publish/);
  });

  it('words the CLUSTER_ISSUER_DIFFERS cause', () => {
    expect(attentionCause('CLUSTER_ISSUER_DIFFERS')).toMatch(/group mapping/);
  });
});

describe('relationship provenance', () => {
  it('has a human word for every value the backend can send', () => {
    // pkg/fleet/neighborhood.go declares enum:"declared,observed,declared+observed";
    // the merged value used to fall through and print as the raw wire token.
    expect(provenanceLabel('declared')).toBe('Expected');
    expect(provenanceLabel('observed')).toBe('Observed');
    expect(provenanceLabel('declared+observed')).toBe('Expected and observed');
    expect(provenanceLabel('inferred')).toBe('Inferred');
    expect(provenanceLabel('declared+observed')).not.toMatch(/\+/);
  });
});
