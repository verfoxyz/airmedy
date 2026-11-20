package wails

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"airmedy/internal/app/plugin"
	"airmedy/internal/domain"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// PluginInfoDTO is one plugin row for the settings page.
//
// The JSON shape is the frontend contract, so field names are explicit rather
// than inferred, and capabilities are plain strings so a plugin the host does
// not understand still renders.
type PluginInfoDTO struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Version      string   `json:"version"`
	Author       string   `json:"author"`
	Capabilities []string `json:"capabilities"`
	// Sources is the online source-id list the plugin serves without a stream
	// route (search and lyrics). It is shown as tags; the search page's own
	// buttons still come from describe.
	Sources []string `json:"sources"`
	// Providers is the routing declaration: the track provider ids this plugin
	// serves. The UI shows them as tags so the user can tell which plugin will
	// handle a given source.
	Providers []string `json:"providers"`
	// Settings are the switches the plugin declared through describe, with the
	// values the host stores for them.
	Settings []PluginSettingDTO `json:"settings"`
	// Network is the manifest's declared network allow-list, shown before the
	// plugin is enabled. It is a declaration, not an enforced sandbox: the
	// plugin is an ordinary child process, so the row only tells the user what
	// the plugin says it will reach. An entry of "*" means "any host".
	Network []string `json:"network"`
	// KV is whether the manifest declared `permissions.kv`. Unlike Network this
	// one is *enforced*: storage.* requests from a plugin without it are refused,
	// so the row can say "may store data" rather than "is allowed to".
	KV bool `json:"kv"`
	// Enabled is the user's stored choice; Running is the live process state.
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
	Status  string `json:"status"`
	// Invalid marks a manifest the app discovered but cannot use; LastError
	// explains why, for the expandable error row.
	Invalid   bool   `json:"invalid"`
	LastError string `json:"last_error"`
}

// PluginStatusDTO is the GetPluginStatus answer.
type PluginStatusDTO struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	LastError string `json:"last_error"`
}

// PluginSettingDTO is one declared setting and its stored value.
type PluginSettingDTO struct {
	Key   string            `json:"key"`
	Type  string            `json:"type"`
	Label map[string]string `json:"label"`
	// Value is a bool for a switch and an integer for a number input.
	Value any `json:"value"`
	// Min/Max/Step describe a number input; zero means "not declared".
	Min  int `json:"min"`
	Max  int `json:"max"`
	Step int `json:"step"`
}

// PluginService is the Wails binding for the plugin registry: translation only,
// no logic (see AGENTS.md §3).
type PluginService struct {
	svc      *plugin.Service
	settings *plugin.SettingStore
}

// NewPluginService binds the registry and the host-owned setting values for the
// frontend.
func NewPluginService(svc *plugin.Service, settings *plugin.SettingStore) *PluginService {
	return &PluginService{svc: svc, settings: settings}
}

// SelectPluginExportPath opens the native save dialog for one plugin archive.
func (s *PluginService) SelectPluginExportPath(defaultName string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", fmt.Errorf("application not initialized")
	}
	return app.Dialog.SaveFile().
		SetMessage("Export plugin").
		SetFilename(defaultName).
		AddFilter("Plugin archives", "*.zip").
		PromptForSingleSelection()
}

// ExportPlugin writes one installed plugin to destPath. The save dialog has
// already asked the user about replacing an existing file, so overwrite is on.
func (s *PluginService) ExportPlugin(ctx context.Context, id, destPath string) error {
	if err := s.svc.ExportPlugin(ctx, id, destPath, true); err != nil {
		return translatePluginError(err)
	}
	return nil
}

// SelectPluginArchive opens the native file picker filtered to plugin archives.
// The extension is validated again by the importer; a dialog filter is a hint,
// not a security boundary.
func (s *PluginService) SelectPluginArchive() (string, error) {
	app := application.Get()
	if app == nil {
		return "", fmt.Errorf("application not initialized")
	}
	return app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		SetTitle("Import plugin").
		AddFilter("Plugin archives", "*.zip;*.7z").
		PromptForSingleSelection()
}

