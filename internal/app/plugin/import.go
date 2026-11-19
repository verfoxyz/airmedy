package plugin

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"airmedy/internal/domain"
)

// Import limits. They are deliberately generous for real plugins (which ship
// binaries) but bound the damage a malicious or corrupt archive can do.
const (
	maxArchiveBytes     = 512 << 20
	maxArchiveFiles     = 5000
	maxArchiveFileBytes = 256 << 20
)

// ImportedPlugin is the manifest of a successfully installed archive.
type ImportedPlugin struct {
	Manifest domain.PluginManifest
}

// ImportArchive installs a plugin from a .zip or .7z archive.
//
// The archive is extracted into a staging directory inside the plugin root so
// the final rename is atomic on the same volume. Overwriting an installed id
// stops its running host first. All failures remove the staging directory; a
// conflict is returned to the caller so the UI can ask before retrying.
//
// .7z uses the external 7z/7za executable: there is no dependency-free decoder
// in the Go standard library, and adding one would change the host's dependency
// and licence surface. See catalog/plugins/README.md.
func (s *Service) ImportArchive(
	ctx context.Context, archivePath string, overwrite bool,
) (domain.PluginManifest, error) {
	ext := strings.ToLower(filepath.Ext(archivePath))
	if ext != ".zip" && ext != ".7z" {
		return domain.PluginManifest{}, fmt.Errorf("%w: %s", domain.ErrPluginUnsupportedArchive, ext)
	}
	root := s.Root()
	if root == "" {
		return domain.PluginManifest{}, fmt.Errorf("plugin import: no plugins directory configured")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return domain.PluginManifest{}, fmt.Errorf("plugin import: create root: %w", err)
	}
	info, err := os.Stat(archivePath)
	if err != nil {
		return domain.PluginManifest{}, fmt.Errorf("plugin import: open archive: %w", err)
	}
	if info.Size() > maxArchiveBytes {
		return domain.PluginManifest{}, fmt.Errorf("%w: compressed size", domain.ErrPluginArchiveTooLarge)
	}

	staging, err := os.MkdirTemp(root, ".import-")
	if err != nil {
		return domain.PluginManifest{}, fmt.Errorf("plugin import: create staging directory: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(staging)
		}
	}()

	if ext == ".zip" {
		if err := extractZip(archivePath, staging); err != nil {
			return domain.PluginManifest{}, err
		}
	} else if err := extractSevenZip(ctx, archivePath, staging); err != nil {
		return domain.PluginManifest{}, err
	}

	sourceDir, err := manifestRoot(staging)
	if err != nil {
		return domain.PluginManifest{}, err
	}
	manifest, err := s.loader.Load(filepath.Join(sourceDir, domain.ManifestFileName))
	if err != nil {
		return domain.PluginManifest{}, fmt.Errorf("%w: %w", domain.ErrPluginManifestInvalid, err)
	}
	if manifest.ID == "" || manifest.ID != filepath.Base(manifest.ID) ||
		strings.ContainsAny(manifest.ID, "/\\") || manifest.ID == "." || manifest.ID == ".." {
		return domain.PluginManifest{}, fmt.Errorf("%w: invalid plugin id %q", domain.ErrPluginArchiveUnsafe, manifest.ID)
	}

	target := filepath.Join(root, manifest.ID)
	if _, statErr := os.Stat(target); statErr == nil {
		if !overwrite {
			return domain.PluginManifest{}, fmt.Errorf("%w: %q", domain.ErrPluginArchiveConflict, manifest.ID)
		}
		if err := s.Stop(ctx, manifest.ID); err != nil {
			return domain.PluginManifest{}, fmt.Errorf("plugin import: stop replaced plugin: %w", err)
		}
		backup, backupErr := os.MkdirTemp(root, ".replaced-")
		if backupErr != nil {
			return domain.PluginManifest{}, fmt.Errorf("plugin import: backup: %w", backupErr)
		}
		if err := os.Remove(backup); err != nil {
			return domain.PluginManifest{}, fmt.Errorf("plugin import: backup: %w", err)
		}
		if err := os.Rename(target, backup); err != nil {
			return domain.PluginManifest{}, fmt.Errorf("plugin import: move old plugin: %w", err)
		}
		if err := os.Rename(sourceDir, target); err != nil {
			_ = os.Rename(backup, target)
			return domain.PluginManifest{}, fmt.Errorf("plugin import: install: %w", err)
		}
		_ = os.RemoveAll(backup)
	} else if err := os.Rename(sourceDir, target); err != nil {
		return domain.PluginManifest{}, fmt.Errorf("plugin import: install: %w", err)
	}
	committed = true

	s.mu.Lock()
	// A replaced plugin's registry entry is stale; Scan re-registers it from
	// the new manifest below.
	delete(s.entries, manifest.ID)
	delete(s.slots, manifest.ID)
	s.mu.Unlock()

	// New plugins stay disabled: Scan loads the persisted enable flags, and an
	// imported id has none, so the user must turn it on explicitly.
	if _, err := s.Scan(ctx); err != nil {
		s.logger.Warn("Plugin import: registry rescan reported an error", "error", err)
	}
	return manifest, nil
}

