package registrydata

import _ "embed"

// DefaultHarnessesJSON is the embedded Tier 1 declarative harness registry.
//
//go:embed harnesses.json
var DefaultHarnessesJSON []byte

// DefaultAddonsJSON is the embedded declarative MCP add-ons, skills, and role packs registry.
//
//go:embed addons.json
var DefaultAddonsJSON []byte