// ImportedPluginDTO is the result shown after a successful import.
type ImportedPluginDTO struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ImportPlugin installs a zip/7z plugin. A conflict is returned as an error so
// the UI can ask before retrying with overwrite=true.
func (s *PluginService) ImportPlugin(ctx context.Context, path string, overwrite bool) (*ImportedPluginDTO, error) {
	manifest, err := s.svc.ImportArchive(ctx, path, overwrite)
	if err != nil {
		return nil, err
	}
	return &ImportedPluginDTO{ID: manifest.ID, Name: manifest.Name, Version: manifest.Version}, nil
}

// GetPluginsDirectory returns the folder the registry scans. The frontend shows
// it verbatim: a path is not translatable, and hardcoding a Windows-looking
// string in the locale files is wrong on macOS and Linux.
func (s *PluginService) GetPluginsDirectory() string {
	return s.svc.Root()
}

// ListPlugins returns every installed plugin, including invalid ones, so the UI
// can explain a broken install instead of hiding it.
func (s *PluginService) ListPlugins(ctx context.Context) ([]PluginInfoDTO, error) {
	infos := s.svc.List()
	dtos := make([]PluginInfoDTO, 0, len(infos))
	for _, info := range infos {
		dtos = append(dtos, s.toPluginInfoDTO(ctx, info))
	}
	return dtos, nil
}

// SetPluginSetting stores one declared setting value in the plugin's KV.
//
// The value is a bool for a switch and an integer for a number input; the
// declaration itself is not looked up again here, so a stale UI can still save
// the control it rendered.
func (s *PluginService) SetPluginSetting(ctx context.Context, id, key string, value any) error {
	if s.settings == nil {
		return domain.ErrPluginSettingsUnavailable
	}
	text, err := settingValueText(value)
	if err != nil {
		return err
	}
	if err := s.settings.Set(ctx, id, key, text); err != nil {
		return translatePluginError(err)
	}
	return nil
}

// settingValueText normalises the JSON values a binding can carry onto the KV's
// text form.
func settingValueText(value any) (string, error) {
	switch typed := value.(type) {
	case bool:
		return strconv.FormatBool(typed), nil
	case int:
		return strconv.Itoa(typed), nil
	case int64:
		return strconv.FormatInt(typed, 10), nil
	case float64:
		if math.Trunc(typed) != typed {
			return "", fmt.Errorf("plugin setting must be a whole number")
		}
		return strconv.Itoa(int(typed)), nil
	case json.Number:
		parsed, err := typed.Int64()
		if err != nil {
			return "", fmt.Errorf("plugin setting must be a whole number: %w", err)
		}
		return strconv.FormatInt(parsed, 10), nil
	case string:
		return strings.TrimSpace(typed), nil
	}
	return "", fmt.Errorf("plugin setting has an unsupported value type %T", value)
}

// settingDefaultInt reads a declaration's numeric default. A JSON-decoded
// number arrives as float64, while a Go-built declaration may use int.
func settingDefaultInt(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		parsed, err := typed.Int64()
		if err == nil {
			return int(parsed)
		}
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil {
			return parsed
		}
	}
	return 0
}

// clampSettingInt applies the declaration's own min/max to a stored value.
func clampSettingInt(value any, min, max int) int {
	number := settingDefaultInt(value)
	if min > 0 && number < min {
		number = min
	}
	if max > 0 && number > max {
		number = max
	}
	return number
}

// SetPluginEnabled persists the user's choice and applies it immediately.
//
// A domain error is translated into a message the settings page can show; the
// sentinel stays reachable through errors.Is for tests.
func (s *PluginService) SetPluginEnabled(ctx context.Context, id string, enabled bool) error {
	if err := s.svc.SetEnabled(ctx, id, enabled); err != nil {
		return translatePluginError(err)
	}
	return nil
}

// GetPluginStatus returns the coarse state and the most recent failure reason.
func (s *PluginService) GetPluginStatus(ctx context.Context, id string) (*PluginStatusDTO, error) {
	status, reason, err := s.svc.Status(id)
	if err != nil {
		return nil, translatePluginError(err)
	}
	return &PluginStatusDTO{ID: id, Status: string(status), LastError: reason}, nil
}

