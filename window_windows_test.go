package main

import (
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-gui-org/go-gui/gui"
)

// TestModeSelector drives the actual control and checks the configuration on disk
func TestModeSelector(t *testing.T) {
	path := filepath.Join(t.TempDir(), "UserCfg.opt")
	writeFile(t, path, "{Video\n Windowed 0\n FullscreenBorderless 0\n}\n")
	a := &application{config: path}
	a.readConfig()
	w := testWindow(t, a)
	for _, key := range []gui.KeyCode{gui.KeyRight, gui.KeyRight, gui.KeyLeft, gui.KeyLeft} {
		before := a.current
		if err := w.TestKey("mode-selector", key, 0); err != nil {
			t.Fatal(err)
		}
		waitForTask(t, w, a)
		expected := before + 1
		if key == gui.KeyLeft {
			expected = before - 1
		}
		if current, err := readMode(path); err != nil || a.current != expected || current != expected {
			t.Fatalf("selector=%v saved=%v expected=%v error=%v", a.current, current, expected, err)
		}
	}
	if err := w.TestKey("mode-selector", gui.KeyLeft, 0); err != nil || a.busy {
		t.Fatalf("arrow at selector boundary started work: %v", err)
	}

	// The simulator or an editor can change the file while the window stays open
	writeFile(t, path, "{Video\n Windowed 1\n FullscreenBorderless 0\n}\n")
	if err := w.TestClick(gui.ScopeID("mode-selector", "mode-Fullscreen")); err != nil {
		t.Fatal(err)
	}
	waitForTask(t, w, a)
	if current, err := readMode(path); err != nil || current != fullscreen {
		t.Fatalf("reselecting the highlighted mode left disk at %v: %v", current, err)
	}

	// Reselecting the saved mode preserves inferred flags and legacy numeric spelling
	unchanged := "{Video\n Windowed +00\n}\n"
	writeFile(t, path, unchanged)
	if err := w.TestClick(gui.ScopeID("mode-selector", "mode-Fullscreen")); err != nil {
		t.Fatal(err)
	}
	waitForTask(t, w, a)
	assertFile(t, path, unchanged)
}

// TestStatusLabelDelay checks fast saves and requires a fresh delay for each change
func TestStatusLabelDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &application{}
		w := testWindow(t, a)
		finish := make(chan struct{}, 1)
		defer close(finish)
		const saving = "Saving display mode…"
		save := func(a application) application {
			<-finish
			a.status = ""
			return a
		}
		checkVisible := func(elapsed time.Duration, want string) {
			t.Helper()
			time.Sleep(elapsed)
			synctest.Wait()
			w.FrameFn()
			if got := a.statusLabel.visible.text; got != want {
				t.Fatalf("visible status = %q, want %q", got, want)
			}
		}

		runTask(w, saving, save, nil)
		checkVisible(400*time.Millisecond, "")
		finish <- struct{}{}
		checkVisible(0, "")

		// The first save's timer expires before the second save qualifies
		runTask(w, saving, save, nil)
		checkVisible(999*time.Millisecond, "")
		checkVisible(time.Millisecond, saving)
		finish <- struct{}{}
		checkVisible(0, saving)
		checkVisible(999*time.Millisecond, saving)
		checkVisible(time.Millisecond, "")
	})
}

