package main

import (
	"errors"

	"github.com/go-gui-org/go-gui/gui"
	"golang.org/x/sys/windows/registry"
)

// loadPreferences imports Qt settings only before the first Go settings save
func loadPreferences(w *gui.Window) (preferences, error) {
	var saved *preferences
	if err := gui.LoadSettings(w, &saved); err != nil {
		return preferences{}, err
	}
	if saved != nil {
		return *saved, nil
	}
	legacy, err := legacyPreferences(registry.CURRENT_USER, `Software\BorderlessFS\BorderlessFS`)
	if err != nil || legacy == (preferences{}) {
		return legacy, err
	}
	return legacy, gui.SaveSettings(w, legacy)
}

// legacyPreferences reads the per-user groups written by Python's QSettings
func legacyPreferences(root registry.Key, appPath string) (preferences, error) {
	config, configErr := legacyPath(root, appPath+`\usercfg`, "custom_path")
	executable, exeErr := legacyPath(root, appPath+`\sim`, "exe_path")
	return preferences{Config: config, Executable: executable}, errors.Join(configErr, exeErr)
}

// legacyPath treats a missing group or value as an unset Qt preference
func legacyPath(root registry.Key, path, name string) (string, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer key.Close()
	value, _, err := key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return value, err
}
