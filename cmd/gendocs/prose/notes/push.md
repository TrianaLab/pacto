If the tag already holds the same content, `pacto publish --ref` succeeds and writes nothing. If it holds different content, `pacto publish --ref` refuses with a non-zero exit and writes nothing. Use `--force` to overwrite.

!!! note "`--values` has no `-f` shorthand on push"
    On every other override-taking command `-f` is the shorthand for `--values`. On `pacto publish --ref`, `-f` is `--force`, so `--values` must be spelled out in full here.
