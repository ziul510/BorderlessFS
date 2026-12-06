package main

import (
	_ "embed"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/appinfo"
	"github.com/go-gui-org/go-gui/gui/backend"
)

//go:embed assets/icon.png
var icon []byte

//go:embed appinfo.toml
var manifest []byte

//go:embed LICENSE
var licenseText string

//go:embed THIRD_PARTY_NOTICES
var thirdPartyText string

type preferences struct {
	Config     string
	Executable string
}

// statusMessage keeps the label text and error color together
type statusMessage struct {
	text   string
	failed bool
}

// statusLabel tracks the displayed message and the one waiting to replace it
type statusLabel struct {
	visible statusMessage
	pending *statusMessage
}

type application struct {
	prefs       preferences
	config      string
	current     mode
	canEdit     bool
	target      launchTarget
	sessionEXE  string
	status      string
	failed      bool
	busy        bool
	statusID    uint64
	statusLabel statusLabel
	exeInput    string
	exeError    string
	configError string
	picking     bool
	card        string
	motion      *windowMotion
}

// main opens the window before checking the simulator and configuration
func main() {
	setTheme()
	w := gui.NewWindow(gui.WindowCfg{
		State: &application{}, AppInfo: appinfo.MustParse(manifest), IconPNG: icon,
		Width: windowWidth, Height: windowHeight, FixedSize: true, BgColor: background,
		EnableTextHinting: true, OnEvent: windowEvent,
		OnInit: func(w *gui.Window) {
			w.TitlebarDark(true)
			w.SetView(mainView)
			runTask(w, "Finding MSFS 2024…", func(a application) application {
				prefs, settingsErr := loadPreferences(w)
				a.prefs = prefs
				a.config = selectConfig(a.prefs.Config)
				a.findTarget()
				a.config = matchStartupConfig(a.config, a.prefs.Config, a.target.route)
				a.readConfig()
				if settingsErr != nil {
					a.status, a.failed = "Could not load saved selections.", true
				}
				return a
			}, func(w *gui.Window) {
				if a := gui.State[application](w); a.config == "" {
					time.AfterFunc(250*time.Millisecond, func() {
						w.QueueCommand(func(w *gui.Window) {
							if gui.State[application](w).config == "" && !w.DialogIsVisible() {
								showMissingConfig(w)
							}
						})
					})
				} else if a.canEdit {
					w.SetFocus("mode-selector")
				}
			})
		},
	})
	backend.Run(w)
}

// runTask keeps the UI responsive and commits each result on the window thread
func runTask(w *gui.Window, status string, work func(application) application, done func(*gui.Window)) {
	a := gui.State[application](w)
	if a.busy {
		return
	}
	a.busy, a.status, a.failed = true, status, false
	a.statusID++
	updateStatusLabel(w)
	motionFor(w)
	snapshot := *a
	w.InvalidateLayout()
	go func() {
		next := work(snapshot)
		w.QueueCommand(func(w *gui.Window) {
			previous := a.current
			next.busy, next.card, next.motion, next.picking = false, a.card, a.motion, a.picking
			// The label timer may have fired while the task was running
			next.statusLabel = a.statusLabel
			*a = next
			updateStatusLabel(w)
			if next.current != previous {
				animateSelection(w, previous, next.current)
			}
			w.InvalidateLayout()
			if done != nil {
				done(w)
			}
			if next.status != "" {
				clearStatusLater(w, next.statusID)
			}
		})
	}()
}

// updateStatusLabel drops messages that change again within one second
func updateStatusLabel(w *gui.Window) {
	a := gui.State[application](w)
	label := &a.statusLabel
	message := statusMessage{text: a.status, failed: a.status != "" && a.failed}
	// Returning to the visible text cancels any pending change
	if message == label.visible {
		label.pending = nil
		return
	}
	// Repeating the same pending message leaves its timer running
	if label.pending != nil && *label.pending == message {
		return
	}
	label.pending = &message
	time.AfterFunc(time.Second, func() {
		w.QueueCommand(func(w *gui.Window) {
			// Check identity so an interrupted message has to wait a full second again
			if label.pending == &message {
				label.visible, label.pending = message, nil
				w.InvalidateLayout()
			}
		})
	})
}

