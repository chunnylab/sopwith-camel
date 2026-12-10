package doctor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sopwith-camel/sopwith-camel/internal/configpatch"
	"github.com/sopwith-camel/sopwith-camel/internal/registry"
)

type HarnessStatus struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Binary      string `json:"binary"`
	Installed   bool   `json:"installed"`
	BinaryPath  string `json:"binaryPath,omitempty"`
	Version     string `json:"version,omitempty"`
	YoloActive  bool   `json:"yoloActive"`
	YoloDetail  string `json:"yoloDetail"`
	RootWarning bool   `json:"rootWarning,omitempty"`
}

type Report struct {
	OS             string          `json:"os"`
	Arch           string          `json:"arch"`
	IsRoot         bool            `json:"isRoot"`
	LocalBinInPath bool            `json:"localBinInPath"`
	Harnesses      []HarnessStatus `json:"harnesses"`
}

type Checker struct {
	homeDir  string
	patcher  *configpatch.Engine
	lookPath func(string) (string, error)
	runVer   func(ctx context.Context, bin string, args []string) (string, error)
	isRoot   func() bool
}

func NewChecker(homeDir string, patcher *configpatch.Engine) *Checker {
	return &Checker{
		homeDir:  homeDir,
		patcher:  patcher,
		lookPath: exec.LookPath,
		runVer:   defaultRunVersion,
		isRoot:   func() bool { return os.Geteuid() == 0 },
	}
}

func (c *Checker) CheckAll(ctx context.Context, cat *registry.Catalog) Report {
	isRoot := c.isRoot()
	localBin := filepath.Join(c.homeDir, ".sopwith-camel", "bin")
	rep := Report{
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		IsRoot:         isRoot,
		LocalBinInPath: pathContains(os.Getenv("PATH"), localBin),
		Harnesses:      make([]HarnessStatus, 0, len(cat.List())),
	}

	for _, h := range cat.List() {
		st := HarnessStatus{
			ID:          h.ID,
			Name:        h.Name,
			Binary:      h.Binary,
			RootWarning: isRoot && h.RefusesRoot,
		}

		if p, err := c.lookPath(h.Binary); err == nil {
			st.Installed = true
			st.BinaryPath = p
			args := h.VersionArgs
			if len(args) == 0 {
				args = []string{"--version"}
			}
			vCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			if out, err := c.runVer(vCtx, p, args); err == nil {
				st.Version = firstLine(out)
			}
			cancel()
		}

		if c.patcher != nil {
			st.YoloActive, st.YoloDetail = c.patcher.InspectYoloActive(h)
		}

		rep.Harnesses = append(rep.Harnesses, st)
	}

	return rep
}

func defaultRunVersion(ctx context.Context, bin string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func pathContains(pathEnv, target string) bool {
	cleanTarget := filepath.Clean(target)
	for _, dir := range filepath.SplitList(pathEnv) {
		if filepath.Clean(dir) == cleanTarget {
			return true
		}
	}
	return false
}
