package setupsync

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/doctor"
	"github.com/sopwith-camel/sopwith-camel/internal/installer"
	"github.com/sopwith-camel/sopwith-camel/internal/syncer"
)

const SchemaVersion = 1

// HarnessEntry records one installed agent CLI and its permission mode.
type HarnessEntry struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`
}

// Snapshot is the portable description of a machine's agent setup.
// It never contains project files, chat history, or credentials.
type Snapshot struct {
	SchemaVersion int            `json:"schemaVersion"`
	CreatedAt     time.Time      `json:"createdAt"`
	Machine       string         `json:"machine"`
	OS            string         `json:"os"`
	Harnesses     []HarnessEntry `json:"harnesses"`
	Addons        []string       `json:"addons"`
	Skills        []string       `json:"skills"`
}

func Build(rep doctor.Report, inst syncer.InstalledReport, machine string, now time.Time) Snapshot {
	snap := Snapshot{
		SchemaVersion: SchemaVersion,
		CreatedAt:     now.UTC(),
		Machine:       machine,
		OS:            rep.OS,
		Harnesses:     []HarnessEntry{},
		Addons:        []string{},
		Skills:        []string{},
	}
	for _, h := range rep.Harnesses {
		if !h.Installed {
			continue
		}
		mode := string(configpatch.ModeSafe)
		if h.YoloActive {
			mode = string(configpatch.ModeYolo)
		}
		snap.Harnesses = append(snap.Harnesses, HarnessEntry{ID: h.ID, Mode: mode})
	}
	for id := range inst.Addons {
		snap.Addons = append(snap.Addons, id)
	}
	for id := range inst.Skills {
		snap.Skills = append(snap.Skills, id)
	}
	slices.Sort(snap.Addons)
	slices.Sort(snap.Skills)
	return snap
}

func (s Snapshot) Summary() string {
	return fmt.Sprintf("%d agent(s), %d MCP add-on(s), %d skill(s) from %s (%s)",
		len(s.Harnesses), len(s.Addons), len(s.Skills), s.Machine, s.OS)
}

func ParseSnapshot(b []byte) (Snapshot, error) {
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("parse snapshot: %w", err)
	}
	if s.SchemaVersion != SchemaVersion {
		return s, fmt.Errorf("unsupported snapshot schema %d (this build understands %d)", s.SchemaVersion, SchemaVersion)
	}
	return s, nil
}

type Installer interface {
	Install(ctx context.Context, req installer.Request, onEvent func(installer.Event)) ([]installer.ItemResult, error)
}

type Syncer interface {
	Sync(req syncer.Request) ([]syncer.SyncItem, error)
}

// Restore reinstalls the agents in snap and re-applies its MCP add-ons and
// skills. It is idempotent: agents that already exist are left in place.
func Restore(ctx context.Context, snap Snapshot, inst Installer, syn Syncer, dryRun bool, log func(string)) error {
	byMode := map[string][]string{}
	var all []string
	for _, h := range snap.Harnesses {
		byMode[h.Mode] = append(byMode[h.Mode], h.ID)
		all = append(all, h.ID)
	}
	var failed int
	for _, mode := range []string{string(configpatch.ModeYolo), string(configpatch.ModeSafe)} {
		ids := byMode[mode]
		if len(ids) == 0 {
			continue
		}
		results, err := inst.Install(ctx, installer.Request{
			HarnessIDs: ids,
			Mode:       configpatch.Mode(mode),
			DryRun:     dryRun,
		}, func(ev installer.Event) { log(fmt.Sprintf("[%s] (%s) %s", ev.HarnessID, ev.Stage, ev.Message)) })
		if err != nil {
			return err
		}
		for _, r := range results {
			if r.Status == "failed" {
				failed++
				log(fmt.Sprintf("[%s] FAILED: %s", r.HarnessID, r.Error))
			}
		}
	}
	if len(all) > 0 && (len(snap.Addons) > 0 || len(snap.Skills) > 0) {
		items, err := syn.Sync(syncer.Request{
			HarnessIDs: all,
			AddonIDs:   snap.Addons,
			SkillIDs:   snap.Skills,
			DryRun:     dryRun,
		})
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.Error != "" {
				failed++
				log(fmt.Sprintf("[%s:%s -> %s] error: %s", it.Kind, it.ID, it.HarnessID, it.Error))
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d restore step(s) failed", failed)
	}
	return nil
}