// clearStatusLater restores the passive hint unless a newer operation is active
func clearStatusLater(w *gui.Window, id uint64) {
	time.AfterFunc(6*time.Second, func() {
		w.QueueCommand(func(w *gui.Window) {
			a := gui.State[application](w)
			if a.statusID == id {
				a.status, a.failed = "", false
				updateStatusLabel(w)
			}
		})
	})
}

// readConfig distinguishes repairable flag combinations from unreadable files
func (a *application) readConfig() {
	a.current, a.canEdit, a.status, a.failed = unknown, false, "", false
	if a.config == "" {
		a.status, a.failed = "UserCfg.opt not found. Select the file to continue.", true
		return
	}
	current, err := readMode(a.config)
	if err != nil {
		a.status, a.failed = err.Error(), true
		return
	}
	a.current, a.canEdit = current, true
	if current == unknown {
		a.status = unknownModeStatus
	}
}

// findTarget keeps explicit selections ahead of installation discovery
func (a *application) findTarget() {
	selected := a.selectedEXE()
	a.target = resolveLaunch(selected, nil)
	if a.target.exe == "" {
		a.target = resolveLaunch("", discovery(a.config, anyEdition))
	}
}

// selectedEXE keeps a manual pick active until the app restarts
func (a *application) selectedEXE() string {
	if a.sessionEXE != "" {
		return a.sessionEXE
	}
	return preferredEXE(a.prefs.Executable)
}

// save reports persistence errors without interrupting the current session
func (a *application) save(w *gui.Window) {
	if err := gui.SaveSettings(w, a.prefs); err != nil {
		a.status, a.failed = "Could not remember this selection.", true
	}
}

// selectMode updates the highlight only after rereading the saved configuration
func selectMode(w *gui.Window, chosen mode) {
	a := gui.State[application](w)
	if !a.canEdit || a.busy || a.picking {
		return
	}
	runTask(w, "Saving display mode…", func(a application) application {
		err := applyMode(a.config, chosen)
		a.readConfig()
		if err != nil {
			a.status, a.failed = "Could not save the display mode. "+err.Error(), true
		}
		return a
	}, nil)
}

// pickFile opens the Windows picker while preserving the current choice on cancel
func pickFile(w *gui.Window, title, path string, filters []gui.NativeFileFilter, picked func(*gui.Window, string)) {
	a := gui.State[application](w)
	if a.picking || a.busy {
		return
	}
	a.picking = true
	start := ""
	if path != "" {
		start = filepath.Dir(path)
	}
	open := func(w *gui.Window) {
		w.NativeOpenDialog(gui.NativeOpenDialogCfg{Title: title, StartDir: start, Filters: filters,
			OnDone: func(result gui.NativeDialogResult, w *gui.Window) {
				a := gui.State[application](w)
				a.picking = false
				if a.card == "" {
					shadeWindow(w, 0)
				} else if !w.DialogIsVisible() {
					// The in-window picker takes the card's dialog slot
					switch a.card {
					case "missing-config":
						showMissingConfig(w)
					case "choose-exe":
						drawEXEPrompt(w)
					}
				}
				switch result.Status {
				case gui.DialogOK:
					if paths := result.PathStrings(); len(paths) > 0 {
						picked(w, paths[0])
					}
				case gui.DialogError:
					a.statusID++
					a.status, a.failed = "File picker failed. "+result.ErrorMessage, true
					updateStatusLabel(w)
					if w.DialogIsVisible() {
						w.NativeMessageDialog(gui.NativeMessageDialogCfg{Title: "BorderlessFS", Body: result.ErrorMessage, Level: gui.AlertCritical})
					}
					w.InvalidateLayout()
					clearStatusLater(w, a.statusID)
				}
			}})
	}
	if a.card != "" {
		open(w)
		return
	}
	// Finish painting the dimmed main window before Windows opens a blocking picker
	shadeWindow(w, 1)
	time.AfterFunc(shadeDuration, func() { w.QueueCommand(open) })
}

// chooseConfig opens the Windows file picker without discarding the current file
func chooseConfig(w *gui.Window) {
	a := gui.State[application](w)
	// Configs can have backup names, and go-gui rejects wildcard extensions
	pickFile(w, "Select your UserCfg.opt", a.config, nil, selectConfigFile)
}

