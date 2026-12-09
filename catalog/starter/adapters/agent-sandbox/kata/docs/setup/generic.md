# Set up agent-sandbox-kata on any cluster

1. Install Kata Containers on the nodes that run sandboxes with its
   RuntimeClass `kata`, as the Kata Containers project documents for your
   nodes.

2. Install the agent-sandbox controller and its extensions from the
   project's release manifests:

   ```bash
   kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/latest/download/manifest.yaml
   kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/latest/download/extensions.yaml
   ```

## Check the setup

```bash
kubectl get runtimeclass kata
kubectl get crd sandboxtemplates.extensions.agents.x-k8s.io sandboxwarmpools.extensions.agents.x-k8s.io
```

When both answer, mark the readiness claim `setup-agent-sandbox-controller` done.
