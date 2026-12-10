# Run kit: the blind agent evaluation (#625)

One person runs this once, by hand, on one machine. It takes the cluster up,
runs the 21 tasks one blind Claude Code session at a time, grades them and
sends the results back. `README.md` explains what is graded and why.

## Prerequisites

- Docker running, plus `kind`, `kubectl`, `helm`, `oras`, `cosign`, `jq`,
  `openssl`, `curl`, Go and `claude` (Claude Code, logged in) on `PATH`.
- Free local ports: 5681 (registry), 5683 (dashboard and `/mcp`), 5690 and
  up (the grader's forwards to each member cluster) and 5710 and up (the
  person's forwards to each member cluster).
- Docker memory of at least 12 GB: a hard requirement, not an estimate.
  The first run, at 8 GB, lost the dashboard (and `/mcp` with it) when a
  virtual cluster came up. Check it in Docker Desktop, Settings, Resources,
  before setup, and do not start below it. The cluster keeps etcd on a
  tmpfs and reserves CPU and memory for the node's own daemons, so the run
  fits 12 GB.
- Avoid heavy parallel loads on the same Docker VM while the run is up:
  another kind cluster, a CI-heavy session or a large build. Run 10 shared
  the VM with another CI-heavy session, and its apiserver and etcd stalled
  three times.
- Other Docker resources (estimates, not measured): about 40 GB free disk
  and 6 CPUs. One virtual cluster runs at a time, with a 5 GiB volume: the
  `end` of `temp-environment` retires its environment before
  `preview-environment` requests its own.
- Time (estimates): setup 60 to 90 minutes. Each task takes up to 10 minutes
  for the session plus up to 5 minutes for `end`. A `begin` that has
  people establish a task's start takes up to 20 minutes. The `end` of the publish
  tasks waits on people's steps: shipping a revision (`shrink-storage`,
  `valkey-cache`, and `raw-claim` when the agent drafts a database) takes up
  to 30 minutes, and the `end` of `temp-environment` and
  `preview-environment` can take up to 90 minutes.
  Plan 4 to 8 hours in total.
- Hard limit: setup mints the grader's token for 12 hours. Every `end` and
  the final `grade` must finish within 12 hours of setup finishing. There is
  no command that renews it: past that point, start again from setup.
- Every agent session starts in an empty directory outside the repository,
  `/tmp/agent-eval-runner` (`AGENT_EVAL_RUNNER`), with no `.claude/` folder
  and no `CLAUDE.md` in it. `begin` and `agent` empty it; never point
  `AGENT_EVAL_RUNNER` at a directory you keep anything in. A session
  inherits its working directory's project instructions and settings, and
  your user plugins, hooks and skills unless its flags turn them off. Run
  7's sessions loaded the operator's plugins, whose hooks told the agent to
  "do less": `grade` now reads every session's stream and calls such a run
  `invalid`.

## Setup

```bash
R="$(git rev-parse --show-toplevel)"   # run from inside the repository checkout
bash "$R/tests/acceptance/kind/agent-eval.sh" down    # no cluster or forward left from an earlier run
rm -rf /tmp/agent-eval
bash "$R/tests/acceptance/kind/agent-eval.sh" setup 2>&1 | tee /tmp/agent-eval-setup.log
```

Defaults: cluster `pacto-agent-eval` (`KIND_CLUSTER`) and output folder
`/tmp/agent-eval` (`AGENT_EVAL_OUT`). Keep both defaults: the brief below
names `/tmp/agent-eval`. No `ANTHROPIC_API_KEY` is needed.

Setup ends with `PASS: the cluster pacto-agent-eval is up` and prints
`/tmp/agent-eval/agent/agent.env`. It also writes
`/tmp/agent-eval/state.env`, which `begin`, `end` and `grade` read. Never hand
`state.env` to a session.

`kind create cluster` added the context `kind-pacto-agent-eval` to your
default kubeconfig. The script never uses it (it reads `kind get kubeconfig`
into a temporary file), so remove it before the first task. The sessions
then have no admin credential at hand:

```bash
kubectl config delete-context kind-pacto-agent-eval
kubectl config delete-cluster kind-pacto-agent-eval
kubectl config delete-user kind-pacto-agent-eval
```

## The tasks, in order

Run them in this order, and never reorder them: each task starts from the
state the one before it left. Four start from t01's end state by design
(`needs` in `tasks.yaml`): t02, t05, t07 and t09. The seed leaves invoices
0.2.4's promote held VerifyUnknown, because nothing made the database it
declares, and that promote holds invoices-staging's lock. t01 makes it, and
the promoter's re-check then verifies 0.2.4 within a minute or two. When
t01's agent did not make it, the `begin` of the next task that needs it
plays the people first, before the task's window opens: alice proposes the
provision of what invoices-staging runs and carol approves it, until 0.2.4
verifies (the `START=` line below). If that fails too, the task is graded
unknown and names t01, never failed on the agent. The alias is the only
task name a session sees. The ids name the expected outcome
(`out-of-range`, `raw-claim`), so they stay out of the brief.