// RescanPlugins re-reads the plugin directory and reloads the enable flags, so
// the "refresh" button works after the user copies a plugin in.
//
// A directory with one broken plugin still returns the good ones; the joined
// error is reported as a string because Go's error wrapping does not survive
// the Wails bridge, and the UI shows it as a notice rather than a failure.
func (s *PluginService) RescanPlugins(ctx context.Context) ([]PluginInfoDTO, error) {
	if _, err := s.svc.Scan(ctx); err != nil {
		// Keep the scan result: the registry already registered what it could.
		// A reload failure only delays a newly installed plugin's stored flag;
		// the list below still reflects what exists on disk.
		_ = s.svc.ReloadEnabled(ctx)
		return s.ListPlugins(ctx)
	}
	return s.ListPlugins(ctx)
}

// toPluginInfoDTO flattens the registry entry into the JSON the UI reads.
func (s *PluginService) toPluginInfoDTO(ctx context.Context, info plugin.PluginInfo) PluginInfoDTO {
	capabilities := make([]string, 0, len(info.Capabilities))
	for _, capability := range info.Capabilities {
		capabilities = append(capabilities, string(capability))
	}
	providers := info.Providers
	if providers == nil {
		providers = []string{}
	}
	sources := info.Manifest.Sources
	if sources == nil {
		sources = []string{}
	}
	network := info.Manifest.Permissions.Network
	if network == nil {
		network = []string{}
	}
	settings := make([]PluginSettingDTO, 0, len(info.Settings))
	for _, declaration := range info.Settings {
		value := declaration.Default
		switch declaration.Type {
		case domain.PluginSettingTypeNumber:
			fallback := settingDefaultInt(declaration.Default)
			if s.settings != nil {
				value = s.settings.GetInt(ctx, info.Manifest.ID, declaration.Key, fallback)
			}
			value = clampSettingInt(value, declaration.Min, declaration.Max)
		case domain.PluginSettingTypeSwitch:
			fallback, _ := declaration.Default.(bool)
			if s.settings != nil {
				value = s.settings.GetBool(ctx, info.Manifest.ID, declaration.Key, fallback)
			}
		}
		label := declaration.Label
		if label == nil {
			label = map[string]string{}
		}
		settings = append(settings, PluginSettingDTO{
			Key:   declaration.Key,
			Type:  declaration.Type,
			Label: label,
			Value: value,
			Min:   declaration.Min,
			Max:   declaration.Max,
			Step:  declaration.Step,
		})
	}

	status := string(info.Status)
	if status == "" {
		status = string(domain.PluginStatusIdle)
	}

	return PluginInfoDTO{
		ID:           info.Manifest.ID,
		Name:         info.Manifest.Name,
		Description:  info.Manifest.Description,
		Version:      info.Manifest.Version,
		Author:       info.Manifest.Author,
		Capabilities: capabilities,
		Sources:      sources,
		Providers:    providers,
		Settings:     settings,
		Network:      network,
		KV:           info.Manifest.Permissions.KV,
		Enabled:      info.Enabled,
		Running:      info.Running,
		Status:       status,
		Invalid:      info.Invalid,
		LastError:    info.LastError,
	}
}

// translatePluginError turns registry sentinels into text a user can act on.
// The wrapped error is kept so callers can still classify it.
func translatePluginError(err error) error {
	switch {
	case errors.Is(err, domain.ErrPluginNotFound):
		return fmt.Errorf("this plugin is no longer installed: %w", err)
	case errors.Is(err, domain.ErrPluginProviderConflict):
		return fmt.Errorf("another plugin already provides this source: %w", err)
	case errors.Is(err, domain.ErrPluginProviderWithoutCapability):
		return fmt.Errorf("the plugin lists sources but cannot resolve streams: %w", err)
	case errors.Is(err, domain.ErrPluginSettingsUnavailable):
		return fmt.Errorf("plugin settings could not be saved: %w", err)
	case errors.Is(err, domain.ErrPluginRunningLimit):
		return fmt.Errorf("too many plugins are running; disable one first: %w", err)
	case errors.Is(err, domain.ErrPluginManifestInvalid):
		return fmt.Errorf("the plugin manifest is invalid: %w", err)
	case errors.Is(err, domain.ErrPluginArchiveConflict):
		return fmt.Errorf("a file already exists at the export destination: %w", err)
	case errors.Is(err, domain.ErrPluginArchiveUnsafe):
		return fmt.Errorf("the plugin id is not a valid folder name: %w", err)
	}
	return err
}
