package registrydata

import _ "embed"

// DefaultHarnessesJSON is the embedded Tier 1 declarative harness registry.
//
//go:embed harnesses.json
var DefaultHarnessesJSON []byte
