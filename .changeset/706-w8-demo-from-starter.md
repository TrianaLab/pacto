---
"@pacto/core": minor
"@pacto/starter-catalog": minor
---

The browser demo is seeded from the starter catalog as it ships, and an offering of your own that replaces a starter offering says so.

- An offering row of the platform's own whose name a starter catalog offering holds carries `replaces`: the starter offering the import leaves out for it. The CLI, MCP and the dashboard read it from the offering entity.
- One rule decides what an import keeps (`catalogpack.Keeps`): the target repository holds the entry's version or, on the installation's starter import, any version.
- `catalog/starter` exports `FS`, the catalog's entries as they ship, and `OfferingNames`, and reads each adapter entry's interface and adapter key. A fleet build names the starter offerings through `BuildOptions.StarterOfferings`.
- The demo holds every starter interface, adapter, offering and golden path at its catalog version, unless the platform holds its own. Every offering it publishes is signed by a publisher the installation trusts, so every starter offering can be requested as on a real install.
- The demo adds the story "See who a change breaks", a small fleet at `?fleet=small` (two services of one team on the starter ladder), a seeded agent draft for team payments and the observability stacks through a gateway made from the starter `shared-gateway` golden path.
