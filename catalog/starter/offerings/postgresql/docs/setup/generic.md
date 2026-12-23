# Set up postgresql on a database outside the platform

A service may use a PostgreSQL database the platform does not provision,
such as a project on Neon's free plan. The platform then neither creates
nor backs up the database: the service names it as an external dependency
and reads the same connection keys a claim of this offering gives, from a
Secret you create.

1. Create the database at the provider and copy its connection string.
   Neon's free plan needs no payment method and gives each project 1 GB of
   storage and 100 compute-unit hours a month. Past either limit Neon
   blocks writes or pauses the compute until the next month
   (https://neon.com/pricing, read 2026-12-23).

2. Store the connection in the service's namespace, with the keys every
   adapter of this offering writes: `uri`, `host`, `port`, `dbname`,
   `user` and `password`. Type the values from your own terminal so they
   stay out of your shell history and out of any agent:

   ```bash
   read -rs URI && read -r HOST && read -r DBNAME && read -r DBUSER && read -rs PASSWORD && \
   kubectl create secret generic orders-database-app -n <namespace> \
     --from-literal=uri="$URI" --from-literal=host="$HOST" --from-literal=port=5432 \
     --from-literal=dbname="$DBNAME" --from-literal=user="$DBUSER" --from-literal=password="$PASSWORD" && \
   unset URI PASSWORD
   ```

3. Name the database as an external dependency in the service's
   `pacto.yaml`, instead of a configuration from this offering, and give the
   workload the Secret's keys as environment variables:

   ```yaml
   dependencies:
     - name: postgresql
       external: true
       required: true
       version: "17"
   ```

## Risks

- The platform takes no backup of an external database. Neon's free plan
  keeps 6 hours of history for a restore.
- A plan that adds the database shows no cost for it, because the platform
  does not create it. Past the free plan the provider bills its own
  account.

## Check the setup

```bash
kubectl get secret orders-database-app -n <namespace> -o go-template='{{range $k, $v := .data}}{{$k}}{{"\n"}}{{end}}'
```

When the six keys are listed, the service can connect.
