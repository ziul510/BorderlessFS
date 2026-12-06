package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestModes exercises the same read and replacement entry points as the window
func TestModes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "UserCfg.opt")
	fixture := "\xef\xbb\xbfVersion 9\r\n{Video\r\n\twINDOWED 0   # comment\r\n\tFullscreenBorderless 0\n\tFullscreen 1\r\n\tOther \xff\r\n}\r\n{Audio\n Windowed 9\n}"
	for _, trial := range []struct {
		mode  mode
		flags [3]string
	}{
		{fullscreen, [3]string{"0", "0", "1"}},
		{windowed, [3]string{"1", "0", "0"}},
		{borderless, [3]string{"0", "1", "0"}},
	} {
		t.Run(modeNames[trial.mode], func(t *testing.T) {
			writeFile(t, path, fixture)
			if err := applyMode(path, trial.mode); err != nil {
				t.Fatal(err)
			}
			expect := strings.NewReplacer("wINDOWED 0", "wINDOWED "+trial.flags[0],
				"FullscreenBorderless 0", "FullscreenBorderless "+trial.flags[1],
				"Fullscreen 1", "Fullscreen "+trial.flags[2]).Replace(fixture)
			assertFile(t, path, expect)
			if actual, err := readMode(path); actual != trial.mode || err != nil {
				t.Fatalf("mode = %v, error = %v", actual, err)
			}
		})
	}
}

// TestMissingFlags checks insertion without adding the optional flag
func TestMissingFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "UserCfg.opt")
	writeFile(t, path, "{Video\r\n\tWindowed 1\r\n}\n")
	if current, err := readMode(path); current != windowed || err != nil {
		t.Fatalf("current = %v, error = %v", current, err)
	}
	if err := applyMode(path, borderless); err != nil {
		t.Fatal(err)
	}
	assertFile(t, path, "{Video\r\n\tWindowed 0\r\n\tFullscreenBorderless 1\r\n}\n")
}

// TestInvalidVideo separates fixable numeric flags from malformed files
func TestInvalidVideo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "UserCfg.opt")
	for _, input := range []string{
		"{VideoExtra\n Windowed 1\n}", "{Video\n Windowed 1\n",
		"{Video\n Windowed nope\n}", "{Video\n Windowed 0\n Windowed 1\n}",
		"{Video\n Windowed 1unexpected\n}", "{Video\n Windowed +-1\n}", "{Video { \n Windowed 1\n}",
	} {
		writeFile(t, path, input)
		if err := applyMode(path, windowed); err == nil {
			t.Fatalf("accepted %q", input)
		}
		assertFile(t, path, input)
	}
	for _, input := range []string{
		"{Video\n Windowed 1\n FullscreenBorderless 1\n}",
		"{Video\n Windowed 7\n}",
	} {
		writeFile(t, path, input)
		if current, err := readMode(path); current != unknown || err != nil {
			t.Fatalf("current = %v, error = %v for %q", current, err, input)
		}
		if err := applyMode(path, fullscreen); err != nil {
			t.Fatal(err)
		}
	}
}

// TestLegacyModeFlags covers values the Python parser reads as ordinary integers
func TestLegacyModeFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "UserCfg.opt")
	for _, trial := range []struct {
		flags string
		want  mode
	}{
		{" Windowed 01\n FullscreenBorderless -0\n Fullscreen 1\n", windowed},
		{" FullscreenBorderless +01\n Fullscreen 9\n", borderless},
		{" Fullscreen 01\n", fullscreen},
		{" Fullscreen 0\n", unknown},
	} {
		writeFile(t, path, "{Video\n"+trial.flags+"}\n")
		if got, err := readMode(path); err != nil || got != trial.want {
			t.Errorf("%q gives mode %v, error %v, want %v", trial.flags, got, err, trial.want)
		}
	}
}

// TestUTF16 retains the BOM, line endings, and unrelated UTF-16 units
func TestUTF16(t *testing.T) {
	for _, big := range []bool{false, true} {
		b := videoBlock{width: 2, bigEndian: big}
		bom, sample := []byte{0xff, 0xfe}, []byte{0xa9, 0x03}
		if big {
			bom, sample = []byte{0xfe, 0xff}, []byte{0x03, 0xa9}
		}
		input := append(b.appendASCII(bom, "{Video\r\n Name "), sample...)

		// The inserted flag follows the indentation on Windowed
		expected := b.appendASCII(bytes.Clone(input), "\r\n Windowed 0\r\n FullscreenBorderless 1\r\n}\r")
		input = b.appendASCII(input, "\r\n Windowed 1\r\n}\r")
		path := filepath.Join(t.TempDir(), "UserCfg.opt")
		writeFile(t, path, string(input))
		if err := applyMode(path, borderless); err != nil {
			t.Fatal(err)
		}
		assertFile(t, path, string(expected))
	}
}

// TestFailedReplace holds a Windows handle without delete sharing
func TestFailedReplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "UserCfg.opt")
	input := "{Video\n Windowed 1\n FullscreenBorderless 0\n}"
	writeFile(t, path, input)
	ptr, _ := windows.UTF16PtrFromString(path)
	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyMode(path, fullscreen); err == nil {
		t.Error("updated a file without delete sharing")
	}
	_ = windows.CloseHandle(handle)
	assertFile(t, path, input)
	if err := os.Chmod(path, 0444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0666) })
	if err := applyMode(path, fullscreen); err == nil {
		t.Error("updated a read-only file")
	}
	assertFile(t, path, input)
	list, err := os.ReadDir(dir)
	if err != nil || len(list) != 1 {
		t.Fatalf("staged file remains: %v (%v)", list, err)
	}
}

// writeFile creates a disposable fixture
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

// assertFile compares the full file, including encoding and separators
func assertFile(t *testing.T, path, expected string) {
	t.Helper()
	actual, err := os.ReadFile(path)
	if err != nil || string(actual) != expected {
		t.Fatalf("file = %q, expected %q, error = %v", actual, expected, err)
	}
}
