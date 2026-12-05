# Set up team-cache on any environment

Every instance reads its access key from the Secret `team-cache-access` in
its namespace. Create it once per namespace with your own credentials:

```bash
kubectl -n <namespace> create secret generic team-cache-access --from-literal=key="$(openssl rand -hex 16)"
```

Then provision one instance and wait until it reads Ready: the readiness
claim `setup-cache-access` is done.
