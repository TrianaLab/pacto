import { describe, it, expect } from 'vitest';
import type { Component } from 'svelte';
import { route, AREAS, type Route } from './router.ts';
import { viewAt } from './testdata/pages.ts';
import ViewHome from './views/home/ViewHome.svelte';
import ViewExtChanges from './views/changes/ViewExtChanges.svelte';
import SvcChanges from './views/changes/SvcChanges.svelte';
import ViewBuild from './views/arrives/ViewBuild.svelte';
import BuildPath from './views/arrives/BuildPath.svelte';
import ServiceBuilder from './views/arrives/ServiceBuilder.svelte';
import ViewDataBox from './views/entity/ViewDataBox.svelte';
import BuildCatalog from './views/arrives/BuildCatalog.svelte';
import BuildAdvanced from './views/arrives/BuildAdvanced.svelte';
import CfView from './views/arrives/CfView.svelte';
import ViewRegistry from './views/arrives/ViewRegistry.svelte';
import ViewSettings from './views/arrives/ViewSettings.svelte';
import ViewVuln from './views/arrives/ViewVuln.svelte';
import ViewRepo from './views/arrives/ViewRepo.svelte';
import ViewOfferings from './views/offerings/ViewOfferings.svelte';
import ViewOffering from './views/offerings/ViewOffering.svelte';
import ViewRequestResult from './views/offerings/ViewRequestResult.svelte';
import ViewGoldenPath from './views/offerings/ViewGoldenPath.svelte';
import ViewChooser from './views/offerings/ViewChooser.svelte';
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

// The page each address draws (frontend-12): every area's pages table, read as RenderView reads it (the first match).
const TABLE: [hash: string, view: Component<any>][] = [
  ['#/', ViewHome], ['#/?full=1', ViewHome],
  ['#/changes?offering=pg', SvcChanges], ['#/services/payments/changes', SvcChanges], ['#/services/payments/data/db', ViewDataBox], ['#/build/service', ServiceBuilder], ['#/externals/stripe/changes', ViewExtChanges],
  ['#/build', ViewBuild], ['#/build/path', BuildPath], ['#/build/catalog', BuildCatalog], ['#/build/advanced', BuildAdvanced], ['#/build/new?goal=offer&step=2', CfView], ['#/build/new?goal=agent', CfView],
  ['#/build/registry', ViewRegistry], ['#/settings', ViewSettings],
  ['#/vulnerabilities/CVE-1', ViewVuln], ['#/repositories/github.com/o/r', ViewRepo],
  ['#/offerings', ViewOfferings], ['#/offerings/postgresql', ViewOffering], ['#/offerings/requests/gifts.postgresql', ViewRequestResult],
  ['#/golden-paths/http-service', ViewGoldenPath], ['#/interfaces/postgresql', ViewChooser], ['#/adapters/cnpg', ViewChooser],
  ['#/services/payments', EntityPage], ['#/services/payments/contract', EntityPage], ['#/services/payments/v/1.0.0', EntityPage], ['#/targets/eu/payments/web', EntityPage],
  ['#/externals/stripe', EntityPage], ['#/teams/payments', EntityPage], ['#/people/alice', EntityPage], ['#/domains/pay', EntityPage], ['#/clusters/eu', EntityPage],
  ['#/metrics', ViewMetrics], ['#/metrics?lens=cost', ViewMetrics], ['#/metrics/runs', ViewRuns], ['#/audit', ViewAudit],
  // W5 P2 (#706 D13): each part of The platform is its panel over the scene (BuildPath with part; PARTS below)
  ['#/build/path/sources', BuildPath], ['#/build/path/sources/touched', BuildPath], ['#/build/path/clusters', BuildPath], ['#/build/path/sources/repositories', BuildPath], ['#/build/path/clusters/add', BuildPath],
  ['#/build/path/sources/connect?kind=mesh', BuildPath], ['#/build/path/sources/mesh-a', BuildPath], ['#/build/path/agents', BuildPath], ['#/build/path/safety', BuildPath], ['#/settings/registry', ViewSettings],
  ['#/delivery', ViewDelivery], ['#/delivery/history', ViewDelivery], ['#/stages/payments/production', ViewStage],
];

describe('the platform parts (W5 P2, #706 D13)', () => {
  it('name the panel each part of The platform draws', async () => {
    const { PARTS } = await import('./views/arrives/index.ts');
    expect(PARTS).toEqual({ sources: SrcHub, 'sources/connect': ViewConnect, 'sources/<name>': ViewSource, clusters: SrcHub, 'clusters/add': ViewAddCluster, agents: ViewSettings, safety: ViewSettings });
  });
});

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
