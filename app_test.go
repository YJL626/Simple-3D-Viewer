package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractFileCandidates(t *testing.T) {
	args := []string{
		"--unknown",
		"-f", "a.glb",
		"--file=b.gltf",
		"-m", "c.obj",
		"--model=d.stl",
		"positional.usdz",
	}

	got := extractFileCandidates(args)
	want := []string{"a.glb", "b.gltf", "c.obj", "d.stl", "positional.usdz"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestInitStartupModelPriorityAndAssetHandler(t *testing.T) {
	dir := t.TempDir()
	binPath := filepath.Join(dir, "scene.bin")
	gltfPath := filepath.Join(dir, "my model.gltf")
	texDir := filepath.Join(dir, "textures")
	texPath := filepath.Join(texDir, "albedo.png")

	if err := os.MkdirAll(texDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binPath, []byte("BIN_DATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gltfPath, []byte("GLTF_DATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(texPath, []byte("PNG_DATA"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := &App{}
	app.initStartupModel([]string{binPath, gltfPath, filepath.Join(dir, "missing.glb")})

	startup := app.GetStartupModel()
	if startup == nil {
		t.Fatal("expected startup model, got nil")
	}
	if startup.Name != "my model.gltf" {
		t.Fatalf("got name %q, want %q", startup.Name, "my model.gltf")
	}
	if startup.URL != "/__local_model__/my%20model.gltf" {
		t.Fatalf("got url %q, want %q", startup.URL, "/__local_model__/my%20model.gltf")
	}

	handler := app.AssetHandler()

	// Main model file (with URL-encoded space)
	req := httptest.NewRequest(http.MethodGet, startup.URL, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "GLTF_DATA" {
		t.Fatalf("main model: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Companion texture in subdirectory
	req = httptest.NewRequest(http.MethodGet, "/__local_model__/textures/albedo.png", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "PNG_DATA" {
		t.Fatalf("companion texture: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Directory traversal must be blocked
	req = httptest.NewRequest(http.MethodGet, "/__local_model__/../outside.txt", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("traversal: got code %d, want %d", rec.Code, http.StatusForbidden)
	}

	// Unrelated path must return 404
	req = httptest.NewRequest(http.MethodGet, "/other/path", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unrelated path: got code %d, want %d", rec.Code, http.StatusNotFound)
	}
}
