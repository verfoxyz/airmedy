package plugin

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"airmedy/internal/domain"
)

// archiveLoader validates the manifest that was actually extracted, rather than
// returning a fixed manifest by path like the registry's fakeLoader does.
type archiveLoader struct{}

func (archiveLoader) Discover(dir string) ([]string, error) {
	var paths []string
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && entry.Name() == domain.ManifestFileName {
			paths = append(paths, path)
		}
		return nil
	})
	return paths, nil
}

func (archiveLoader) Load(path string) (domain.PluginManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return domain.PluginManifest{}, err
	}
	var manifest domain.PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return domain.PluginManifest{}, err
	}
	if manifest.ID == "" {
		return domain.PluginManifest{}, errors.New("manifest has no id")
	}
	return manifest, nil
}

func importService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	svc := NewService(archiveLoader{}, nil, nil, testLogger(), Config{Root: root})
	return svc, root
}

func manifestJSON(id string) string {
	return `{"id":"` + id + `","name":"Sample","version":"1.0.0","apiVersion":"^1.0","runtime":{"type":"process","command":"node"},"capabilities":["auth"]}`
}

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plugin.zip")
	out, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	writer := zip.NewWriter(out)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("zip entry %s: %v", name, err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatalf("write entry %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := out.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
	return path
}

func noStagingLeft(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".import-") || strings.HasPrefix(entry.Name(), ".replaced-") {
			t.Fatalf("staging directory left behind: %s", entry.Name())
		}
	}
}

func TestImportArchiveInstallsAndRegistersPlugin(t *testing.T) {
	svc, root := importService(t)
	archive := makeZip(t, map[string]string{
		"airmedy-plugin.json": manifestJSON("sample"),
		"bin/run.js":          "console.log('ok')",
	})

	manifest, err := svc.ImportArchive(context.Background(), archive, false)
	if err != nil {
		t.Fatalf("ImportArchive: %v", err)
	}
	if manifest.ID != "sample" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if _, err := os.Stat(filepath.Join(root, "sample", "bin", "run.js")); err != nil {
		t.Fatalf("installed files missing: %v", err)
	}
	found := false
	for _, info := range svc.List() {
		if info.Manifest.ID == "sample" {
			found = true
			if info.Enabled {
				t.Fatal("an imported plugin must not be enabled automatically")
			}
		}
	}
	if !found {
		t.Fatal("imported plugin is not in the registry")
	}
	noStagingLeft(t, root)
}

func TestImportArchiveAcceptsOneWrappingFolder(t *testing.T) {
	svc, root := importService(t)
	archive := makeZip(t, map[string]string{
		"sample/airmedy-plugin.json": manifestJSON("sample"),
	})
	if _, err := svc.ImportArchive(context.Background(), archive, false); err != nil {
		t.Fatalf("ImportArchive: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "sample", "airmedy-plugin.json")); err != nil {
		t.Fatalf("wrapped plugin not installed: %v", err)
	}
}

func TestImportArchiveRejectsInvalidAndMissingManifest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
	}{
		{name: "missing", files: map[string]string{"readme.txt": "hi"}},
		{name: "malformed", files: map[string]string{"airmedy-plugin.json": "{not json"}},
		{name: "no id", files: map[string]string{"airmedy-plugin.json": `{"name":"x"}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, root := importService(t)
			_, err := svc.ImportArchive(context.Background(), makeZip(t, tc.files), false)
			if !errors.Is(err, domain.ErrPluginManifestInvalid) {
				t.Fatalf("error = %v, want manifest invalid", err)
			}
			noStagingLeft(t, root)
		})
	}
}

func TestImportArchiveRejectsPathTraversal(t *testing.T) {
	svc, root := importService(t)
	archive := makeZip(t, map[string]string{
		"airmedy-plugin.json": manifestJSON("sample"),
		"../escaped.txt":      "outside",
	})
	_, err := svc.ImportArchive(context.Background(), archive, false)
	if !errors.Is(err, domain.ErrPluginArchiveUnsafe) {
		t.Fatalf("error = %v, want unsafe archive", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escaped.txt")); err == nil {
		t.Fatal("archive wrote outside the plugin root")
	}
	noStagingLeft(t, root)
}

func TestImportArchiveConflictAndOverwrite(t *testing.T) {
	svc, root := importService(t)
	archive := makeZip(t, map[string]string{"airmedy-plugin.json": manifestJSON("sample")})
	if _, err := svc.ImportArchive(context.Background(), archive, false); err != nil {
		t.Fatalf("first import: %v", err)
	}
	if _, err := svc.ImportArchive(context.Background(), archive, false); !errors.Is(err, domain.ErrPluginArchiveConflict) {
		t.Fatalf("second import error = %v, want conflict", err)
	}
	if _, err := svc.ImportArchive(context.Background(), archive, true); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	noStagingLeft(t, root)
}

func TestImportArchiveRejectsUnsupportedExtension(t *testing.T) {
	svc, _ := importService(t)
	_, err := svc.ImportArchive(context.Background(), "plugin.rar", false)
	if !errors.Is(err, domain.ErrPluginUnsupportedArchive) {
		t.Fatalf("error = %v, want unsupported archive", err)
	}
}

func TestImportArchiveSevenZipNeedsExternalBinary(t *testing.T) {
	if _, err := exec.LookPath("7z"); err == nil {
		t.Skip("7z is installed in this environment")
	}
	if _, err := exec.LookPath("7za"); err == nil {
		t.Skip("7za is installed in this environment")
	}
	svc, root := importService(t)
	_, err := svc.ImportArchive(context.Background(), "plugin.7z", false)
	if !errors.Is(err, domain.ErrSevenZipUnavailable) {
		t.Fatalf("error = %v, want missing 7z error", err)
	}
	noStagingLeft(t, root)
}

func TestArchiveBudgetEnforcesLimits(t *testing.T) {
	budget := &archiveBudget{}
	if err := budget.add(maxArchiveFileBytes + 1); !errors.Is(err, domain.ErrPluginArchiveTooLarge) {
		t.Fatalf("large file error = %v", err)
	}
	budget = &archiveBudget{files: maxArchiveFiles}
	if err := budget.add(1); !errors.Is(err, domain.ErrPluginArchiveTooLarge) {
		t.Fatalf("file count error = %v", err)
	}
}
