package plugin

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"airmedy/internal/domain"
)

// ExportPlugin packs one installed plugin directory into a .zip archive.
//
// The zip mirrors the installed folder (manifest, wrapper, sources, src and
// assets) minus runtime leftovers — logs, staging directories and bundled
// dependencies — so it can be imported again on another machine. A running
// plugin is stopped first and restarted afterwards, because its sources may be
// rewritten while the host is live. Plugin settings never live in the folder
// (they are in the settings store), so credentials are not exported.
func (s *Service) ExportPlugin(
	ctx context.Context, id, destPath string, overwrite bool,
) error {
	id = strings.TrimSpace(id)
	if !validPluginDirName(id) {
		return fmt.Errorf("%w: invalid plugin id %q", domain.ErrPluginArchiveUnsafe, id)
	}
	root := s.Root()
	if root == "" {
		return fmt.Errorf("plugin export: no plugins directory configured")
	}
	source := filepath.Join(root, id)
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%w: %q", domain.ErrPluginNotFound, id)
	}

	dest := strings.TrimSpace(destPath)
	if dest == "" {
		return fmt.Errorf("plugin export: empty destination")
	}
	if !overwrite {
		if _, statErr := os.Stat(dest); statErr == nil {
			return fmt.Errorf("%w: %q", domain.ErrPluginArchiveConflict, dest)
		}
	}

	running := s.isRunning(id)
	if running {
		if err := s.Stop(ctx, id); err != nil {
			return fmt.Errorf("plugin export: stop %q: %w", id, err)
		}
	}

	writeErr := writePluginZip(source, dest)
	if running {
		if restartErr := s.Start(ctx, id); restartErr != nil {
			return fmt.Errorf("plugin export: restart %q: %w", id, restartErr)
		}
	}
	return writeErr
}

// validPluginDirName accepts a single path segment, so the export source can
// never walk out of the plugins root.
func validPluginDirName(id string) bool {
	return id != "" && id != "." && id != ".." &&
		id == filepath.Base(id) && !strings.ContainsAny(id, `/\:`)
}

// isRunning reports whether the registry currently owns a host for id.
func (s *Service) isRunning(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.hosts[id]
	return ok
}

// writePluginZip writes every exportable file under source into one deflated
// zip. Relative paths are kept; the partial file is removed on failure.
func writePluginZip(source, dest string) error {
	out, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("plugin export: create %q: %w", dest, err)
	}
	committed := false
	defer func() {
		_ = out.Close()
		if !committed {
			_ = os.Remove(dest)
		}
	}()

	arc := zip.NewWriter(out)
	walkErr := filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == source {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if skipExportDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if skipExportFile(name) || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		writer, err := arc.CreateHeader(header)
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(writer, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if walkErr != nil {
		_ = arc.Close()
		return fmt.Errorf("plugin export: %w", walkErr)
	}
	if err := arc.Close(); err != nil {
		return fmt.Errorf("plugin export: finish archive: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("plugin export: close %q: %w", dest, err)
	}
	committed = true
	return nil
}

// skipExportDir drops dependency trees, which the installer never packs either.
func skipExportDir(name string) bool {
	switch name {
	case "node_modules":
		return true
	}
	return strings.HasPrefix(name, ".import-") || strings.HasPrefix(name, ".export-")
}

// skipExportFile drops logs and in-progress archive leftovers.
func skipExportFile(name string) bool {
	if strings.HasPrefix(name, ".import-") || strings.HasPrefix(name, ".export-") {
		return true
	}
	return strings.HasSuffix(strings.ToLower(name), ".log")
}
