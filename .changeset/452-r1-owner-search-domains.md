---
"@pacto/core": patch
---

The free-text owner filter (`owner` on `pacto fleet entities`, `pacto_fleet_entities` and `/api/fleet/entities`) now applies to business domains: asking for domains with an owner search lists the domains in which a matching owner holds a service, as the owner key filter and the owner page already did. It used to be refused as a filter that does not apply. A query that names every kind still gains no domain rows. A block kind that is not available yet (`catalog`) is now refused before any planner runs.
