// The shell lane's session operations (unified audit round 6, lane shell): signing in and out and the MCP tools this host
// registers, one selector each over the one server call, so the shell's Frame, SignIn and Ask an agent never reach the raw
// client themselves (facts.arch.test.ts).
import { api } from '../../../lib/api.ts';
import { cached } from '../core.ts';
export { ApiError } from '../../../lib/api.ts';
export const signInWithToken: typeof api.signInWithToken = (...a) => api.signInWithToken(...a);
// signOut answers where the browser goes next: a host's sign-out page, or '' to reload here
export const signOut = (): Promise<string> => api.signOut();
// registeredTools: the MCP tools this host serves, read once per page load (null names none read)
export const registeredTools = (): Promise<string[]> => cached('mcp:tools', () => api.agentTools()).then((a) => a.tools ?? []);
