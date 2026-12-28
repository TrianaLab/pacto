---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

The README, the docs landing page and MANIFEST now open with the headline and sentence `pacto --help` and the MCP server instructions carry: "Let agents change your platform safely." and "Pacto is the control plane for what agents and people change in your platform: every change goes through a contract and is planned and checked against who it affects before it applies." The landing's install command gets a copy button. MANIFEST tenet 8 now reads that when acting is opted in, Pacto acts only through declared, planned, gated and refusable operations. No flag, route, MCP tool, Helm value or contract field changes.

The documentation is reorganised by reader job, with far fewer pages: Get started (try the demo, quickstart, connect an agent), Use Pacto (one page per job), Run Pacto, Understand and Reference. Merged pages keep their old URLs through redirects. The pages wave 8 added on its own (From GitOps to OCIOps, Pacto with Argo CD, Pacto with Flux, Change settings, waves, error budget, interfaces and adapters, connection Secrets, child installations, vulnerabilities and post-quantum readiness) merge into the same job and reference pages. Offer a building block to teams walks through the five levels of building (service, offering, interface, adapter, producer and scope), and How Pacto works and the glossary name the levels. Diagrams are drawn at build time, so no page loads a diagram runtime.

The Reference tab has eight entries: Contract, CLI, MCP, Delivery settings, Operational graph, Kubernetes, Refusal codes and Support policy and changelog. The hand-written reference pages each merge into their section page, one section per former page with its anchors kept, and every former URL redirects to its section. The generated CLI and refusal pages are titled "CLI" and "Refusal codes".

Beside `llms.txt`, the agent context `pacto skills` prints, the docs site serves `llms-full.txt`: the agent context followed by the pages an agent needs. Connect an agent now walks through what an agent receives and how it changes your platform.