// TestStartPrompt keeps a wrong executable in the correction flow
func TestStartPrompt(t *testing.T) {
	t.Setenv("BORDERLESSFS_NO_AUTODETECT", "1")
	a := &application{}
	w := testWindow(t, a)
	if err := w.TestClick("start-sim"); err != nil {
		t.Fatal(err)
	}
	if !w.DialogIsVisible() {
		t.Fatal("Start Sim did not open the path prompt")
	}
	focused := w.FocusID()
	if !strings.HasSuffix(focused, "exe-path") {
		t.Fatalf("focus = %q", focused)
	}
	if err := w.TestType(focused, filepath.Join(t.TempDir(), "FlightSimulator.exe")); err != nil {
		t.Fatal(err)
	}
	if err := w.TestKey(focused, gui.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	waitForTask(t, w, a)
	if !w.DialogIsVisible() || !strings.Contains(a.exeError, "MSFS 2020") || a.prefs.Executable != "" {
		t.Fatalf("invalid path was accepted or not explained: %q", a.exeError)
	}
}

// TestConfigFooter opens the location card when no config was found
func TestConfigFooter(t *testing.T) {
	w := testWindow(t, &application{})
	if err := w.TestClick("configuration"); err != nil {
		t.Fatal(err)
	}
	if !w.DialogIsVisible() {
		t.Fatal("the footer did not open the missing-config prompt")
	}
}

// TestBrowseActions catches filter errors before the picker reaches a native backend
func TestBrowseActions(t *testing.T) {
	a := &application{}
	w := testWindow(t, a)
	showMissingConfig(w)
	w.FrameFn()
	locateID := w.FocusID()
	if err := w.TestClick(locateID); err != nil {
		t.Fatal(err)
	}
	if !a.picking || !strings.HasSuffix(w.FocusID(), "fb_list") {
		t.Fatalf("config picker did not open: focus=%q status=%q", w.FocusID(), a.status)
	}
	w.DialogDismiss()
	if a.picking || !w.DialogIsVisible() || a.card != "missing-config" {
		t.Fatal("cancel did not restore the config card")
	}

	showEXEPrompt(w)
	a.exeInput = filepath.Join(t.TempDir(), simulatorEXE)
	w.FrameFn()
	browseID := strings.TrimSuffix(w.FocusID(), "exe-path") + "browse-exe"
	if err := w.TestClick(browseID); err != nil {
		t.Fatal(err)
	}
	if !a.picking || !strings.HasSuffix(w.FocusID(), "fb_list") {
		t.Fatalf("executable picker did not open: focus=%q status=%q", w.FocusID(), a.status)
	}
	w.DialogDismiss()
	if a.picking || !w.DialogIsVisible() || !strings.HasSuffix(w.FocusID(), "exe-path") || a.exeInput == "" {
		t.Fatal("cancel did not restore the executable card and draft")
	}
}

// testWindow starts the same view with a disposable state and no desktop window
func testWindow(t *testing.T, a *application) *gui.Window {
	t.Helper()
	w := gui.NewTestWindow(t, gui.WindowCfg{State: a, Width: windowWidth, Height: windowHeight, OnEvent: windowEvent})
	w.TestRender(mainView)
	return w
}

// waitForTask drains the worker result through the window's normal update queue
func waitForTask(t *testing.T, w *gui.Window, a *application) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for a.busy && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		w.FrameFn()
	}
	if a.busy {
		t.Fatal("window did not receive the worker result")
	}
}

// TestBadConfigurationSelection retains a valid config when a replacement is malformed
func TestBadConfigurationSelection(t *testing.T) {
	t.Setenv("BORDERLESSFS_NO_AUTODETECT", "1")
	root := t.TempDir()
	valid := filepath.Join(root, "UserCfg.opt")
	invalid := filepath.Join(root, "invalid.opt")
	writeFile(t, valid, "{Video\n Windowed 0\n FullscreenBorderless 1\n}\n")
	writeFile(t, invalid, "{Video\n Windowed 1\n")
	a := &application{config: valid, prefs: preferences{Config: valid}}
	a.readConfig()
	w := testWindow(t, a)
	selectConfigFile(w, invalid)
	waitForTask(t, w, a)
	if a.config != valid || a.prefs.Config != valid || a.current != borderless || !a.canEdit || !a.failed {
		t.Fatalf("invalid selection changed the configuration: %+v", a)
	}
}

