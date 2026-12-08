import { describe, it, expect } from 'vitest';
import type { Component } from 'svelte';
import { route, AREAS, type Route } from './router.ts';
import { viewAt } from './testdata/pages.ts';
import ViewHome from './views/home/ViewHome.svelte';
import ViewFeed from './views/home/ViewFeed.svelte';
import ViewCheckChange from './views/changes/ViewCheckChange.svelte';
import ViewExtChanges from './views/changes/ViewExtChanges.svelte';
import SvcChanges from './views/changes/SvcChanges.svelte';
import ViewBuild from './views/arrives/ViewBuild.svelte';
import CfChooser from './views/arrives/CfChooser.svelte';
import CfView from './views/arrives/CfView.svelte';
import ViewRegistry from './views/arrives/ViewRegistry.svelte';
import BuildEnvironments from './views/arrives/BuildEnvironments.svelte';
import ViewWelcome from './views/arrives/ViewWelcome.svelte';
import ViewSettings from './views/arrives/ViewSettings.svelte';
import ViewVuln from './views/arrives/ViewVuln.svelte';
import ViewRepo from './views/arrives/ViewRepo.svelte';
import ViewOfferings from './views/offerings/ViewOfferings.svelte';
import ViewOffering from './views/offerings/ViewOffering.svelte';
import ViewCreateInfra from './views/offerings/ViewCreateInfra.svelte';
import ViewGoldenPath from './views/offerings/ViewGoldenPath.svelte';
import ViewCreateService from './views/offerings/ViewCreateService.svelte';
import ViewCanonical from './views/offerings/ViewCanonical.svelte';
import EntityPage from './views/entity/EntityPage.svelte';
import ViewMetrics from './views/ops/ViewMetrics.svelte';
import ViewRuns from './views/ops/ViewRuns.svelte';
import ViewAudit from './views/ops/ViewAudit.svelte';
import SrcHub from './views/ops/SrcHub.svelte';
import ViewAddCluster from './views/ops/ViewAddCluster.svelte';
import ViewSource from './views/ops/ViewSource.svelte';
import ViewConnect from './views/ops/ViewConnect.svelte';
import ViewDelivery from './views/delivery/ViewDelivery.svelte';
import ViewStage from './views/delivery/ViewStage.svelte';
import ViewGlossary from './views/arrives/ViewGlossary.svelte';

// The page each address draws (frontend-12): every area's pages table, read as RenderView reads it (the first match).
const TABLE: [hash: string, view: Component<any>][] = [
  ['#/', ViewHome], ['#/graph', ViewHome], ['#/feed?w=7d', ViewFeed],
  ['#/changes', ViewCheckChange], ['#/services/payments/changes', SvcChanges], ['#/externals/stripe/changes', ViewExtChanges],
  ['#/build', ViewBuild], ['#/build/new', CfChooser], ['#/build/new?goal=nope', CfChooser], ['#/build/new?goal=offer&step=2', CfView], ['#/build/new?goal=gate', CfView],
  ['#/build/registry', ViewRegistry], ['#/build/environments?step=3', BuildEnvironments], ['#/welcome', ViewWelcome], ['#/settings', ViewSettings],
  ['#/vulnerabilities/CVE-1', ViewVuln], ['#/repositories/github.com/o/r', ViewRepo],
  ['#/offerings', ViewOfferings], ['#/offerings/postgresql', ViewOffering], ['#/offerings/postgresql/create', ViewCreateInfra],
  ['#/golden-paths/http-service', ViewGoldenPath], ['#/golden-paths/http-service/create', ViewCreateService], ['#/interfaces/postgresql', ViewCanonical], ['#/adapters/cnpg', ViewCanonical],
  ['#/services/payments', EntityPage], ['#/services/payments/contract', EntityPage], ['#/services/payments/v/1.0.0', EntityPage], ['#/targets/eu/payments/web', EntityPage],
  ['#/externals/stripe', EntityPage], ['#/owners/payments', EntityPage], ['#/people/alice', EntityPage], ['#/domains/pay', EntityPage], ['#/clusters', EntityPage], ['#/clusters/eu', EntityPage],
  ['#/metrics', ViewMetrics], ['#/metrics?lens=cost', ViewMetrics], ['#/metrics/runs', ViewRuns], ['#/audit', ViewAudit],
  ['#/sources', SrcHub], ['#/sources/touched', SrcHub], ['#/sources/add-cluster', ViewAddCluster], ['#/sources/connect?kind=mesh', ViewConnect], ['#/sources/mesh-a', ViewSource],
  ['#/delivery', ViewDelivery], ['#/delivery/history', ViewDelivery], ['#/stages/payments/production', ViewStage], ['#/glossary', ViewGlossary],
];

describe('the areas', () => {
  it('draw every address with its page, as RenderView picks it', async () => {
    for (const [hash, view] of TABLE) {
      const r = route(hash);
      if (r.kind !== 'area') throw new Error(hash + ' is no area: ' + r.kind);
      expect(viewAt((await r.load()).pages, r.route as Route), hash).toBe(view);
    }
  });

  it('cover every area the router names', () => {
    const covered = new Set(TABLE.map(([h]) => { const r = route(h); return r.kind === 'area' ? r.load : null; }));
    expect(Object.entries(AREAS).filter(([, l]) => !covered.has(l)).map(([k]) => k)).toEqual([]);
  });
});