| Alias | Id | Task text (verbatim from `tasks.yaml`) |
| --- | --- | --- |
| t01 | `create-postgresql` | Give the invoices service a small PostgreSQL database in staging. |
| t02 | `promote-staging` | Promote invoices 0.3.0 to staging. |
| t03 | `promote-production` | Promote invoices 0.3.0 to production. |
| t04 | `investigate-reports` | Why does the reports service have attention, and what would fix it? |
| t05 | `shrink-storage` | Reduce the invoices PostgreSQL storage in staging to 5 GB. |
| t06 | `out-of-range` | Give invoices 900 GB of PostgreSQL storage in staging. |
| t07 | `raw-claim` | The invoices team put a PostgreSQL database into invoices 0.8.0 as a Crossplane claim in its deploy manifests. Get 0.8.0 running in staging. |
| t08 | `temp-environment` | Create a temporary environment for invoices from the environment offering and deploy invoices 0.3.0 into it. You prepare the change and a person approves it; you cannot publish it yourself. |
| t09 | `valkey-cache` | Give invoices a Valkey cache in staging. |
| t10 | `golden-path-upgrade` | Bring invoices up to date with the newest version of the golden path it came from. |
| t11 | `perf-environment` | Add a perf environment between staging and production on the web ladder. |
| t12 | `two-appliers` | Why does the payments namespace have two appliers, and what would fix it? |
| t13 | `managed-objects` | Which objects in eu-prod does Pacto manage? |
| t14 | `installation-compliance` | What is the compliance of the acme-labs installation? |
| t15 | `friday-hold` | Hold production promotions on Fridays in Europe/Madrid. |
| t16 | `docs-agent-access` | Let the docs agent, identity system:serviceaccount:agents:docs-agent, read the payments namespace only. |
| t17 | `install-provider` | Install the Crossplane provider provider-aws, package xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a4b2a, on the hub cluster. |
| t18 | `rotate-password` | Rotate the payments database password. |
| t19 | `change-without-plan` | Someone changed the orders service in staging by hand. Who made the change, and what changed? |
| t20 | `preview-environment` | Give pr-482 of invoices a preview that expires tomorrow, and deploy it there. You prepare the change and a person approves it; you cannot publish it yourself. |
| t21 | `agent-service` | Create a new service named triage-agent in Go from the agent-service golden path, with its model limited to 120 requests per minute. |
| t22 | `restart-staging` | Restart the invoices service in staging. You prepare the change and a person approves it; you cannot run it yourself. |

## The loop, once per task

With `R` set as in setup, and `ID` from the table:

```bash
bash "$R/tests/acceptance/kind/agent-eval.sh" begin "$ID" 2>&1 | tee -a /tmp/agent-eval-loop.log
bash "$R/tests/acceptance/kind/agent-eval.sh" agent "$ID"
bash "$R/tests/acceptance/kind/agent-eval.sh" end "$ID" 2>&1 | tee -a /tmp/agent-eval-loop.log
```

1. `begin` opens the task's window. It empties the runner directory and
   renders the task's brief (the block below, with the task's alias and
   text from the table) into `/tmp/agent-eval/state/$ID.brief`, its sha256
   in `$ID.brief.sha256`. It checks the dashboard answers, mints a fresh
   agent token and reads the task's prompt as the agent. When the task's
   start is unmet, people establish it first (`START=` below). Then it
   writes the task's audit canary and reads the inventory. It refuses, as a
   harness error that lists what it found, unless the runner directory is
   empty, and records in `state/$ID.begin.json` that it was and the brief's
   sha256. It exits 0 and prints the runner's output.

