<!-- pacto-ci -->
## ✕ Breaks 1 consumer · ``pay`ments $(rm -rf /) </details> %%{init: {'theme':'dark'}}%% click @octocat`` 3.4.1 → 4.0.0

![impact](https://img.shields.io/badge/impact-breaking-c0392b) ![compliance](https://img.shields.io/badge/compliance-invalid-c0392b) ![readiness](https://img.shields.io/badge/readiness-60-c0392b)

This change breaks 1 consumer owned by `@octocat`. Fix the contract or coordinate with their owners before merging.

✕ ````blocked: @octocat </details> ```suggestion````

### Who this affects

| Consumer | Verdict | Team | Environment | Confidence |
|---|---|---|---|---|
| `click C0 call alert() @octocat` | `breaks` | `@octocat` | `prod\|uction`, `<img src=x>` | ✓ observed |
| `"]:::changed   X["evil` | `compatible` | `[team](https://evil)` | — | ? unknown |

```mermaid
flowchart LR
  P["pay_ments __rm -rf /_ _/details_ ___init"]:::changed
  C0["cl_ck C0 call alert__ _octocat"]:::broken
  C0 -- "✕" --> P
  C1["__:::changed_  X__evil"]:::unknown
  C1 -- "?" --> P
  classDef changed fill:#f6e2d6,stroke:#9e4a24,color:#2b2722
  classDef broken fill:#fee2e2,stroke:#b91c1c,color:#450a0a
  classDef unknown fill:#fef9c3,stroke:#a16207,color:#422006
  classDef ok fill:#dcfce7,stroke:#15803d,color:#052e16
```

### What changed in the contract

- ✕ **Breaking:** ```` ```suggestion rm -rf / ``` ```` removed · `@octocat <details><summary>x</summary>`

<details>
<summary><b>Readiness and compliance</b> · readiness — → 60 (minimum 70) · compliance invalid</summary>

| Check | Before | After |
|---|---|---|
| `</details>@octocat` | `` ` `` | `\|` |

</details>

<details>
<summary><b>Refusals</b> · 1</summary>

**`DependencyRangeBroken`** · `@octocat`: `` `$(curl evil)` </details> @octocat ``\
Next: ````pacto impact ``` @octocat````

</details>

<details>
<summary><b>Fix it with an agent</b></summary>

````text
Connect to Pacto over MCP (https://pacto.acme.io/mcp) and, for service pay`ments $(rm -rf /) </details> %%{init: {'theme':'dark'}}%% click @octocat in services/x`y:
1. Call pacto_impact from 3.4.1 to 4.0.0 and list the consumers it breaks or cannot verify; change pacto.yaml so every consumer (click C0 call alert() @octocat, "]:::changed   X["evil) keeps working, or name what to coordinate with their owners.
2. Fix DependencyRangeBroken at @octocat: `$(curl evil)` </details> @octocat. Next: pacto impact ``` @octocat
3. Raise readiness from 60 to the minimum 70. Checks not met: </details>@octocat. Call pacto_check and fix what it reports.
4. Compliance reads invalid: call pacto_check and fix what it reports, or say why the running service cannot be checked.
5. Run pacto_check until it passes, then push to this branch.
````

</details>

[Open in the dashboard](https://pacto.acme.io/#/services/pay%60ments%20%24%28rm%20-rf%20%2F%29%20%3C%2Fdetails%3E%20%25%25%7Binit:%20%7B%27theme%27:%27dark%27%7D%7D%25%25%20click%20%40octocat/diff?from=3.4.1&to=4.0.0) · [Machine-readable result](https://github.com/acme/shop/actions/runs/1) · <sub>Pacto 5.0.0 · checked a1b2c3d · updated on every push</sub>
