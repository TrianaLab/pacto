# Set up queue-nats-jetstream on any cluster

The natsJetstream adapter runs one NATS server with JetStream per queue in
the service's namespace from plain Kubernetes objects. No Crossplane
provider and no cloud account is needed.

1. Apply the `queue-nats-jetstream` Configuration package of this catalog.
   It depends on the `queue` package, which installs the interface's XRD.

## Check the setup

```bash
kubectl get crd queues.catalog.pacto.trianalab.io
kubectl get composition queue-nats-jetstream
```
