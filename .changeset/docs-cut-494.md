---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

Pacto now opens with one headline and one sentence everywhere a reader or an agent meets it first. The headline is "Let agents change your platform safely." and the sentence is "Pacto is the control plane for what agents and people change in your platform: every change goes through a contract and is planned and checked against who it affects before it applies." `pacto --help`, the MCP server instructions, the `pacto_schema` description, the README, the docs landing page and the pacto-operator chart description carry it, followed by the operational context that makes the checks possible and three rungs: see what runs; gate every change; deliver through Stages, on top of your platform or in platform mode. The landing's install command gets a copy button. The chart's `fingerprints.promoters` description and README say platform where they said IDP, and the platform mode reference moves to `integrations/kubernetes/delivery-platform/`. MANIFEST tenet 8 now reads that when acting is opted in, Pacto acts only through declared, planned, gated and refusable operations. No flag, route, MCP tool, Helm value or contract field changes.

The documentation is reorganised by reader job, with far fewer pages: Get started (try the demo, quickstart, connect an agent), Use Pacto (one page per job), Run Pacto, Understand and Reference. Merged pages keep their old URLs through redirects. Links in `pacto stats` and `pacto init` help, the dashboard, the member-install manifests, the detected-provider offers and the pacto-operator chart (values comments, NOTES and README) point at the merged pages.

The Reference tab has eight entries: Contract, CLI, MCP, Delivery settings, Operational graph, Kubernetes, Refusal codes and Support policy and changelog. The hand-written reference pages each merge into their section page, one section per former page with its anchors kept, and every former URL redirects to its section. The generated CLI and refusal pages are titled "CLI" and "Refusal codes".

The docs site serves `llms.txt` as an index of these docs for agents and `llms-full.txt` as the agent context followed by the pages an agent needs; the text `pacto skills` prints moves to `agent-context.txt`, and the `pacto skills` help says so. Connect an agent now walks through what an agent receives and how it changes your platform.
