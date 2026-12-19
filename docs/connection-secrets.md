# Connection Secrets

A claim gives the consuming workload what the `outputs` of the binding that
renders it declare in `producers.yaml`: connection keys in a Secret, an
identity binding or a secrets-store. That is the offering's own file, or
the file of the adapter it binds when it implements an interface. Pacto
wires a connection only for declared keys and their Secret.

## Declare the outputs

```yaml
outputs:
  keys: [host, port, username, password]
  secret: "{name}-conn"     # {name} is the claim's resource name
  keyMap: {username: user}  # optional: username is read from the Secret's key user
```

- `keys` names the connection keys the Secret holds.
- `secret` names the Secret the producer writes them to in the service's
  namespace. `{name}` stands for the claim's resource name, the composite's
  `metadata.name`.
- `keyMap` names the Secret key each connection key is read from when they
  differ. An adapter maps its interface's keys to the platform's.

A file that declares only `outputs` names no producer: a catalog package the
platform team installs makes the offering. An offering that implements an
interface declares no `outputs`; its adapters do. The adapters of the
starter `postgresql`, `oidc-auth`, `cache`, `bucket`, `queue` and `vcluster`
interfaces declare `<resource>-app`, `<resource>-oidc-client`,
`<resource>-valkey-auth`, `<resource>-s3`, `<resource>-nats` and `<resource>-kubeconfig`. A hosted producer
composes the Secret named from the composite's `metadata.name`, so its
offering declares `secret: "{name}"`.

The connection Secret `outputs.secret` names is the only core Secret a
producer may compose. The offering plan checks it before apply, the
conformance kit checks it in its render and live legs, and the provider
adapter checks it after apply. Any other composed Secret, an internal one
too, is `ProducerResourceNotAllowed`. Outputs that name keys but no `secret`
allow no composed Secret.

The live leg reads the keys of that same Secret, whichever status field
reports it, such as `secretName` or vcluster's `kubeconfigSecret`. For
outputs that name no `secret` it reads the Secret at the composite's
`secretName` status, else its `writeConnectionSecretToRef`.

A configuration whose offering declares no keys and Secret, no identity and
no secrets-store gets no connection. `pacto check`, `pacto validate` and the
provision plan of `pacto delivery plan` note it with
`ConnectionOutputsUndeclared`, an info code that names the configuration and
how to declare the outputs. For an implementing offering the note names
each bound adapter that declares none. The starter `http-route` and
`certificate` adapters declare no Secret.

## How Pacto wires a connection

In platform mode Pacto adds one patch to the Kustomization it created for a
managed Stage, and mediation accepts no other patch there. For each
connection the patch gives an `env` entry per key and a pod volume named like
the Secret that projects each key at its own name, for a workload that mounts
it. The consuming configuration's `env` can rename the variable a key lands
in (see [Name what the app reads](#name-what-the-app-reads)).

The patch goes to the workload's only container, whatever its name, at the
pod template of its kind (a CronJob's under `jobTemplate`). When the workload
has several containers it goes to the one named like the service. With none
of that name the promote is refused with `ConnectionContainerAmbiguous`.

When Pacto cannot read the containers, or the Secrets the version gives, the
promote holds for a person with `ConnectionContainersUnread` and the existing
patch stays. Pacto removes the patch only for a version that gives no
connection Secret.

Anywhere else `pacto delivery plan` prints the snippet to add, and Resources
reads `wired: yes`, `no` or `unknown` from whether the workload references
the Secret.

## How the variables are named

Pacto names each variable by the configuration and the key, each in upper
snake case (upper case, each run of other characters one `_`), joined by
`_`:

| Configuration | Key | Variable |
|---|---|---|
| `database` | `uri` | `DATABASE_URI` |
| `cache` | `password` | `CACHE_PASSWORD` |
| `backups` | `AWS_ENDPOINT_URL` | `BACKUPS_AWS_ENDPOINT_URL` |
| `jobs` | `NATS_URL` | `JOBS_NATS_URL` |

The prefix is the configuration's name, which a contract gives once, so two
databases never share a variable, and a key two offerings both give, such as
`password`, lands in two variables. The patch reads each key by name with
`secretKeyRef`: an `envFrom` entry would give every key of the Secret
unprefixed, and its `prefix` keeps a key such as `uri` in lower case.

## Name what the app reads

A claim of an offering gives the workload the connection keys its outputs
declare, in the Secret they land in. The workload reads each key as the
environment variable [named above](#how-the-variables-are-named). `env`
gives a key another name, the one the app expects:

```yaml
configurations:
  - name: database
    ref: oci://ghcr.io/acme/catalog/interfaces/postgresql:1.1.0
    required: true
    env:
      uri: DB_URL    # the app reads the key uri as DB_URL
```

Each key must be one the offering gives the workload: the `outputs.keys` of
the interface the ref names or the offering implements, else the keys and
`keyMap` of the offering's `producers.yaml`. Each name must be a valid
environment variable name that no other key is read as. A key the offering
does not give, or a name another key already has, is
`ConnectionEnvInvalid`. A key left out keeps the name Pacto gives it. The promoter's
connection patch then gives the workload's container one `env` entry per
key, each a `secretKeyRef` to the Secret's key. `env` needs pactoVersion 2.6
(`NEEDS_PACTO_2_6` otherwise).

The dashboard reads what a connection gives the app from
`GET /api/block/connection`, and the service builder sets `env` through the
service edit `add_configuration_refs`.