// selectConfigFile remembers the selection only after it passes the Video check
func selectConfigFile(w *gui.Window, path string) {
	var accepted bool
	runTask(w, "Reading configuration…", func(a application) application {
		nextMode, err := readMode(path)
		if err != nil {
			a.configError = "Cannot use this configuration. " + err.Error()
			a.status, a.failed = a.configError, true
			return a
		}
		accepted = true
		a.config, a.prefs.Config, a.configError = path, path, ""
		a.current, a.canEdit, a.status, a.failed = nextMode, true, "", false
		if nextMode == unknown {
			a.status = unknownModeStatus
		}
		a.save(w)
		a.findTarget()
		return a
	}, func(w *gui.Window) {
		if gui.State[application](w).card == "missing-config" {
			if accepted {
				dismissCard(w)
			} else {
				showMissingConfig(w)
			}
		}
	})
}

// browseEXE fills the path field without starting the simulator
func browseEXE(w *gui.Window) {
	a := gui.State[application](w)
	pickFile(w, "Select executable (.exe)", a.exeInput, []gui.NativeFileFilter{
		{Name: "Executable files", Extensions: []string{"exe"}},
	}, func(w *gui.Window, path string) {
		a := gui.State[application](w)
		a.exeInput, a.exeError = path, ""
		w.InvalidateLayout()
	})
}

// saveAndStart leaves the draft and previous choice intact when validation or launch fails
func saveAndStart(w *gui.Window) {
	a := gui.State[application](w)
	path := strings.TrimSpace(strings.Trim(strings.TrimSpace(a.exeInput), "\""))
	if path == "" {
		a.exeError = "Enter the path to FlightSimulator2024.exe."
		drawEXEPrompt(w)
		return
	}
	if !filepath.IsAbs(path) {
		a.exeError = "Choose an absolute path to FlightSimulator2024.exe."
		drawEXEPrompt(w)
		return
	}
	runTask(w, "Checking the executable…", func(a application) application {
		a.exeError = ""
		if err := checkEXE(path); err != nil {
			a.exeError, a.status = err.Error(), ""
			return a
		}
		message, err := launchSelected(a.config, path)
		if err != nil {
			a.exeError, a.status = err.Error(), ""
			return a
		}
		a.prefs.Executable, a.sessionEXE = path, path
		a.status, a.failed = message, false
		a.findTarget()
		a.save(w)
		return a
	}, func(w *gui.Window) {
		a := gui.State[application](w)
		if a.card != "choose-exe" {
			return
		}
		if a.exeError == "" {
			dismissCard(w)
		} else {
			drawEXEPrompt(w)
		}
	})
}

// startSimulator refreshes discovery before opening the prompt
func startSimulator(w *gui.Window) {
	a := gui.State[application](w)
	if a.busy || a.picking {
		return
	}
	// With automatic discovery disabled, a missing target can be picked immediately
	if a.target == (launchTarget{}) && autoDiscoveryDisabled() {
		showEXEPrompt(w)
		return
	}
	var missing bool
	runTask(w, "Starting MSFS 2024…", func(a application) application {
		missing = errors.Is(a.requestLaunch(), errNoInstall)
		return a
	}, func(w *gui.Window) {
		if missing && !w.DialogIsVisible() {
			showEXEPrompt(w)
		}
	})
}

// windowEvent closes help on an outside press and keeps the licenses one shortcut away
func windowEvent(event *gui.Event, w *gui.Window) {
	a := gui.State[application](w)
	if a.card == "mode-help" && event.Type == gui.EventMouseDown && event.MouseButton == gui.MouseLeft &&
		(event.MouseX < 22 || event.MouseX >= 458 || event.MouseY < 10 || event.MouseY >= 274) {
		dismissCard(w)
		event.IsHandled = true
	}
	if !a.picking && (a.card == "" || a.card == "mode-help") && event.Type == gui.EventKeyDown && event.KeyCode == gui.KeyL && event.Modifiers == gui.ModCtrl {
		showLicenses(w)
		event.IsHandled = true
	}
}

// requestLaunch reports the result of the launch request without inferring game state
func (a *application) requestLaunch() error {
	message, err := launchSelected(a.config, a.selectedEXE())
	a.findTarget()
	a.status, a.failed = message, err != nil
	if err != nil {
		a.status = err.Error()
	}
	return err
}
