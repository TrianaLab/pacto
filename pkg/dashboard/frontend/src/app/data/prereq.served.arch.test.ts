// R15-fields: what a service's blocks need that Pacto does not make, the versions a service accepts, the connection Secret a
// data block gives the workload and a block that keeps no backup are the server's findings (pkg/prereq on the plan of a
// service change and GET /api/fleet/prerequisites; the plan's VersionOutOfRange, ConnectionSecretUnread and NoBackup notes).
// The builder computed each on the client: a semver range parser (versionChecks), a hard-coded list of data models
// (secretChecks), its own backup rule (backupChecks) and the prerequisite rule (data/prereq.ts prereqsOf), so a person read
// findings no server stood behind and the CLI and MCP never saw. A module that writes an object literal carrying one of
// those codes is making one again: the server answers them, and data/served.ts fromServer is the one way to a finding.
// Every .ts and .svelte under src/app (scripts and template expressions); tests, typetests and testkits left out. ARCH_SRC
// points it at another checkout (the pre-fix tree).
import { it, expect } from 'vitest';
import ts from 'typescript';
import { sources, lineOf } from '../arch.testkit.ts';

const SERVED = new Set(['HostNeedsDnsRecord', 'GatewayNotRunning', 'WorkloadNeedsTls', 'GatewayCertMissing', 'NoBackup', 'VersionOutOfRange', 'PROVISIONING_NONCONFORMANT', 'ConnectionSecretUnread']);
const skip = (rel: string) => !rel.startsWith('app/') || /\.(test|typetest|testkit)\.ts$/.test(rel);

it('no module under src/app builds a finding the server answers', () => {
  const found: string[] = [];
  for (const { sf } of sources(skip)) {
    const visit = (n: ts.Node): void => {
      if (ts.isPropertyAssignment(n) && ts.isObjectLiteralExpression(n.parent) && (ts.isIdentifier(n.name) || ts.isStringLiteral(n.name)) && n.name.text === 'code' &&
        ts.isStringLiteralLike(n.initializer) && SERVED.has(n.initializer.text)) found.push(lineOf(sf, n));
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  expect(found, 'a finding the server answers, built on the client: read it from the plan or GET /api/fleet/prerequisites (data/served.ts fromServer)').toEqual([]);
});
