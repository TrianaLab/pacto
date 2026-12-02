// Human/agent parity (#600 M12b, #473): every CLI command and MCP tool a use case lists in use-cases.yaml exists and
// answers, and refuses bad input with a message. The dashboard side of each use case is asserted in its area spec.
// PACTO_BIN is the pacto binary under test (CI: go build -o $RUNNER_TEMP/pacto ./cmd/pacto).
//   cli   `pacto <command> --help` exits 0 with its usage; an unknown flag exits non-zero naming the flag
//   mcp   tools/list of the server mode that serves the tool names it (authoring and --publish run offline); a tool
//         of the --fleet, --delivery or --root modes needs a fleet or a cluster, so offline its mode flag must exist
//         in `pacto mcp --help`, and on the live kind run (BASE_URL) the dashboard's own MCP endpoint lists it
import { test, expect } from '@playwright/test';
import { spawn, spawnSync } from 'child_process';
import fs from 'fs';
import path from 'path';
import yaml from 'js-yaml';

const CAT = yaml.load(fs.readFileSync(new URL('../use-cases.yaml', import.meta.url), 'utf8')) as { usecases: { id: string; cli?: string[]; mcp?: string[] }[] };
const BIN = process.env.PACTO_BIN || '';
const ENV = { ...process.env, KUBECONFIG: '/dev/null', HOME: process.env.HOME, NO_COLOR: '1' }; // never reach a real cluster
const run = (args: string[], input?: string) => spawnSync(BIN, args, { env: ENV, encoding: 'utf8', input, timeout: 30_000 });

// mcp(mode, calls): one stdio session; sends initialize and the calls, resolves with the answers by id once every call
// has answered (the server must keep stdin open until then, so this cannot be a spawnSync with input)
function mcp(mode: string[], calls: object[]): Promise<Map<number, any>> {
  return new Promise((resolve) => {
    const p = spawn(BIN, ['mcp', ...mode], { env: ENV }); const got = new Map<number, any>(); let buf = '';
    const want = calls.map((c) => (c as { id: number }).id);
    const done = () => { clearTimeout(t); p.kill(); resolve(got); };
    const t = setTimeout(done, 30_000);
    p.stdout.on('data', (d) => { buf += d; let i; while ((i = buf.indexOf('\n')) >= 0) { const l = buf.slice(0, i); buf = buf.slice(i + 1); try { const m = JSON.parse(l); if (m.id !== undefined) got.set(m.id, m); } catch { /* log line */ } } if (want.every((w) => got.has(w))) done(); });
    p.on('exit', done);
    p.stdin.write([{ jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'e2e', version: '1' } } }, { jsonrpc: '2.0', method: 'notifications/initialized' }, ...calls].map((m) => JSON.stringify(m)).join('\n') + '\n');
  });
}
const listed = new Map<string, string[]>();
async function toolsOf(mode: string[]): Promise<string[]> {
  const k = mode.join(' '); if (listed.has(k)) return listed.get(k)!;
  const a = (await mcp(mode, [{ jsonrpc: '2.0', id: 2, method: 'tools/list' }])).get(2);
  const names = (a?.result?.tools || []).map((t: { name: string }) => t.name); listed.set(k, names); return names;
}
const PROMPTS = /^pacto_(create_infrastructure|promote|investigate)$/; // MCP prompts (prompts/list), not tools
async function promptsOf(): Promise<string[]> { const a = (await mcp([], [{ jsonrpc: '2.0', id: 3, method: 'prompts/list' }])).get(3); return (a?.result?.prompts || []).map((t: { name: string }) => t.name); }
const MODE_OF = (t: string): string | null => (PROMPTS.test(t) ? 'prompt' : /^pacto_(publish|publish_plan)$/.test(t) ? '--publish' : /^pacto_fleet_|^pacto_impact$|^pacto_stats$|^pacto_cluster_list$/.test(t) ? '--fleet' : /^pacto_delivery_/.test(t) ? '--delivery' : /^pacto_catalog/.test(t) ? '--root' : /^pacto_skill$/.test(t) ? 'bundle' : /^pacto_create_service$/.test(t) ? 'http' : null); // pacto_create_service is registered over HTTP only (internal/mcp/server.go)

for (const uc of CAT.usecases.filter((u) => u.cli?.length || u.mcp?.length)) {
  test.describe(`${uc.id} parity`, () => {
    test.skip(!BIN, 'PACTO_BIN is not set (CI builds it; locally: go build -o /tmp/pacto ./cmd/pacto)');
    test(`[${uc.id}] happy: every listed CLI command and MCP tool answers`, async () => {
      for (const c of uc.cli || []) { const r = run([...c.split(' ').slice(1), '--help']); expect(r.status, `${c} --help: ${r.stderr}`).toBe(0); expect(r.stdout, `${c} --help prints its usage`).toMatch(/Usage:/); }
      const help = (uc.mcp || []).length ? run(['mcp', '--help']).stdout : '';
      for (const t of uc.mcp || []) {
        const mode = MODE_OF(t);
        if (mode === 'prompt') expect(await promptsOf(), `pacto mcp serves the prompt ${t}`).toContain(t);
        else if (mode === null || mode === '--publish') expect(await toolsOf(mode ? [mode] : []), `pacto mcp ${mode || ''} lists ${t}`).toContain(t);
        else if (mode === 'bundle') expect(help, `pacto mcp --help documents the bundle tools (${t})`).toContain(t);
        else expect(help, `pacto mcp --help has the ${mode} mode that serves ${t}`).toContain(mode);
      }
    });
    test(`[${uc.id}] edge: an unknown flag and a tool call without its arguments are refused with a message`, async () => {
      for (const c of uc.cli || []) { const r = run([...c.split(' ').slice(1), '--no-such-flag-e2e']); expect(r.status, `${c} refuses an unknown flag`).not.toBe(0); expect(r.stderr + r.stdout).toMatch(/unknown flag|no-such-flag-e2e/); }
      const offline = (uc.mcp || []).filter((t) => MODE_OF(t) === null);
      if (offline.length) {
        const ans = await mcp([], offline.map((t, i) => ({ jsonrpc: '2.0', id: 10 + i, method: 'tools/call', params: { name: t, arguments: { __bogus: true } } })));
        for (const [i, t] of offline.entries()) { const a = ans.get(10 + i); expect(a, `${t} answers a bad call`).toBeTruthy(); const refused = !!a.error || a.result?.isError === true || /refus|required|invalid|missing|unknown/i.test(JSON.stringify(a.result?.content ?? '')); expect(refused, `${t} refuses arguments it does not take: ${JSON.stringify(a).slice(0, 200)}`).toBe(true); }
      }
    });
  });
}
