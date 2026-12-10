package registry

import (
	"encoding/json"
	"fmt"
	"slices"

	registrydata "github.com/sopwith-camel/sopwith-camel/registry"
)

type Addon struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Category    string            `json:"category"`
	Transport   string            `json:"transport"` // "stdio" or "http"
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	URL         string            `json:"url,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
}

type Skill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

type Pack struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Addons      []string `json:"addons"`
	Skills      []string `json:"skills"`
}

type rawAddonsCatalog struct {
	SchemaVersion int     `json:"schemaVersion"`
	Addons        []Addon `json:"addons"`
	Skills        []Skill `json:"skills"`
	Packs         []Pack  `json:"packs"`
}

type AddonsCatalog struct {
	addons   []Addon
	addonMap map[string]Addon
	skills   []Skill
	skillMap map[string]Skill
	packs    []Pack
	packMap  map[string]Pack
}

func LoadDefaultAddons() (*AddonsCatalog, error) {
	return LoadAddonsJSON(registrydata.DefaultAddonsJSON)
}

func LoadAddonsJSON(data []byte) (*AddonsCatalog, error) {
	var raw rawAddonsCatalog
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse addons registry: %w", err)
	}
	if raw.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported addons schemaVersion %d", raw.SchemaVersion)
	}

	ac := &AddonsCatalog{
		addons:   make([]Addon, 0, len(raw.Addons)),
		addonMap: make(map[string]Addon, len(raw.Addons)),
		skills:   make([]Skill, 0, len(raw.Skills)),
		skillMap: make(map[string]Skill, len(raw.Skills)),
		packs:    make([]Pack, 0, len(raw.Packs)),
		packMap:  make(map[string]Pack, len(raw.Packs)),
	}

	for _, a := range raw.Addons {
		if a.ID == "" || a.Name == "" {
			return nil, fmt.Errorf("addon missing id or name")
		}
		if a.Transport != "stdio" && a.Transport != "http" {
			return nil, fmt.Errorf("addon %q has unsupported transport %q", a.ID, a.Transport)
		}
		if a.Transport == "stdio" && a.Command == "" {
			return nil, fmt.Errorf("stdio addon %q missing command", a.ID)
		}
		if a.Transport == "http" && a.URL == "" {
			return nil, fmt.Errorf("http addon %q missing url", a.ID)
		}
		if _, dup := ac.addonMap[a.ID]; dup {
			return nil, fmt.Errorf("duplicate addon id %q", a.ID)
		}
		ac.addons = append(ac.addons, a)
		ac.addonMap[a.ID] = a
	}

	for _, s := range raw.Skills {
		if s.ID == "" || s.Name == "" || s.Content == "" {
			return nil, fmt.Errorf("skill %q missing required fields", s.ID)
		}
		if _, dup := ac.skillMap[s.ID]; dup {
			return nil, fmt.Errorf("duplicate skill id %q", s.ID)
		}
		ac.skills = append(ac.skills, s)
		ac.skillMap[s.ID] = s
	}

	for _, p := range raw.Packs {
		if p.ID == "" || p.Name == "" {
			return nil, fmt.Errorf("pack missing id or name")
		}
		if _, dup := ac.packMap[p.ID]; dup {
			return nil, fmt.Errorf("duplicate pack id %q", p.ID)
		}
		for _, aid := range p.Addons {
			if _, ok := ac.addonMap[aid]; !ok {
				return nil, fmt.Errorf("pack %q references unknown addon %q", p.ID, aid)
			}
		}
		for _, sid := range p.Skills {
			if _, ok := ac.skillMap[sid]; !ok {
				return nil, fmt.Errorf("pack %q references unknown skill %q", p.ID, sid)
			}
		}
		ac.packs = append(ac.packs, p)
		ac.packMap[p.ID] = p
	}

	return ac, nil
}

func (a *AddonsCatalog) ListAddons() []Addon { return slices.Clone(a.addons) }
func (a *AddonsCatalog) ListSkills() []Skill { return slices.Clone(a.skills) }
func (a *AddonsCatalog) ListPacks() []Pack   { return slices.Clone(a.packs) }

func (a *AddonsCatalog) GetAddon(id string) (Addon, bool) {
	v, ok := a.addonMap[id]
	return v, ok
}

func (a *AddonsCatalog) GetSkill(id string) (Skill, bool) {
	v, ok := a.skillMap[id]
	return v, ok
}

func (a *AddonsCatalog) GetPack(id string) (Pack, bool) {
	v, ok := a.packMap[id]
	return v, ok
}
