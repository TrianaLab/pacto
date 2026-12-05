# Delivery reference: waves

A Stage that sets `gates.waves` ships a version in waves across the Stages
that deliver the same service to the same environment, in every namespace
and in every member cluster. Pacto orders those Stages by cluster,
namespace and name and splits them into `waves` waves. `sizes` lists how
many Stages the waves up to each one cover, for every wave but the last: a
count such as `"1"` or a percentage such as `"25%"`. Without `sizes` the
Stages split evenly.

```yaml
gates:
  waves: {waves: 3, sizes: ["1", "25%"], wait: 30m}
```

`pacto.waves` runs on a promote into a Stage of a later wave:

- While a Stage of an earlier wave has not verified the version, or `wait`
  has not passed since the newest of them verified it (`status.verifiedAt`),
  the promote waits with `WavePending` and moves on its own once they have.
- A version that failed on a Stage of an earlier wave holds the promote for
  a person to approve the next wave, with `WaveFailed`.
- When Pacto cannot list the Stages, cannot read one in another cluster, or
  a verification time was not recorded, the promote holds for a person to
  accept the unknown, with `WavesUnknown`.

When another Stage of the service in the environment, in the same cluster,
declares other waves or none, the `pacto.waves` verdict names it with the
note `WAVES_MISMATCH`: each Stage splits the rollout by its own
`gates.waves`, so declare the same waves on all of them, or once with a
`progressive` gate block on the ladder step. The verdict still judges the
Stage's own waves.

## Waves across member clusters

The promoter reads the Stages of other member clusters from the signed
records each one writes (`status.stream`), verified with the recorder key
the member advertises in its join block. On a hub it reads the members it
approved; on a member, the other members of its hub. A member cannot verify
the hub's records, so a Stage on the hub for the same service and
environment holds a member's promote with `WavesUnknown`: put the Stages of
a multi-cluster rollout on member clusters.

A client plan reads the members' Stages with the same reader when it
knows the hub's detection: `pacto delivery plan --detected`,
`pacto mcp --delivery --detected`, a remote `pacto mcp` started with
`--k8s --detected k8s:<namespace>/<name>`, and a dashboard started with
`--detected` place the Stage in the same wave as the promoter.

A client plan has two limits:

- A client without the hub's detection reads no Stages of other clusters.
  It plans only the Stages of the cluster it reaches, so it can predict a
  wave proceeds where the promoter waits. The promoter's plan decides.
- A client plan on a member cluster cannot check the hub's member list as
  the member's promoter does, so it answers `WavesUnknown` and holds for a
  person where the promoter may proceed. The dashboard does the same when a
  Stage sits in a member cluster the reader may not see.

A client plan only predicts. The promoter judges every promote with its
own reader, so neither limit lets a promote proceed early.

The plan lists every wave, its Stages with what each did with the version
and the wave the Stage is in, on `pacto delivery plan`,
`pacto_delivery_operation_plan` and `POST /api/delivery/plan`. The verdict
travels in each Stage's signed record. A ladder step can declare the same
waves with a `progressive` gate block (`waves`, `sizes`, `wait`).
