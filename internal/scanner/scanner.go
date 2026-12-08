package scanner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type Recommendation struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // "pack" or "addon"
	Title    string `json:"title"`
	Reason   string `json:"reason"`
	Priority string `json:"priority"` // "high" or "medium"
}

type Report struct {
	Workspace       string           `json:"workspace"`
	DetectedCLIs    []string         `json:"detectedClis"`
	DetectedConfigs []string         `json:"detectedConfigs"`
	DetectedDeps    []string         `json:"detectedDeps"`
	Recommendations []Recommendation `json:"recommendations"`
}

type LookPathFunc func(file string) (string, error)

func Scan(ctx context.Context, workspaceDir, homeDir string) Report {
	return ScanWithLookup(ctx, workspaceDir, homeDir, exec.LookPath)
}

func ScanWithLookup(_ context.Context, workspaceDir, homeDir string, lookPath LookPathFunc) Report {
	rep := Report{
		Workspace:       workspaceDir,
		DetectedCLIs:    []string{},
		DetectedConfigs: []string{},
		DetectedDeps:    []string{},
		Recommendations: []Recommendation{},
	}

	cliCandidates := []string{
		"aws", "gcloud", "terraform", "docker", "kubectl",
		"gh", "wrangler", "node", "npm", "python3", "uv", "go", "git",
	}
	cliSet := make(map[string]bool)
	for _, bin := range cliCandidates {
		if _, err := lookPath(bin); err == nil {
			rep.DetectedCLIs = append(rep.DetectedCLIs, bin)
			cliSet[bin] = true
		}
	}

	// Existence checks only; never read credentials or secret contents.
	configChecks := []struct {
		label string
		rel   string
	}{
		{"aws-config", filepath.Join(".aws", "config")},
		{"gcloud-config", filepath.Join(".config", "gcloud")},
		{"kube-config", filepath.Join(".kube", "config")},
	}
	cfgSet := make(map[string]bool)
	if homeDir != "" {
		for _, c := range configChecks {
			if _, err := os.Stat(filepath.Join(homeDir, c.rel)); err == nil {
				rep.DetectedConfigs = append(rep.DetectedConfigs, c.label)
				cfgSet[c.label] = true
			}
		}
	}

	depSet := detectWorkspaceDeps(workspaceDir)
	for dep := range depSet {
		rep.DetectedDeps = append(rep.DetectedDeps, dep)
	}
	slices.Sort(rep.DetectedDeps)

	addRec := func(r Recommendation) {
		for _, existing := range rep.Recommendations {
			if existing.ID == r.ID {
				return
			}
		}
		rep.Recommendations = append(rep.Recommendations, r)
	}

	if cliSet["aws"] || cfgSet["aws-config"] || depSet["boto3"] || depSet["aws-sdk"] {
		addRec(Recommendation{
			ID:       "aws-mcp",
			Kind:     "addon",
			Title:    "AWS MCP & Docs",
			Reason:   "Detected AWS CLI, ~/.aws/config, or boto3/aws-sdk in workspace",
			Priority: "high",
		})
	}
	if cliSet["terraform"] || depSet["terraform-files"] {
		addRec(Recommendation{
			ID:       "terraform-mcp",
			Kind:     "addon",
			Title:    "Terraform MCP & Guardrails",
			Reason:   "Detected terraform CLI or .tf files in workspace",
			Priority: "high",
		})
	}
	if cliSet["gcloud"] || cfgSet["gcloud-config"] {
		addRec(Recommendation{
			ID:       "gcloud-mcp",
			Kind:     "addon",
			Title:    "Google Cloud MCP",
			Reason:   "Detected gcloud CLI or ~/.config/gcloud",
			Priority: "medium",
		})
	}
	if cliSet["gh"] {
		addRec(Recommendation{
			ID:       "github-mcp",
			Kind:     "addon",
			Title:    "GitHub MCP",
			Reason:   "Detected GitHub CLI (gh)",
			Priority: "medium",
		})
	}
	if cliSet["wrangler"] || depSet["wrangler-config"] {
		addRec(Recommendation{
			ID:       "cloudflare-pack",
			Kind:     "pack",
			Title:    "Cloudflare Workers Pack",
			Reason:   "Detected wrangler CLI or wrangler config",
			Priority: "high",
		})
	}
	if depSet["react"] || depSet["next"] || depSet["tailwindcss"] || depSet["vite"] {
		addRec(Recommendation{
			ID:       "frontend-pack",
			Kind:     "pack",
			Title:    "Frontend Developer Pack",
			Reason:   "Detected React/Next.js/Vite/Tailwind dependencies in package.json",
			Priority: "high",
		})
	}
	if depSet["playwright"] || depSet["react"] || depSet["next"] {
		addRec(Recommendation{
			ID:       "playwright-mcp",
			Kind:     "addon",
			Title:    "Playwright Browser MCP",
			Reason:   "Recommended for live UI testing and frontend verification",
			Priority: "medium",
		})
	}
	if cliSet["docker"] || cliSet["kubectl"] || cfgSet["kube-config"] || cliSet["terraform"] {
		addRec(Recommendation{
			ID:       "cloud-devops-pack",
			Kind:     "pack",
			Title:    "Cloud & DevOps Pack",
			Reason:   "Detected Docker, Kubernetes, or Terraform tooling",
			Priority: "medium",
		})
	}
	if depSet["go.mod"] || depSet["fastapi"] || depSet["django"] || depSet["boto3"] {
		addRec(Recommendation{
			ID:       "backend-pack",
			Kind:     "pack",
			Title:    "Backend Engineering Pack",
			Reason:   "Detected Go or Python backend dependencies in workspace",
			Priority: "medium",
		})
	}

	return rep
}

func detectWorkspaceDeps(dir string) map[string]bool {
	deps := make(map[string]bool)
	if dir == "" {
		return deps
	}

	if raw, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		var pkg struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal(raw, &pkg) == nil {
			check := func(m map[string]string) {
				for k := range m {
					switch {
					case k == "react" || k == "react-dom":
						deps["react"] = true
					case k == "next":
						deps["next"] = true
					case k == "tailwindcss":
						deps["tailwindcss"] = true
					case k == "vite":
						deps["vite"] = true
					case k == "playwright" || k == "@playwright/test":
						deps["playwright"] = true
					case strings.HasPrefix(k, "@aws-sdk/"):
						deps["aws-sdk"] = true
					}
				}
			}
			check(pkg.Dependencies)
			check(pkg.DevDependencies)
		}
	}

	for _, pyFile := range []string{"requirements.txt", "pyproject.toml"} {
		if raw, err := os.ReadFile(filepath.Join(dir, pyFile)); err == nil {
			lower := strings.ToLower(string(raw))
			for _, token := range []string{"boto3", "fastapi", "django", "pytest"} {
				if strings.Contains(lower, token) {
					deps[token] = true
				}
			}
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		deps["go.mod"] = true
	}
	for _, wf := range []string{"wrangler.toml", "wrangler.jsonc", "wrangler.json"} {
		if _, err := os.Stat(filepath.Join(dir, wf)); err == nil {
			deps["wrangler-config"] = true
			break
		}
	}
	if matches, err := filepath.Glob(filepath.Join(dir, "*.tf")); err == nil && len(matches) > 0 {
		deps["terraform-files"] = true
	}

	return deps
}
