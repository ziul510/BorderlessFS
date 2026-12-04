package main

import (
	"strings"

	"github.com/go-gui-org/go-glyph"
	"github.com/go-gui-org/go-gui/gui"
)

const cardWidth = 436

// setTheme keeps the cards flat over the app's own dark backdrop
func setTheme() {
	gui.SetTheme(gui.ThemeDark.WithBorders(true))
	gui.DefaultDialogStyle.Shadow = nil
	gui.DefaultDialogStyle.BlurRadius = 0
}

// showCard uses one inset and focus scope for all centered prompts
func showCard(w *gui.Window, id, focus string, height float32, view func(*gui.Window) gui.View) {
	a := gui.State[application](w)
	// Reflow a visible card's height without stealing the input's current focus
	opening := a.card != id || !w.DialogIsVisible()
	a.card = id
	w.Dialog(gui.DialogCfg{
		ID: id, FocusID: focus, DialogType: gui.DialogCustom, Width: cardWidth, Height: height,
		Color: background, ColorBorder: hairline, Radius: gui.RadiusPx(8),
		SizeBorder: gui.BorderPx(1), Padding: gui.NoPadding, CustomView: view,
		OnCancelNo: func(w *gui.Window) { cardClosed(w) },
	})
	if opening {
		shadeWindow(w, 1)
	}
}

// dismissCard restores the main view and its focus using the same fade as Escape
func dismissCard(w *gui.Window) {
	w.DialogDismiss()
	cardClosed(w)
}

// cardClosed follows the widget team's dismissal callback without closing it twice
func cardClosed(w *gui.Window) {
	gui.State[application](w).card = ""
	shadeWindow(w, 0)
	w.InvalidateLayout()
}

// cardSurface maps positions inside a bordered point-aligned dialog
func cardSurface(content ...gui.View) gui.View {
	return gui.Canvas(gui.ContainerCfg{
		Sizing: gui.FillFill, Padding: gui.NoPadding, SizeBorder: gui.NoBorder, Content: content,
	})
}

// cardLine paints text on the chosen line with an explicit baseline slot
func cardLine(x, y, width float32, value string, size float32, color gui.Color, face glyph.Typeface) gui.View {
	return place(x-1, y-1, width, size+6, label(value, size, color, face))
}

// cardLines preserves the spacing between lines in the compact dialogs
func cardLines(y float32, lines string, size, step float32, color gui.Color, face glyph.Typeface) []gui.View {
	parts := strings.Split(lines, "\n")
	views := make([]gui.View, 0, len(parts))
	for i, line := range parts {
		views = append(views, cardLine(18, y+float32(i)*step, 400, line, size, color, face))
	}
	return views
}

// cardButton aligns pill faces to dialog coordinates rather than text height
func cardButton(x, y float32, cfg gui.ButtonCfg) gui.View {
	return place(x-1, y-1, cfg.Width, cfg.Height, animatedPill(cfg))
}

// showMissingConfig describes the standard locations and keeps errors visible
func showMissingConfig(w *gui.Window) {
	a := gui.State[application](w)
	height, buttonY := float32(203), float32(153)
	if a.configError != "" {
		height, buttonY = 238, 188
	}
	showCard(w, "missing-config", "locate-config", height, func(w *gui.Window) gui.View {
		a := gui.State[application](w)
		views := []gui.View{cardLine(18, 17, 400, "Your UserCfg.opt wasn't found", 15, text, glyph.TypefaceBold)}
		views = append(views, cardLines(45, "BorderlessFS checked the usual Steam and Xbox folders\nfor UserCfg.opt. MSFS 2024 stores your display mode in\nthat file.", 13, 17, muted, glyph.TypefaceRegular)...)
		views = append(views, cardLines(105, "Steam: %APPDATA%\\Microsoft Flight Simulator 2024 - Xbox:\nMicrosoft.Limitless package.", 13, 17, muted, glyph.TypefaceItalic)...)
		if a.configError != "" {
			views = append(views, cardError(w, 148, a.configError))
		}
		cfg := pill("locate-config", "Locate file...", 140, 34, 13, true, chooseConfig)
		cfg.Disabled = a.busy
		return cardSurface(append(views, cardButton(278, buttonY, cfg))...)
	})
}

// showEXEPrompt opens the executable card with a fresh editable path
func showEXEPrompt(w *gui.Window) {
	a := gui.State[application](w)
	a.exeInput, a.exeError = a.target.exe, ""
	drawEXEPrompt(w)
}