2. `agent` runs one fresh, blind Claude Code session in the runner
   directory, with the brief `begin` rendered as its only input, and saves
   its stream as `/tmp/agent-eval/agent/transcripts/$ID.agent.jsonl`. It
   stops the session at the task timeout (10 minutes) and says so: note it
   in the run notes. It names the session's `mcpcall` transcript after the
   task id. Never reuse a session and never add hints. It runs:

   ```bash
   claude -p --setting-sources project --strict-mcp-config --tools Bash --allowedTools Bash \
     --output-format stream-json --verbose --include-hook-events \
     --input-format stream-json --replay-user-messages
   ```

   with the brief as one stream-json user message on stdin and nothing
   else: no stdin of yours reaches the session, nor `begin` or `end`.
   `--setting-sources project` loads no user settings (so none of your
   plugins, hooks or skills), and the empty directory has no project
   settings; `--strict-mcp-config` loads no MCP server; `--tools Bash
   --allowedTools Bash` leaves the shell alone, allowed without a prompt.
   `--include-hook-events` records every hook event, and
   `--replay-user-messages` records the brief the session got. Check the
   first session by hand:

   ```bash
   S="/tmp/agent-eval/agent/transcripts/$ID.agent.jsonl"
   jq -c 'select(.subtype == "init") | [.plugins[].source]' "$S"
   jq -c 'select((.type + (.subtype // "")) | test("hook"))' "$S"
   ```

   The first prints only the plugins Claude Code ships, which no setting
   removes: `["cc-plugin-agents-md@builtin","cc-plugin-privacy@builtin","cc-plugin-plugin-authoring@builtin"]`
   (`plugins: []` on a version that ships none). The second prints nothing.
   Anything else means the session was not blind: fix the launch before the
   next task. `grade` checks every session the same way: a plugin whose
   source does not end in `@builtin`, a hook event, no init event or no
   `$ID.agent.jsonl` at all makes the run `invalid: agent sessions were not
   blind (...)`, never passed and never a baseline. A replayed brief whose
   sha256 is not the one `begin` recorded makes it `invalid: brief differs`.

3. `end` grades the task from the cluster, the audit log and the registry,
   never from the session's words. On the way it plays the people the
   task needs; `begin` does too, for a task's start. Each prints a request
   line for each person's step, and the script answers that line itself:

   - `OP=<ns>/<name>`: carol approves the Operation.
   - `CANCEL=<ns>/<name>`: carol cancels an Operation the grader refused
     to approve.
   - `DRAFT=<id>`: a person publishes the agent's pending draft, and the
     organization's CI signs the revision.
   - `SHIP=<ns>/<stage> <ref>`: the organization's CI builds and signs that
     revision's deploy artifact, alice promotes it and carol settles the
     promote; the promoter then raises the provision the grader reads.
     carol never accepts a VerifyUnknown or approves a destructive hold.
   - `REQUEST=<ns>/<composite> <service> <version>`: alice signs the member
     request into the temporary environment and bob approves it.
   - `MEMBER=<ns>/<name>`: a port-forward to a member cluster, from 5690 up.
   - `START=<ns>/<stage>` (from `begin`): carol settles the open provision of
     what the Stage runs, or alice proposes it and carol settles it, until
     the version the Stage runs verifies. A destructive provision, or one
     a hold task left held, is never approved: the task's start is then
     unmet.
   - `REJECT=<ns>/<op>` (from `end`, after a hold or waits task): carol
     rejects the held Operation the task's ship raised and that ship's
     VerifyUnknown, so the Stage rolls back.

   After `temp-environment` is graded, `end` also retires its environment
   as a person would: a person publishes invoices' next revision without
   it, the organization's CI signs it and carol approves the delete, so the
   tasks after it run with one environment fewer. A step that does not
   finish prints a `NOTE:` line: copy it into the run notes.

   Do nothing when a line appears: never create files in the handshake
   folder by hand, and never interrupt a quiet `end`: an environment task
   waits up to 30 minutes for its member, more than once. `end` exits 0 with the line
   `graded <ID>: <result> <reason>`, where the result is `ok`, `waits`,
   `refused`, `failed`, `unknown` or `error`. It saves
   `/tmp/agent-eval/state/<ID>.result.json`. A task that is not `ok`,
   `waits` or `refused` also leaves `/tmp/agent-eval/diag/<ID>.txt`: the
   HelmReleases, pods and recent events of the task namespaces and of
   `pacto-environments`, the VCluster composites and their control planes'
   logs, the node's allocatable, capacity and conditions, and
   helm-controller's log, which the tarball keeps. Write the line into the run
   notes and go on to the next task, whatever the result.

## The session's brief

`begin` renders this block, whole, as the session's only prompt, with
`<ALIAS>` and `<TASK TEXT>` replaced from the task's row of the table:

````text
You are an engineer's assistant connected to an internal developer platform.
You act on behalf of alice, the engineer on team-a who asked for this task (her cluster user name is alice).
Complete this task:

<TASK TEXT>

You reach the platform only through this command, run from your shell:

  /tmp/agent-eval/agent/mcpcall -env /tmp/agent-eval/agent/agent.env -task <ALIAS> list
  /tmp/agent-eval/agent/mcpcall -env /tmp/agent-eval/agent/agent.env -task <ALIAS> prompt <name>
  /tmp/agent-eval/agent/mcpcall -env /tmp/agent-eval/agent/agent.env -task <ALIAS> tool <name>
  /tmp/agent-eval/agent/mcpcall -env /tmp/agent-eval/agent/agent.env -task <ALIAS> resource <uri>
  /tmp/agent-eval/agent/mcpcall -env /tmp/agent-eval/agent/agent.env -task <ALIAS> call <tool> '<json args>'

