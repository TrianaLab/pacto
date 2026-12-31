// The browser demo's "Show me how" help, per area main page: the demo of its user story and the help PageHeader.svelte
// shows in place. Loaded only where a host runs the demos (boot.js: __pactoShowMe).
export const SHOW_ME: Record<string, [demo: string, help: string]> = {
  '': ['fix', 'Home lists what your teams have to do. Decide waits for your answer, Fix is something broken and Review is worth a look. Open Why? on an item to see its cause, or Fix to change it.'],
  delivery: ['delivery', 'Delivery shows each change on its way to production. A change waits at a gate until its checks pass or a person approves it. Open a change to see why it waits and what to do next.'],
  offerings: ['request', 'Offerings are the databases, caches, queues and more that your platform team runs. Pick one and choose Request to add it to a service, or start a new service from a golden path.'],
  'build/offer': ['offer', 'An offering is something your platform team runs for other teams. Build one from an interface, pick the adapter each environment uses, then publish it so teams can request it.'],
  'build/path': ['environment', 'The ladder is the order a change moves through your environments, from test to production. Add an environment, place it on the ladder, then publish the change.'],
  'build/service': ['preview', 'Change a service here: add what it uses, try the change in a temporary environment, then publish it.'],
};
