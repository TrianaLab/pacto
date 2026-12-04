# Delivery reference: waves

A Stage that sets `gates.waves` ships a version in waves across the Stages
that deliver the same service to the same environment in its cluster, in
every namespace. Pacto orders those Stages by cluster,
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
- When Pacto cannot list the Stages, or a verification time was not
  recorded, the promote holds for a person to accept the unknown, with
  `WavesUnknown`.

The plan lists every wave, its Stages with what each did with the version
and the wave the Stage is in, on `pacto delivery plan`,
`pacto_delivery_operation_plan` and `POST /api/delivery/plan`. The verdict
travels in each Stage's signed record. A ladder step can declare the same
waves with a `progressive` gate block (`waves`, `sizes`, `wait`).
