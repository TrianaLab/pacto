/**
 * The visual cohesion ratchet (#600 P22b, amendment 26f): what each cohesion rule still
 * tolerates. A count per rule and file for the Vitest rules in architecture.test.ts (the
 * `one component per control` describe), and the page ids the layout gate's control rules
 * still skip (e2e/layoutGate.ts controlProblems). A new offender fails; a count that went
 * down fails until it is lowered here, so the list only shrinks. Every page phase deletes
 * its files and pages; P38 asserts both are empty. The stylelint offenders live in
 * stylelint-allowlist.json under the same rule (scripts/stylelint-ratchet.mjs).
 */
export const COHESION_ALLOWLIST: Record<string, Record<string, number>> = {
  datalist: {},
  nativeSelect: {
    'views/SettingsView.svelte': 1, // ponytail: wave-8 Svelte views, removed with the Svelte frontend (M12)
  },
  rawSearchInput: {
    'components/AdoptionBlock.svelte': 1, // ponytail: wave-8 Svelte views, removed with the Svelte frontend (M12)
    'views/SettingsView.svelte': 1, // ponytail: wave-8 Svelte views, removed with the Svelte frontend (M12)
    'views/RepositoryLensView.svelte': 1, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
    'views/entity/EnvironmentEntity.svelte': 2, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
    'views/entity/RepositoryEntity.svelte': 1, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
  },
  buttonLookalike: {
    'components/AdoptionBlock.svelte': 3, // ponytail: wave-8 Svelte views, removed with the Svelte frontend (M12)
    'views/SettingsView.svelte': 5, // ponytail: wave-8 Svelte views, removed with the Svelte frontend (M12)
    'views/RepositoryLensView.svelte': 1, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
    'views/entity/EnvironmentEntity.svelte': 1, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
    'views/entity/RepositoryEntity.svelte': 2, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
    'App.svelte': 1,
    'GraphPanel.svelte': 3,
    'components/AcceptProposedRanges.svelte': 3,
    'components/CappedList.svelte': 1,
    'components/ClusterApprove.svelte': 1,
    'components/DeclarePanel.svelte': 6,
    'components/DeliveryLifecycle.svelte': 1,
    'components/FieldProvenanceFold.svelte': 1,
    'components/IdentityBar.svelte': 1,
    'components/KeyboardHelp.svelte': 1,
    'components/ListFilter.svelte': 1,
    'components/ListingNote.svelte': 1,
    'components/MemberPlacement.svelte': 1,
    'components/PreviewSection.svelte': 1,
    'components/ReadinessHeatmap.svelte': 1,
    'components/ShowAll.svelte': 1,
    'components/SignInScreen.svelte': 1,
    'components/StageOffers.svelte': 2,
    'components/Topbar.svelte': 4,
    'components/UpdateBar.svelte': 2,
    'components/drill/DrillOverlay.svelte': 5,
    'components/figure/Figure.svelte': 5,
    'components/history/CompareView.svelte': 1,
    'components/history/ContractHistory.svelte': 4,
    'components/history/HistorySteps.svelte': 5,
    'components/history/HistoryStrip.svelte': 1,
    'components/history/JumpTo.svelte': 1,
    'sections/ConfigSection.svelte': 1,
    'views/DiffView.svelte': 1,
    'views/FleetEntityListView.svelte': 1,
    'views/FleetGoldenPathsView.svelte': 6,
    'views/FleetOfferingsView.svelte': 1,
    'views/FleetOverview.svelte': 1,
    'views/GraphPageView.svelte': 1,
    'views/GraphView.svelte': 4,
    'views/MyWorkView.svelte': 2,
    'views/OwnersView.svelte': 2,
    'views/ReadinessView.svelte': 1,
    'views/ServiceDetailView.svelte': 4,
    'views/entity/ServiceEntity.svelte': 1,
  },
  inlineVisualStyle: {
    'GraphPanel.svelte': 9,
    'StatsBar.svelte': 2,
    'components/ChartTip.svelte': 1,
    'components/EmptyState.svelte': 1,
    'components/FleetMap.svelte': 1,
    'components/Topbar.svelte': 1,
    'sections/ConfigSection.svelte': 1,
    'sections/ValidationSection.svelte': 2,
    'views/DiffView.svelte': 2,
    'views/GraphPageView.svelte': 5,
    'views/OwnerDetailView.svelte': 7,
    'views/OwnersView.svelte': 3,
    'views/ServiceDetailView.svelte': 10,
    'views/ServiceListView.svelte': 2,
  },
  rawFormatter: {
    'components/figure/Lane.svelte': 1,
    'views/GraphPageView.svelte': 1,
  },
  adHocSvg: {
    'views/entity/EnvironmentEntity.svelte': 2, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
    'views/entity/OfferingEntity.svelte': 1, // ponytail: 508-S9 Svelte views, removed with the Svelte frontend (M12)
    'App.svelte': 1,
    'CollapsibleSection.svelte': 1,
    'CommandPalette.svelte': 1,
    'EntitySearch.svelte': 1,
    'StatsBar.svelte': 1,
    'components/CategoryIcon.svelte': 1,
    'components/FilterBar.svelte': 1,
    'components/FleetMap.svelte': 2,
    'components/HowToRead.svelte': 1,
    'components/MemberPlacement.svelte': 1,
    'components/NavList.svelte': 1,
    'components/ProvisioningBadges.svelte': 1,
    'components/Sidebar.svelte': 1,
    'components/SignInScreen.svelte': 1,
    'components/Topbar.svelte': 8,
    'sections/CapabilitiesSection.svelte': 1,
    'sections/ConfigSection.svelte': 1,
    'sections/DocsSection.svelte': 2,
    'sections/InterfacesSection.svelte': 1,
    'sections/PolicySection.svelte': 1,
    'sections/ReadinessSection.svelte': 1,
    'views/DiffView.svelte': 1,
    'views/ServiceListView.svelte': 6,
  },
};

/** The CSS budget offenders (cssBudget.test.ts) still tolerated per metric. */
export const CSS_BUDGET_OVER: Record<string, number> = {
  colors: 25,
  fontSizes: 13,
  fontWeights: 4,
  radii: 8,
  shadows: 15,
  zIndexes: 14,
};

/** The pages (main[data-page]) still to redraw for a layout-gate rule. noUidLabels
 *  (#600 Decision 5, P35): pages that still show a raw uid or digest as a label. */
export const LAYOUT_COHESION_PENDING: Record<'stretchedGroup' | 'unthemedField' | 'noUidLabels', string[]> = {
  stretchedGroup: [],
  unthemedField: [],
  // Empty since P35: every label goes through plainIds (lib/format.ts), the full value in
  // its title or copy control. It stays empty; P39 asserts it.
  noUidLabels: [],
};