// TestFailedSaveAndStart keeps a rejected process request in the executable prompt
func TestFailedSaveAndStart(t *testing.T) {
	t.Setenv("BORDERLESSFS_NO_AUTODETECT", "1")
	path := filepath.Join(t.TempDir(), simulatorEXE)
	writeTestEXE(t, path)
	a := &application{}
	w := testWindow(t, a)
	showEXEPrompt(w)
	a.exeInput = path
	w.FrameFn()
	saveAndStart(w)
	waitForTask(t, w, a)
	if !w.DialogIsVisible() || a.exeError == "" || a.prefs.Executable != "" {
		t.Fatalf("failed request was remembered or hidden: %+v", a)
	}
}

// TestSelectionAndModalMotion checks the different animation durations
func TestSelectionAndModalMotion(t *testing.T) {
	a := &application{current: fullscreen, canEdit: true}
	w := testWindow(t, a)
	w.TestStep(0)
	m := motionFor(w)
	a.current = borderless
	animateSelection(w, fullscreen, borderless)
	w.TestStep(70 * time.Millisecond)
	if m.thumb <= thumbX(fullscreen) || m.thumb >= thumbX(borderless) || m.labels[borderless] < .49 || m.labels[borderless] > .51 {
		t.Fatalf("mid-animation thumb = %v, label = %v", m.thumb, m.labels[borderless])
	}
	w.TestStep(70 * time.Millisecond)
	if m.thumb >= thumbX(borderless) || m.labels[borderless] != 1 {
		t.Fatal("the label should finish before the thumb")
	}
	w.TestStep(40 * time.Millisecond)
	if m.thumb != thumbX(borderless) || m.labels[fullscreen] != 0 {
		t.Fatal("selection animation did not settle")
	}
	showHelp(w)
	w.TestStep(75 * time.Millisecond)
	if m.shade < .49 || m.shade > .51 {
		t.Fatalf("mid-animation shade = %v", m.shade)
	}
	w.TestStep(75 * time.Millisecond)
	if m.shade != 1 {
		t.Fatal("modal shade did not settle")
	}
	w.EventFn(&gui.Event{Type: gui.EventMouseDown, MouseButton: gui.MouseLeft, MouseX: 8, MouseY: 8})
	w.TestStep(150 * time.Millisecond)
	if a.card != "" || m.shade != 0 || w.DialogIsVisible() {
		t.Fatalf("outside click did not clear help: card=%q shade=%v", a.card, m.shade)
	}
}

// TestPillMotion verifies the 80 ms press and release without clicking Start Sim
func TestPillMotion(t *testing.T) {
	a := &application{}
	w := testWindow(t, a)
	w.TestStep(0)
	w.EventFn(&gui.Event{Type: gui.EventMouseMove, MouseX: 240, MouseY: 184})
	w.TestStep(0)
	w.EventFn(&gui.Event{Type: gui.EventMouseDown, MouseButton: gui.MouseLeft, MouseX: 240, MouseY: 184})
	w.TestStep(0)
	w.TestStep(0)
	w.TestStep(40 * time.Millisecond)
	press := motionFor(w).pills["start-sim"]
	if press == nil || press.scale < .984 || press.scale > .986 {
		t.Fatalf("mid-press = %+v", press)
	}
	w.TestStep(40 * time.Millisecond)
	if press.scale != .97 {
		t.Fatalf("held scale = %v", press.scale)
	}
	// Release outside the button so the test never requests a process launch
	w.EventFn(&gui.Event{Type: gui.EventMouseMove, MouseX: 2, MouseY: 150})
	w.EventFn(&gui.Event{Type: gui.EventMouseUp, MouseButton: gui.MouseLeft, MouseX: 2, MouseY: 150})
	w.TestStep(0)
	w.TestStep(0)
	w.TestStep(80 * time.Millisecond)
	if press.scale != 1 || w.DialogIsVisible() {
		t.Fatalf("released scale = %v, dialog = %v", press.scale, w.DialogIsVisible())
	}
}
