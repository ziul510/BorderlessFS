package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestApplyModeThroughLinks checks that a save updates the target and keeps the links
func TestApplyModeThroughLinks(t *testing.T) {
	const original = "\xef\xbb\xbf{Video\r\n Windowed 1 # keep\r\n FullscreenBorderless 0\r\n Name \xff\r\n}\r\n"
	const expected = "\xef\xbb\xbf{Video\r\n Windowed 0 # keep\r\n FullscreenBorderless 1\r\n Name \xff\r\n}\r\n"
	for _, name := range []string{"junction", "directory symlink", "file symlink through junction"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			physical := filepath.Join(root, "physical")
			if err := os.Mkdir(physical, 0700); err != nil {
				t.Fatal(err)
			}
			alias := filepath.Join(root, "alias")
			if name == "directory symlink" {
				makeConfigSymlink(t, physical, alias)
			} else {
				// A junction can be created without symlink privileges
				cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/j", "alias", "physical")
				cmd.Dir = root
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("create junction: %v\n%s", err, output)
				}
			}

			selected := filepath.Join(alias, "UserCfg.opt")
			target := filepath.Join(physical, "UserCfg.opt")
			if name == "file symlink through junction" {
				// Place the real config outside the junction to check the replacement destination
				target = filepath.Join(root, "sim.opt")
				writeFile(t, target, original)
				makeConfigSymlink(t, `..\sim.opt`, filepath.Join(physical, "UserCfg.opt"))
			} else {
				writeFile(t, target, original)
			}
			if err := applyMode(selected, borderless); err != nil {
				t.Fatal(err)
			}
			assertFile(t, target, expected)
			assertFile(t, selected, expected)
			if name == "file symlink through junction" {
				if info, err := os.Lstat(selected); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("config symlink was lost: %v (%v)", info, err)
				}
			}
		})
	}
}

// TestApplyModeLongPath exercises buffer growth and replacement with extended paths
func TestApplyModeLongPath(t *testing.T) {
	// Two components exceed MAX_PATH without exceeding NTFS's per-component limit
	dir := filepath.Join(t.TempDir(), strings.Repeat("a", 150), strings.Repeat("b", 150))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "UserCfg.opt")
	writeFile(t, path, "{Video\n Windowed 1\n FullscreenBorderless 0\n}\n")
	if err := applyMode(path, borderless); err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "{Video\n Windowed 0\n FullscreenBorderless 1\n}\n")
}

// TestResolveConfigPathFallback checks that only the opened file can be replaced
func TestResolveConfigPathFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "UserCfg.opt")
	other := filepath.Join(dir, "backup.opt")
	writeFile(t, path, "same bytes")
	writeFile(t, other, "same bytes")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if got := resolveConfigPathFallback(path, file); !filepath.IsAbs(got) {
		t.Fatalf("fallback for opened file returned %q", got)
	}
	if got := resolveConfigPathFallback(other, file); got != "" {
		t.Fatalf("fallback accepted a different file: %q", got)
	}
}

// makeConfigSymlink skips only when Windows requires symlink privileges
func makeConfigSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
			t.Skipf("create symlink: %v", err)
		}
		t.Fatal(err)
	}
}