// manifestRoot finds the directory that directly contains airmedy-plugin.json.
// A common archive shape wraps everything in one top-level folder; that folder
// is accepted, but ambiguous layouts are rejected.
func manifestRoot(staging string) (string, error) {
	manifest := filepath.Join(staging, domain.ManifestFileName)
	if _, err := os.Stat(manifest); err == nil {
		return staging, nil
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return "", fmt.Errorf("plugin import: read staging: %w", err)
	}
	var candidate string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, statErr := os.Stat(filepath.Join(staging, entry.Name(), domain.ManifestFileName)); statErr != nil {
			continue
		}
		if candidate != "" {
			return "", fmt.Errorf("%w: multiple manifests in archive", domain.ErrPluginManifestInvalid)
		}
		candidate = filepath.Join(staging, entry.Name())
	}
	if candidate == "" {
		return "", fmt.Errorf("%w: %s missing", domain.ErrPluginManifestInvalid, domain.ManifestFileName)
	}
	return candidate, nil
}

// safePath rejects any archive entry that could escape the staging directory.
func safePath(root, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", fmt.Errorf("%w: %q", domain.ErrPluginArchiveUnsafe, name)
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: %q", domain.ErrPluginArchiveUnsafe, name)
	}
	target := filepath.Join(root, clean)
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: %q", domain.ErrPluginArchiveUnsafe, name)
	}
	return target, nil
}

type archiveBudget struct {
	files int64
	bytes int64
}

func (b *archiveBudget) add(size int64) error {
	b.files++
	b.bytes += size
	if b.files > maxArchiveFiles || b.bytes > maxArchiveBytes || size > maxArchiveFileBytes {
		return fmt.Errorf("%w: %d files / %d bytes", domain.ErrPluginArchiveTooLarge, b.files, b.bytes)
	}
	return nil
}

// writeEntry copies one archive entry into staging, rejecting symlinks and
// paths outside the staging directory before touching the filesystem.
func writeEntry(root string, header fs.FileInfo, name string, open func() (io.ReadCloser, error), budget *archiveBudget) error {
	target, err := safePath(root, name)
	if err != nil {
		return err
	}
	if header.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: symlink %q", domain.ErrPluginArchiveUnsafe, name)
	}
	if header.IsDir() {
		if err := budget.add(0); err != nil {
			return err
		}
		return os.MkdirAll(target, 0o755)
	}
	if err := budget.add(header.Size()); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("plugin import: create directory: %w", err)
	}
	reader, err := open()
	if err != nil {
		return fmt.Errorf("plugin import: read %q: %w", name, err)
	}
	defer reader.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("plugin import: write %q: %w", name, err)
	}
	if _, err := io.Copy(out, io.LimitReader(reader, maxArchiveFileBytes+1)); err != nil {
		_ = out.Close()
		return fmt.Errorf("plugin import: write %q: %w", name, err)
	}
	return out.Close()
}

func extractZip(archivePath, staging string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("plugin import: open zip: %w", err)
	}
	defer reader.Close()
	budget := &archiveBudget{}
	for _, file := range reader.File {
		file := file
		if err := writeEntry(staging, file.FileInfo(), file.Name, file.Open, budget); err != nil {
			return err
		}
	}
	return nil
}

func extractSevenZip(ctx context.Context, archivePath, staging string) error {
	binary, err := exec.LookPath("7z")
	if err != nil {
		binary, err = exec.LookPath("7za")
	}
	if err != nil {
		return fmt.Errorf("%w: install 7z or 7za to import .7z plugins", domain.ErrSevenZipUnavailable)
	}
	cmd := exec.CommandContext(ctx, binary, "x", "-y", "-bso0", "-bsp0", "-o"+staging, archivePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("plugin import: 7z: %w: %s", err, strings.TrimSpace(string(output)))
	}
	budget := &archiveBudget{}
	return filepath.WalkDir(staging, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink %q", domain.ErrPluginArchiveUnsafe, path)
		}
		rel, err := filepath.Rel(staging, path)
		if err != nil {
			return err
		}
		if _, err := safePath(staging, rel); err != nil {
			return err
		}
		return budget.add(info.Size())
	})
}
