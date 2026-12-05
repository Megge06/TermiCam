package tui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Megge06/TermiCam/internal/ascii"
)

// PersistedSettings mirrors the configurable fields in model.go
type PersistedSettings struct {
	RenderMode string `json:"render_mode"`
	ColorStyle string `json:"color_style"`
	// Color is only read to migrate configs written before color_style existed
	Color         bool    `json:"color"`
	Dither        bool    `json:"dither"`
	PaletteMode   string  `json:"palette_mode"`
	CustomPalette string  `json:"custom_palette"`
	Mirror        bool    `json:"mirror"`
	FPS           int     `json:"fps"`
	Ratio         float64 `json:"ratio"`
}

// DefaultSettings returns the fallback settings if no config file exists.
func DefaultSettings() PersistedSettings {
	return PersistedSettings{
		RenderMode:    ascii.ModeShape.String(),
		ColorStyle:    ascii.ColorOff.String(),
		Color:         false,
		Dither:        false,
		PaletteMode:   "detailed",
		CustomPalette: ascii.PaletteSimple,
		Mirror:        false,
		FPS:           30,
		Ratio:         0.45,
	}
}

// getConfigPath returns the platform-specific path
func getConfigPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	// Store in a subdirectory specific to TermiCam
	appDir := filepath.Join(configDir, "termicam")
	return filepath.Join(appDir, "config.json"), nil
}

// LoadSettings attempts to read and parse the configuration file from disk
func LoadSettings() PersistedSettings {
	defaults := DefaultSettings()

	path, err := getConfigPath()
	if err != nil {
		return defaults
	}

	// #nosec G304 -- Path is resolved safely from os.UserConfigDir and does not take user input
	data, err := os.ReadFile(path)
	if err != nil {
		return defaults
	}

	var saved PersistedSettings
	if err := json.Unmarshal(data, &saved); err != nil {
		return defaults
	}

	if _, ok := ascii.ParseRenderMode(saved.RenderMode); !ok {
		saved.RenderMode = defaults.RenderMode
	}
	if _, ok := ascii.ParseColorStyle(saved.ColorStyle); !ok {
		if saved.Color {
			saved.ColorStyle = ascii.ColorForeground.String()
		} else {
			saved.ColorStyle = ascii.ColorOff.String()
		}
	}

	if saved.PaletteMode == "" {
		saved.PaletteMode = defaults.PaletteMode
	}
	if saved.CustomPalette == "" {
		saved.CustomPalette = defaults.CustomPalette
	}

	// Simple validation for FPS to ensure it isn't invalid or zero
	if saved.FPS <= 0 {
		saved.FPS = defaults.FPS
	}

	if saved.Ratio <= 0 {
		saved.Ratio = defaults.Ratio
	}

	return saved
}

// SaveSettings writes the current configuration to disk.
func SaveSettings(settings PersistedSettings) error {
	path, err := getConfigPath()
	if err != nil {
		return err
	}

	// Ensure the parent directory exists
	err = os.MkdirAll(filepath.Dir(path), 0700)
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}

	// #nosec G304 -- Path is resolved safely from os.UserConfigDir and does not take user input
	return os.WriteFile(path, data, 0600)
}
