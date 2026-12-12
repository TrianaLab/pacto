# Set up agent-sandbox-gvisor on any cluster

1. Install gVisor on the nodes that run sandboxes and create its
   RuntimeClass:

   ```bash
   kubectl apply -f - <<'EOF'
   apiVersion: node.k8s.io/v1
   kind: RuntimeClass
   metadata: {name: gvisor}
   handler: runsc
   EOF
   ```

2. Install the agent-sandbox controller and its extensions from the
   project's release manifest (the extensions serve the v1beta1 kinds the
   adapter composes):

   ```bash
   kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v1.0.14/sandbox-with-extensions.yaml
   ```

## Check the setup

```bash
kubectl get runtimeclass gvisor
kubectl get crd sandboxtemplates.extensions.agents.x-k8s.io sandboxwarmpools.extensions.agents.x-k8s.io
```

When both answer, mark the readiness claim `setup-agent-sandbox-controller` done.
