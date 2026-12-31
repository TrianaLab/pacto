// The one population of services every count and list of them reads, as pkg/fleet ServicesFilter defines it for the served
// facts (services, services.declared, services.inferred): services, golden paths left out. A list of the declared services
// that kept the golden paths (template services) answered a total two above services.declared, so no label of the page
// stated its total (stress: build, build-service, offering-create, service-edit). population.test.ts holds every read.
export const servicesQ = (declaration: 'declared' | 'inferred') => ({ kinds: ['service'] as ['service'], template: 'exclude' as const, declaration });
