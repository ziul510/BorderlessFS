package main

import (
	"crypto/rand"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// TestLegacyPreferences uses the same groups and string values as Qt
func TestLegacyPreferences(t *testing.T) {
	appPath := `Software\BorderlessFS-test-` + rand.Text()
	app, _, err := registry.CreateKey(registry.CURRENT_USER, appPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = app.Close()
		_ = registry.DeleteKey(registry.CURRENT_USER, appPath)
	})
	for _, setting := range []struct{ group, name, value string }{
		{"usercfg", "custom_path", `D:\Sim\UserCfg.opt`},
		{"sim", "exe_path", `D:\Sim\FlightSimulator2024.exe`},
	} {
		key, _, err := registry.CreateKey(app, setting.group, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = registry.DeleteKey(app, setting.group) })
		err = key.SetStringValue(setting.name, setting.value)
		_ = key.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	want := preferences{Config: `D:\Sim\UserCfg.opt`, Executable: `D:\Sim\FlightSimulator2024.exe`}
	if got, err := legacyPreferences(registry.CURRENT_USER, appPath); got != want || err != nil {
		t.Fatalf("legacy preferences = %+v, error = %v", got, err)
	}
}
