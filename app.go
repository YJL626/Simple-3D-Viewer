package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const localModelURLPrefix = "/__local_model__/"

var supportedModelExtensions = map[string]int{
	".gltf": 0,
	".glb":  1,
	".usdz": 2,
	".usd":  3,
	".drc":  4,
	".obj":  5,
	".ply":  6,
	".stl":  7,
}

// StartupModel describes a model file passed via command-line arguments.
type StartupModel struct {
	Name string `json:"name"`
	Path string `json:"path"`
	URL  string `json:"url"`
}

// App struct
type App struct {
	ctx          context.Context
	startupModel *StartupModel
	startupDir   string
}

// NewApp creates a new App application struct
func NewApp() *App {
	app := &App{}
	app.initStartupModel(os.Args[1:])
	return app
}

func (a *App) initStartupModel(args []string) {
	candidates := extractFileCandidates(args)
	if len(candidates) == 0 {
		return
	}

	var bestPath string
	bestPriority := 1 << 30
	var firstExisting string

	for _, raw := range candidates {
		absPath, err := filepath.Abs(filepath.Clean(raw))
		if err != nil {
			continue
		}
		info, err := os.Stat(absPath)
		if err != nil || info.IsDir() {
			continue
		}
		if firstExisting == "" {
			firstExisting = absPath
		}
		ext := strings.ToLower(filepath.Ext(absPath))
		if priority, ok := supportedModelExtensions[ext]; ok && priority < bestPriority {
			bestPriority = priority
			bestPath = absPath
		}
	}

	selected := bestPath
	if selected == "" {
		selected = firstExisting
	}
	if selected == "" {
		return
	}

	name := filepath.Base(selected)
	a.startupDir = filepath.Dir(selected)
	a.startupModel = &StartupModel{
		Name: name,
		Path: selected,
		URL:  localModelURLPrefix + url.PathEscape(name),
	}
}

func extractFileCandidates(args []string) []string {
	var candidates []string
	expectValue := false
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if trimmed == "" {
			continue
		}
		if expectValue {
			candidates = append(candidates, trimmed)
			expectValue = false
			continue
		}
		if trimmed == "-f" || trimmed == "--file" || trimmed == "-m" || trimmed == "--model" {
			expectValue = true
			continue
		}
		if strings.HasPrefix(trimmed, "--file=") {
			candidates = append(candidates, strings.TrimPrefix(trimmed, "--file="))
			continue
		}
		if strings.HasPrefix(trimmed, "--model=") {
			candidates = append(candidates, strings.TrimPrefix(trimmed, "--model="))
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			continue
		}
		candidates = append(candidates, trimmed)
	}
	return candidates
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// GetStartupModel returns the model passed via command-line arguments, if any.
func (a *App) GetStartupModel() *StartupModel {
	return a.startupModel
}

// AssetHandler serves the startup model and any relative companion assets
// (such as .bin, .mtl, and textures) from the startup model's directory.
func (a *App) AssetHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, localModelURLPrefix) || a.startupDir == "" {
			http.NotFound(w, r)
			return
		}

		relPath := strings.TrimPrefix(r.URL.Path, localModelURLPrefix)
		cleanRel := filepath.Clean(filepath.FromSlash(relPath))
		fullPath := filepath.Join(a.startupDir, cleanRel)

		relCheck, err := filepath.Rel(a.startupDir, fullPath)
		if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}

		http.ServeFile(w, r, fullPath)
	})
}

// Greet returns a greeting for the given name
func (a *App) Greet(name string) string {
	return fmt.Sprintf("Hello %s, It's show time!", name)
}
