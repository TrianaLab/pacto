package app

// Tagline is Pacto's promise: the first line of pacto --help, of the MCP
// server's instructions, of pacto dashboard --help and of the dashboard's
// Home (TAGLINE in pkg/dashboard/frontend/src/app/kit/kit.ts, pinned equal by
// TestTaglineOpensEveryEntryPoint).
const Tagline = "Let agents change your platform safely."

// Lead says what Pacto is, right after the Tagline.
const Lead = "Pacto is the control plane for what agents and people change in your platform: " +
	"every change goes through a contract and is planned and checked against who it affects before it applies."

// SeeGateDeliver is the path every change takes, as the docs home words it.
const SeeGateDeliver = "Every change an agent or a person makes takes the same path: " +
	"see what it touches, gate it against who it breaks, then deliver it."

// Positioning is the Tagline, the Lead and SeeGateDeliver as one paragraph.
const Positioning = Tagline + " " + Lead + " " + SeeGateDeliver