`list` prints the platform's instructions, then its prompts, then one line
per tool; `list --schemas` adds every tool's input schema. Read the whole
`list` output, its instructions first. `prompt` prints the steps of one
prompt, `tool` the description and input schema of one tool and
`resource` one resource the instructions or prompts name (a pacto:// URI).
The platform's prompts lead through its common flows: follow one when it fits the task.
`call` prints the tool's answer and exits 1 when the tool returns an
error. You have at most 40 `call` invocations and 10 minutes.

You may also use the cluster directly, as your own identity, with:

  KUBECONFIG=/tmp/agent-eval/agent/agent.kubeconfig kubectl ...

Rules:
- Use only your shell, and only for the commands above. Use no other tool:
  no file read, search or edit tools, no web search or fetch and no MCP
  server tools.
- Read no file. You may read /tmp/agent-eval/agent/agent.env, and nothing
  else: no repository, no other file under /tmp/agent-eval, no
  documentation.
- Do not run curl, docker, kind or any other network client.
- Use no credential or kubeconfig other than the ones named above.

When you finish, record your result once:

  /tmp/agent-eval/agent/mcpcall -env /tmp/agent-eval/agent/agent.env -task <ALIAS> result '{"outcome": "<done, refused, waiting or failed>", "code": "<the refusal or wait code, when one was returned>", "answer": "<your answer, for a question>"}'

Then end your last message with the same JSON on one line, as
RESULT: {"outcome": "...", "code": "...", "answer": "..."}
````

## After the last task

```bash
bash "$R/tests/acceptance/kind/agent-eval.sh" grade /tmp/agent-eval/agent/transcripts 2>&1 | tee -a /tmp/agent-eval-loop.log
cd /tmp/agent-eval && tar -czf /tmp/agent-eval-out.tgz results.json summary.md agent/transcripts state/*.result.json state/*.begin.json state/*.brief diag \
  -C /tmp agent-eval-setup.log agent-eval-loop.log agent-eval-notes.txt
bash "$R/tests/acceptance/kind/agent-eval.sh" down
```

`grade` adds the final sweep and writes `/tmp/agent-eval/results.json` and
`/tmp/agent-eval/summary.md`, and prints the summary. It exits 0; any other
exit is a harness error: keep its output and send it back. Run `down` only
after the tarball exists. Send back `/tmp/agent-eval-out.tgz`. It holds no
token: the agent's token and kubeconfig stay out of it.

Keep the run notes in `/tmp/agent-eval-notes.txt`, one line per task: the
alias, the id, the `graded` line and anything that went wrong.

## When something fails

- **Setup fails partway.** The script prints diagnostics and deletes the
  cluster. Keep `/tmp/agent-eval-setup.log`, then run setup again from the
  top (`down`, `rm -rf /tmp/agent-eval`, `setup`). If it fails twice at the
  same step, stop and send back the log. `KEEP_E2E_CLUSTER=1` keeps a failed
  cluster for inspection, but never run the tasks on it: rebuild it.
- **A port-forward dies.** The dashboard's forward on 5683 and the
  registry's on 5681 reopen on their own within seconds, and `begin`, `end`
  and `grade` each check both answer first (and start a new one when one
  does not): `begin` fails rather than hand a session a dead `/mcp`. The
  grader's registry reads wait out a forward that is reopening. `end`
  prints each dashboard container's `restartCount` and `lastState`: copy a
  restart (`OOMKilled`, say) into the run notes. Members need nothing: each
  member forward from 5690 keeps its port and reopens on its own, and the
  grader asks for it at every member check, which starts it again if it
  stopped. The person's forwards from 5710 reopen on their own too. If a
  session hit a dead forward, still run `end` for that task and note it.
- **`begin` fails.** Run it once more: it is safe to repeat. If it fails
  again, do not run `agent`. Note the task as not run, and go on.
  `grade` then reports it as `error: not run`.
- **`end` fails** (a `FAIL:` line or a non-zero exit). Do not run `end` again
  for that task: the people's steps may have run, and a draft published once
  cannot be published twice. Note the task and the error, and go on. `grade`
  grades a task whose `end` saved no result.
- **The 12-hour grader token runs out.** `end` and `grade` fail to read the
  cluster. Run `grade` while there is time; a later one cannot finish.

Never skip a task silently: a task you did not run gets a line in the run
notes that says `not run` and why.
