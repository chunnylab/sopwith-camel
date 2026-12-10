package registry

import (
	"encoding/json"
	"fmt"
	"slices"

	registrydata "github.com/sopwith-camel/sopwith-camel/registry"
)

const (
	StrategyJSONMerge   = "json_merge"
	StrategyTOMLUpsert  = "toml_upsert"
	StrategyWrapperShim = "wrapper_shim"
)

type InstallMethod struct {
	Kind     string   `json:"kind"`
	Command  string   `json:"command"`
	Requires []string `json:"requires,omitempty"`
}

type YoloSpec struct {
	Strategy   string            `json:"strategy"`
	ConfigPath string            `json:"configPath,omitempty"`
	YoloPatch  map[string]any    `json:"yoloPatch,omitempty"`
	SafePatch  map[string]any    `json:"safePatch,omitempty"`
	YoloToml   map[string]string `json:"yoloToml,omitempty"`
	SafeToml   map[string]string `json:"safeToml,omitempty"`
	ShimDir    string            `json:"shimDir,omitempty"`
	YoloArgs   []string          `json:"yoloArgs,omitempty"`
	Note       string            `json:"note,omitempty"`
}

type Harness struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Vendor      string          `json:"vendor"`
	Description string          `json:"description"`
	Binary      string          `json:"binary"`
	Homepage    string          `json:"homepage,omitempty"`
	AuthHint    string          `json:"authHint,omitempty"`
	RefusesRoot bool            `json:"refusesRoot,omitempty"`
	Install     []InstallMethod `json:"install"`
	Update      []InstallMethod `json:"update,omitempty"`
	Uninstall   []InstallMethod `json:"uninstall,omitempty"`
	VersionArgs []string        `json:"versionArgs,omitempty"`
	Yolo        YoloSpec        `json:"yolo"`
}

type rawCatalog struct {
	SchemaVersion int       `json:"schemaVersion"`
	Harnesses     []Harness `json:"harnesses"`
}

type Catalog struct {
	ordered []Harness
	byID    map[string]Harness
}

func LoadDefault() (*Catalog, error) {
	return LoadJSON(registrydata.DefaultHarnessesJSON)
}

func LoadJSON(data []byte) (*Catalog, error) {
	var raw rawCatalog
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse harness registry: %w", err)
	}
	if raw.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported registry schemaVersion %d", raw.SchemaVersion)
	}

	cat := &Catalog{
		ordered: make([]Harness, 0, len(raw.Harnesses)),
		byID:    make(map[string]Harness, len(raw.Harnesses)),
	}

	for _, h := range raw.Harnesses {
		if err := validateHarness(h); err != nil {
			return nil, fmt.Errorf("invalid harness %q: %w", h.ID, err)
		}
		if _, exists := cat.byID[h.ID]; exists {
			return nil, fmt.Errorf("duplicate harness id %q", h.ID)
		}
		cat.ordered = append(cat.ordered, h)
		cat.byID[h.ID] = h
	}

	return cat, nil
}

func validateHarness(h Harness) error {
	if h.ID == "" {
		return fmt.Errorf("id is required")
	}
	if h.Name == "" {
		return fmt.Errorf("name is required")
	}
	if h.Binary == "" {
		return fmt.Errorf("binary is required")
	}
	if len(h.Install) == 0 {
		return fmt.Errorf("at least one install method is required")
	}
	for i, m := range h.Install {
		if m.Command == "" {
			return fmt.Errorf("install[%d].command is required", i)
		}
	}
	switch h.Yolo.Strategy {
	case StrategyJSONMerge, StrategyTOMLUpsert:
		if h.Yolo.ConfigPath == "" {
			return fmt.Errorf("yolo.configPath is required for strategy %q", h.Yolo.Strategy)
		}
	case StrategyWrapperShim:
		if h.Yolo.ShimDir == "" || len(h.Yolo.YoloArgs) == 0 {
			return fmt.Errorf("yolo.shimDir and yolo.yoloArgs are required for wrapper_shim")
		}
	default:
		return fmt.Errorf("unsupported yolo strategy %q", h.Yolo.Strategy)
	}
	return nil
}

func (c *Catalog) List() []Harness {
	return slices.Clone(c.ordered)
}

func (c *Catalog) Get(id string) (Harness, bool) {
	h, ok := c.byID[id]
	return h, ok
}
