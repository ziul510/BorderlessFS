package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// TestSteamDiscovery uses a custom library with a synthetic 2024 manifest
func TestSteamDiscovery(t *testing.T) {
	root := t.TempDir()
	custom := t.TempDir()
	apps := filepath.Join(root, "steamapps")
	common := filepath.Join(custom, "steamapps", "common", "Test Install")
	for _, dir := range []string{apps, common} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(apps, "libraryfolders.vdf"), "\"libraryfolders\"\n{\n \"1\"\n {\n \"path\" \""+custom+"\"\n }\n}")
	manifest := filepath.Join(custom, "steamapps", "appmanifest_2537590.acf")
	writeFile(t, manifest, "\"appid\" \"2537590\"\n\"installdir\" \"Test Install\"\n")
	libraries := steamLibraries([]string{root})
	if target := resolveLaunch("", []install{steamInstall(libraries)}); target.route != steam || target.exe != "" {
		t.Fatalf("manifest did not enable Steam launch: %+v", target)
	}
	exe := filepath.Join(common, simulatorEXE)
	writeTestEXE(t, exe)
	if got := steamInstall(libraries); got.exe != exe {
		t.Fatalf("exe = %q, expected %q", got.exe, exe)
	}
	writeFile(t, manifest, "\"appid\" \"1250410\"\n\"installdir\" \"Test Install\"\n")
	if target := resolveLaunch("", []install{steamInstall(libraries)}); target.route != anyEdition {
		t.Fatalf("2020 manifest enabled launch: %+v", target)
	}
}

// TestLaunchSelection keeps explicit selections and gates both fallback routes
func TestLaunchSelection(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, simulatorEXE)
	writeTestEXE(t, exe)
	old := filepath.Join(root, "FlightSimulator.exe")
	writeFile(t, old, "test file")
	if checkEXE(old) == nil {
		t.Fatal("accepted MSFS 2020")
	}
	if target := resolveLaunch(exe, []install{{edition: xbox, registered: true}}); target.exe != exe || !target.configured {
		t.Fatalf("ignored user selection: %+v", target)
	}
	if target := resolveLaunch("", []install{{edition: steam}, {edition: xbox}}); target.route != anyEdition {
		t.Fatalf("unregistered fallback: %+v", target)
	}
	if target := resolveLaunch("", []install{{edition: steam}, {edition: xbox, registered: true}}); target.route != xbox {
		t.Fatalf("Xbox fallback missing: %+v", target)
	}
	if target := resolveLaunch("", []install{{edition: steam, registered: true}, {edition: xbox, exe: exe}}); target.exe != exe {
		t.Fatalf("Steam protocol hid the Xbox executable: %+v", target)
	}
	if err := startEXE(exe); err == nil {
		t.Fatal("accepted a launch of an invalid executable")
	}
}

// TestConfigSelection checks override, saved selection, and edition matching
func TestConfigSelection(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("BORDERLESSFS_USERCFG", "")
	paths := standardConfigs()
	for _, source := range []edition{steam, xbox} {
		if err := os.MkdirAll(filepath.Dir(paths[source]), 0700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, paths[source], "fixture")
		if actual := configEdition(paths[source]); actual != source {
			t.Fatalf("edition = %v, expected %v", actual, source)
		}
	}
	if got := selectConfig(""); got != paths[steam] {
		t.Fatalf("standard selection = %q", got)
	}
	if got := selectConfig(paths[xbox]); got != paths[steam] {
		t.Fatalf("standard path should precede saved path: %q", got)
	}
	t.Setenv("BORDERLESSFS_USERCFG", paths[xbox])
	if got := selectConfig(paths[steam]); got != paths[xbox] {
		t.Fatalf("override = %q", got)
	}
}

// TestMatchStartupConfig prevents editing a stale config after switching editions
func TestMatchStartupConfig(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("BORDERLESSFS_USERCFG", "")
	paths := standardConfigs()
	if got := matchStartupConfig(paths[steam], paths[steam], xbox); got != "" {
		t.Fatalf("missing Xbox config should leave no selection: %q", got)
	}
	custom := filepath.Join(t.TempDir(), "custom.opt")
	writeFile(t, custom, "fixture")
	if got := matchStartupConfig(paths[steam], custom, xbox); got != custom {
		t.Fatalf("missing Xbox config should allow a saved custom path: %q", got)
	}
	if err := os.MkdirAll(filepath.Dir(paths[xbox]), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, paths[xbox], "fixture")
	if got := matchStartupConfig(paths[steam], custom, xbox); got != paths[xbox] {
		t.Fatalf("Xbox fallback should select its config: %q", got)
	}
	t.Setenv("BORDERLESSFS_USERCFG", paths[steam])
	if got := matchStartupConfig(paths[steam], custom, xbox); got != paths[steam] {
		t.Fatalf("explicit config should keep precedence: %q", got)
	}
}

// TestSessionExecutable keeps Save & Start in effect until a fresh startup
func TestSessionExecutable(t *testing.T) {
	override := filepath.Join(t.TempDir(), simulatorEXE)
	manual := filepath.Join(t.TempDir(), simulatorEXE)
	writeTestEXE(t, override)
	writeTestEXE(t, manual)
	t.Setenv("BORDERLESSFS_SIM_EXE", override)
	active := application{prefs: preferences{Executable: manual}, sessionEXE: manual}
	if got := active.selectedEXE(); got != manual {
		t.Fatalf("session selection = %q, want %q", got, manual)
	}
	restarted := application{prefs: active.prefs}
	if got := restarted.selectedEXE(); got != override {
		t.Fatalf("restart selection = %q, want %q", got, override)
	}
}

// writeTestEXE supplies a header stub without shipping a simulator asset
func writeTestEXE(t *testing.T, path string) {
	t.Helper()
	data := make([]byte, 90)
	copy(data, "MZ")
	binary.LittleEndian.PutUint32(data[60:], 64)
	copy(data[64:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(data[68:], 0x8664)
	binary.LittleEndian.PutUint16(data[84:], 2)
	binary.LittleEndian.PutUint16(data[86:], 2)
	binary.LittleEndian.PutUint16(data[88:], 0x20b)
	writeFile(t, path, string(data))
}

// TestRejectNonPE rejects a zero-byte alias and a renamed text file
func TestRejectNonPE(t *testing.T) {
	path := filepath.Join(t.TempDir(), simulatorEXE)
	for _, data := range []string{"", "renamed text"} {
		writeFile(t, path, data)
		if checkEXE(path) == nil {
			t.Fatalf("accepted %q", data)
		}
	}
}

// TestExecutableEdition verifies that an explicit known install controls the fallback edition
func TestExecutableEdition(t *testing.T) {
	for _, item := range []struct {
		path string
		want edition
	}{
		{filepath.Join("D:/", "Steam", "steamapps", "common", "MSFS2024", simulatorEXE), steam},
		{filepath.Join("D:/", "XboxGames", "MSFS 2024", "Content", simulatorEXE), xbox},
		{filepath.Join("D:/", "Games", simulatorEXE), anyEdition},
	} {
		if got := executableEdition(item.path); got != item.want {
			t.Fatalf("%s = %v, want %v", item.path, got, item.want)
		}
	}
}
