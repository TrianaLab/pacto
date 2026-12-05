# agent-service

An AI agent as a service. A service created from this golden path starts
with:

- an `mcp` interface, `interfaces/tools.json`: the tools the agent offers,
  its tool scope;
- an `agent-sandbox` claim, where the agent's code runs;
- a `model` claim, the model it calls within its quota;
- a `secrets-store` claim, the keys it reads;
- an `observability` claim, where its telemetry goes;
- a minimal agent in Go, Python, Java, Node or .NET and a CI workflow.

The CI workflow is a sensitive file: `pacto init --from` asks a person to
confirm it, and an agent's draft holds it for a person.

## Variables

| Variable | Tier | Values |
|---|---|---|
| `requestsPerMinute` | tunable | 1 to 600, default 60 |
| `warmPoolSize` | tunable | 0 to 10, default 1 |
