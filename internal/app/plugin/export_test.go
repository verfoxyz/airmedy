package plugin

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"airmedy/internal/domain"
)

// writePluginFile creates one file under the temp plugin root.
func writePluginFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// exportFixture creates a plugin folder with sources, a log and a dependency.
func exportFixture(t *testing.T) (root, sourceDir string) {
	t.Helper()
	root = t.TempDir()
	sourceDir = filepath.Join(root, "demo")
	writePluginFile(t, filepath.Join(sourceDir, "airmedy-plugin.json"), `{"id":"demo"}`)
	writePluginFile(t, filepath.Join(sourceDir, "wrapper.js"), "module.exports = {}")
	writePluginFile(t, filepath.Join(sourceDir, "sources", "one.js"), "source")
	writePluginFile(t, filepath.Join(sourceDir, "src", "index.js"), "src")
	writePluginFile(t, filepath.Join(sourceDir, "runtime.log"), "noise")
	writePluginFile(t, filepath.Join(sourceDir, "node_modules", "dep.js"), "dep")
	return root, sourceDir
}

func zipEntryNames(t *testing.T, path string) map[string]bool {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer reader.Close()
	names := make(map[string]bool, len(reader.File))
	for _, file := range reader.File {
		names[file.Name] = true
	}
	return names
}

func TestExportPluginWritesManifestAndSources(t *testing.T) {
	root, _ := exportFixture(t)
	service := NewService(nil, nil, nil, testLogger(), Config{Root: root})
	dest := filepath.Join(t.TempDir(), "demo.zip")

	if err := service.ExportPlugin(context.Background(), "demo", dest, false); err != nil {
		t.Fatalf("ExportPlugin: %v", err)
	}

	names := zipEntryNames(t, dest)
	for _, want := range []string{"airmedy-plugin.json", "wrapper.js", "sources/one.js", "src/index.js"} {
		if !names[want] {
			t.Fatalf("zip entries = %v, want %q", names, want)
		}
	}
	for _, unwanted := range []string{"runtime.log", "node_modules/dep.js"} {
		if names[unwanted] {
			t.Fatalf("zip entries = %v, do not want %q", names, unwanted)
		}
	}
}

func TestExportPluginRejectsUnknownAndUnsafeIDs(t *testing.T) {
	root := t.TempDir()
	service := NewService(nil, nil, nil, testLogger(), Config{Root: root})
	dest := filepath.Join(t.TempDir(), "out.zip")

	if err := service.ExportPlugin(context.Background(), "missing", dest, false); !errors.Is(err, domain.ErrPluginNotFound) {
		t.Fatalf("unknown id error = %v, want ErrPluginNotFound", err)
	}
	if err := service.ExportPlugin(context.Background(), "../escape", dest, false); !errors.Is(err, domain.ErrPluginArchiveUnsafe) {
		t.Fatalf("unsafe id error = %v, want ErrPluginArchiveUnsafe", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("destination must not be written for a rejected id: %v", statErr)
	}
}

func TestExportPluginRefusesExistingDestinationWithoutOverwrite(t *testing.T) {
	root, _ := exportFixture(t)
	service := NewService(nil, nil, nil, testLogger(), Config{Root: root})
	dest := filepath.Join(t.TempDir(), "demo.zip")
	writePluginFile(t, dest, "keep")

	err := service.ExportPlugin(context.Background(), "demo", dest, false)
	if !errors.Is(err, domain.ErrPluginArchiveConflict) {
		t.Fatalf("error = %v, want ErrPluginArchiveConflict", err)
	}
	content, readErr := os.ReadFile(dest)
	if readErr != nil || string(content) != "keep" {
		t.Fatalf("destination = %q, %v, want the previous file untouched", content, readErr)
	}
}

func TestExportPluginStopsAndRestartsRunningPlugin(t *testing.T) {
	root, _ := exportFixture(t)
	manifestPath := filepath.Join(root, "demo", "airmedy-plugin.json")
	loader := &fakeLoader{
		paths:     []string{manifestPath},
		manifests: map[string]domain.PluginManifest{manifestPath: testManifest("demo")},
	}
	service, factory := newTestService(t, loader, Config{Root: root})

	if _, err := service.Scan(context.Background()); err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if err := service.SetEnabled(context.Background(), "demo", true); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	if !service.isRunning("demo") {
		t.Fatal("the plugin should be running before the export")
	}

	dest := filepath.Join(t.TempDir(), "demo.zip")
	if err := service.ExportPlugin(context.Background(), "demo", dest, true); err != nil {
		t.Fatalf("ExportPlugin: %v", err)
	}

	if !service.isRunning("demo") {
		t.Fatal("the plugin should be restarted after the export")
	}
	if starts := factory.startCount(); starts != 2 {
		t.Fatalf("factory starts = %d, want the initial start plus the restart", starts)
	}
	names := zipEntryNames(t, dest)
	if !names["airmedy-plugin.json"] {
		t.Fatalf("zip entries = %v, want the manifest", names)
	}
}
