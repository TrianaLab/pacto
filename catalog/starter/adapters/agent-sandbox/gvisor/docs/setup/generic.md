# Set up agent-sandbox on any cluster

1. Install gVisor on the nodes that run sandboxes and create its
   RuntimeClass (for the `kata` class, install Kata Containers and its
   RuntimeClass `kata` instead):

   ```bash
   kubectl apply -f - <<'EOF'
   apiVersion: node.k8s.io/v1
   kind: RuntimeClass
   metadata: {name: gvisor}
   handler: runsc
   EOF
   ```

2. Install the agent-sandbox controller and its extensions from the
   project's release manifests:

   ```bash
   kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/latest/download/manifest.yaml
   kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/latest/download/extensions.yaml
   ```

## Check the setup

```bash
kubectl get runtimeclass gvisor
kubectl get crd sandboxtemplates.extensions.agents.x-k8s.io sandboxwarmpools.extensions.agents.x-k8s.io
```

When both answer, mark the readiness claim `setup-agent-sandbox-controller` done.
