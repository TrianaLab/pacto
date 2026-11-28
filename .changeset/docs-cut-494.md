---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

Pacto now opens with one headline and one sentence everywhere a reader or an agent meets it first. The headline is "Let agents change your platform safely." and the sentence is "Pacto is the control plane for what agents and people change in your platform: every change goes through a contract and is planned and checked against who it affects before it applies." `pacto --help`, the MCP server instructions, the `pacto_schema` description, the README, the docs landing page and the pacto-operator chart description carry it, followed by the operational context that makes the checks possible and three rungs: see what runs; gate every change; deliver through Stages, on top of your platform or in platform mode. The landing's install command gets a copy button. The chart's `fingerprints.promoters` description and README say platform where they said IDP, and the platform mode reference moves to `integrations/kubernetes/delivery-platform/`. MANIFEST tenet 8 now reads that when acting is opted in, Pacto acts only through declared, planned, gated and refusable operations. No flag, route, MCP tool, Helm value or contract field changes.