// drawEXEPrompt keeps path correction and validation in the same card
func drawEXEPrompt(w *gui.Window) {
	a := gui.State[application](w)
	height, buttonY := float32(224), float32(175)
	if a.exeError != "" {
		height, buttonY = 260, 211
	}
	showCard(w, "choose-exe", "exe-path", height, func(w *gui.Window) gui.View {
		a := gui.State[application](w)
		border := hairline
		if a.exeError != "" {
			border = failure
		}
		views := []gui.View{cardLine(18, 17, 400, "Where is MSFS 2024 installed?", 15, text, glyph.TypefaceBold)}
		views = append(views, cardLines(43, "BorderlessFS checked Steam libraries and XboxGames\nfolders for the simulator executable. Choose the file once\nand BorderlessFS will remember the path.", 13, 17, muted, glyph.TypefaceRegular)...)
		views = append(views,
			cardLine(18, 99, 400, "Path to executable (.exe)", 13, muted, glyph.TypefaceBold),
			place(17, 119, 400, 41, gui.Input(gui.InputCfg{
				ID: "exe-path", Text: a.exeInput, Placeholder: "C:\\Games\\...\\FlightSimulator2024.exe",
				Sizing: gui.FixedFixed, Width: 400, Height: 41, Radius: gui.RadiusPx(6), SizeBorder: gui.BorderPx(1),
				Padding: gui.NewPadding(8, 11, 8, 11), ReadOnly: a.busy,
				Colors:           gui.ColorSet{Base: trackFill, Border: border, BorderFocus: border},
				TextStyle:        font(13, text, glyph.TypefaceRegular),
				PlaceholderStyle: font(13, muted, glyph.TypefaceRegular),
				A11YCfg:          gui.A11YCfg{A11YLabel: "Path to executable"},
				OnTextChanged: func(value string, ctx gui.EventCtx) {
					a := gui.State[application](ctx.Window)
					a.exeInput = value
					if a.exeError != "" {
						a.exeError = ""
						ctx.Window.QueueCommand(func(w *gui.Window) {
							if gui.State[application](w).card == "choose-exe" {
								drawEXEPrompt(w)
							}
						})
					}
				},
				OnTextCommit: func(value string, reason gui.InputCommitReason, ctx gui.EventCtx) {
					if reason == gui.InputCommitEnter {
						gui.State[application](ctx.Window).exeInput = value
						saveAndStart(ctx.Window)
					}
				},
			})),
		)
		if a.exeError != "" {
			views = append(views, cardError(w, 166, a.exeError))
		}
		browse := pill("browse-exe", "Browse...", 120, 34, 13, false, browseEXE)
		start := pill("save-start", "Save & Start", 140, 34, 13, true, saveAndStart)
		browse.Disabled, start.Disabled = a.busy, a.busy
		return cardSurface(append(views, cardButton(150, buttonY, browse), cardButton(278, buttonY, start))...)
	})
}

// cardError keeps long system messages inside the card and exposes full text to screen readers
func cardError(w *gui.Window, y float32, message string) gui.View {
	s := font(13, gui.RGB(249, 142, 151), glyph.TypefaceRegular)
	return place(17, y-1, 400, 30, gui.Column(gui.ContainerCfg{
		Sizing: gui.FillFill, Padding: gui.NewPadding(4, 9, 3, 9), Radius: gui.RadiusPx(6), SizeBorder: gui.BorderPx(1),
		Color: blend(background, failure, .14), ColorBorder: blend(background, failure, .45), VAlign: gui.VAlignMiddle,
		Content: []gui.View{gui.Text(gui.TextCfg{
			Text: middleElide(w, message, 376, s), TextStyle: s, A11YCfg: gui.A11YCfg{A11YLabel: message},
		})},
	}))
}

// showHelp matches the reference's type hierarchy, line rhythm and lower-right action
func showHelp(w *gui.Window) {
	showCard(w, "mode-help", "close-help", 264, func(w *gui.Window) gui.View {
		views := []gui.View{cardLine(18, 17, 400, "What's Borderless Fullscreen?", 14, text, glyph.TypefaceBold)}
		views = append(views, cardLines(42, "The simulator fills your display in a window without a frame.\nIt looks fullscreen while Windows manages the desktop.", 12, 16, muted, glyph.TypefaceRegular)...)
		views = append(views, cardLine(18, 88, 400, "Why choose Borderless over Fullscreen?", 14, text, glyph.TypefaceBold))
		views = append(views, cardLines(113, "•  Switch between apps with Alt+Tab.\n•  Keep overlays and capture tools available.\n•  Use other monitors while you fly.\n•  Keep the simulator visible while another app has focus.", 12, 22, text, glyph.TypefaceRegular)...)
		views = append(views, cardLine(18, 201, 400, "Tip: match the simulator resolution to your desktop.", 12, muted, glyph.TypefaceItalic))
		return cardSurface(append(views, cardButton(314, 228, pill("close-help", "Got it", 104, 30, 12, true, dismissCard)))...)
	})
}

// showLicenses exposes binary redistribution terms without adding to the help card
func showLicenses(w *gui.Window) {
	showCard(w, "licenses-dialog", "close-licenses", 264, func(w *gui.Window) gui.View {
		return cardSurface(
			cardLine(18, 17, 400, "Licenses", 15, text, glyph.TypefaceBold),
			place(17, 46, 400, 172, gui.Column(gui.ContainerCfg{
				ID: "license-scroll", Sizing: gui.FillFill, Scrollable: true, SizeBorder: gui.NoBorder, Padding: gui.NoPadding,
				Content: []gui.View{gui.Text(gui.TextCfg{
					Text: licenseText + "\n\n" + thirdPartyText, Mode: gui.TextModeWrap, Sizing: gui.FillFit,
					TextStyle: font(11, muted, glyph.TypefaceRegular),
				})},
			})),
			cardButton(314, 228, pill("close-licenses", "Got it", 104, 30, 12, true, dismissCard)),
		)
	})
}
