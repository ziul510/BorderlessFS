package main

import (
	"github.com/go-gui-org/go-glyph"
	"github.com/go-gui-org/go-gui/gui"
)

const (
	windowWidth       = 480
	windowHeight      = 284
	trackWidth        = 444
	trackHeight       = 64
	thumbWidth        = (trackWidth - 8) / 3.0
	cellWidth         = trackWidth / 3.0
	statusHint        = "Takes effect the next time the simulator starts"
	unknownModeStatus = "Display mode is unknown. Choose a mode to set it."
)

var (
	background = gui.RGB(49, 54, 59)
	trackFill  = gui.RGB(35, 38, 41)
	hairline   = gui.RGB(59, 65, 72)
	accent     = gui.RGB(61, 174, 233)
	text       = gui.RGB(239, 240, 241)
	muted      = gui.RGB(167, 172, 178)
	warning    = gui.RGB(253, 188, 75)
	failure    = gui.RGB(218, 68, 83)
	darkText   = gui.RGB(27, 31, 35)
	hover      = gui.RGBA(255, 255, 255, 18)
)

// mainView draws the fixed compact window and paints the shade below modal cards
func mainView(w *gui.Window) gui.View {
	a := gui.State[application](w)
	m := motionFor(w)
	status, statusColor := statusHint, muted
	if visible := a.statusLabel.visible; visible.text != "" {
		status = visible.text
		switch {
		case visible.failed:
			statusColor = failure
		case status == unknownModeStatus:
			statusColor = warning
		}
	}
	s := font(11, statusColor, glyph.TypefaceRegular)
	s.Align = gui.TextAlignCenter
	views := []gui.View{
		place(18, 20, 220, 23, label("BorderlessFS", 18, text, glyph.TypefaceBold)),
		place(446, 17, 16, 16, gui.Button(buttonConfig("information", "i", "Display mode information", 16, 16, 8, 11,
			gui.ColorTransparent, muted, muted, glyph.TypefaceBoldItalic, showHelp))),
		place(18, 54, trackWidth, trackHeight, modeControl(w, a, m)),
		place(18, 135, trackWidth, 15, gui.Text(gui.TextCfg{
			Text: middleElide(w, status, trackWidth, s), Sizing: gui.FillFit,
			A11YCfg: gui.A11YCfg{A11YLabel: status}, TextStyle: s,
		})),
		place(155, 166, 170, 38, startButton(a)),
		place(18, 224, 128, 16, gui.Row(gui.ContainerCfg{
			Sizing: gui.FillFill, Spacing: gui.SpacingPx(3), VAlign: gui.VAlignMiddle,
			Padding: gui.NoPadding, SizeBorder: gui.NoBorder,
			Content: []gui.View{
				label("Made with", 11, muted, glyph.TypefaceRegular),
				label("♥", 11, gui.RGB(224, 82, 96), glyph.TypefaceRegular),
				label("by ziul510", 11, muted, glyph.TypefaceRegular),
			},
		})),
		place(0, 252, windowWidth, 32, configBar(w, a)),
		rectangle(0, 252, windowWidth, 1, 0, hairline, gui.ColorTransparent),
	}
	if m.shade > 0 {
		views = append(views, rectangle(0, 0, windowWidth, windowHeight, 0,
			gui.RGBA(0, 0, 0, 128).WithOpacity(m.shade), gui.ColorTransparent))
	}
	return gui.Canvas(gui.ContainerCfg{
		Sizing: gui.FillFill, Color: background, Padding: gui.NoPadding, SizeBorder: gui.NoBorder, Content: views,
	})
}

// place sets a child's canvas slot without adding padding or drawing a border
func place(x, y, width, height float32, child gui.View) gui.View {
	return gui.Column(gui.ContainerCfg{
		X: x, Y: y, Width: width, Height: height, Sizing: gui.FixedFixed,
		Padding: gui.NoPadding, SizeBorder: gui.NoBorder, Content: []gui.View{child},
	})
}

// rectangle positions a painted shape separately from its interactive area
func rectangle(x, y, width, height, radius float32, fill, edge gui.Color) gui.View {
	border := gui.NoBorder
	if edge != gui.ColorTransparent {
		border = gui.BorderPx(1)
	}
	return gui.Canvas(gui.ContainerCfg{
		X: x, Y: y, Width: width, Height: height, Sizing: gui.FixedFixed,
		Padding: gui.NoPadding, SizeBorder: border, Radius: gui.RadiusPx(radius), Color: fill, ColorBorder: edge,
	})
}

// font shares the Windows font metrics across the canvas and editable controls
func font(size float32, color gui.Color, face glyph.Typeface) gui.TextStyle {
	return gui.TextStyle{Family: "Segoe UI", Size: size, Color: color, Typeface: face}
}

// label uses the supplied logical pixel size without implicit scaling
func label(value string, size float32, color gui.Color, face glyph.Typeface) gui.View {
	return gui.Label(value, font(size, color, face))
}

// middleElide uses the renderer's measured width and keeps the path's filename
func middleElide(w *gui.Window, value string, width float32, style gui.TextStyle) string {
	measure := w.TextMeasurer()
	if measure == nil || measure.TextWidth(value, style) <= width {
		return value
	}
	runes := []rune(value)
	low, high := 0, len(runes)
	for low < high {
		length := (low + high + 1) / 2
		left := (length + 1) / 2
		candidate := string(runes[:left]) + "…" + string(runes[len(runes)-(length-left):])
		if measure.TextWidth(candidate, style) <= width {
			low = length
		} else {
			high = length - 1
		}
	}
	left := (low + 1) / 2
	return string(runes[:left]) + "…" + string(runes[len(runes)-(low-left):])
}

// modeControl gives every segment its full track height and matches the inset paint
func modeControl(w *gui.Window, a *application, m *windowMotion) gui.View {
	opacity := float32(1)
	if !a.canEdit {
		opacity = .45
	}
	views := []gui.View{rectangle(0, 0, trackWidth, trackHeight, 9, trackFill, hairline)}
	if a.current != unknown {
		views = append(views, rectangle(m.thumb, 4, thumbWidth, 56, 7, accent, gui.ColorTransparent))
	}
	for _, candidate := range []mode{fullscreen, windowed, borderless} {
		name := modeNames[candidate]
		id := "mode-" + name
		x := thumbX(candidate)
		if a.canEdit && a.current != candidate && w.IsHovered(gui.ScopeID("mode-selector", id)) {
			views = append(views, rectangle(x, 4, thumbWidth, 56, 7, hover, gui.ColorTransparent))
		}
		views = append(views, gui.Column(gui.ContainerCfg{
			X: x, Y: 7, Sizing: gui.FixedFixed, Width: thumbWidth, Height: 56,
			Padding: gui.NoPadding, SizeBorder: gui.NoBorder, HAlign: gui.HAlignCenter, VAlign: gui.VAlignMiddle,
			Content: []gui.View{label(name, 16, blend(text, darkText, m.labels[candidate]), glyph.TypefaceBold)},
		}))
		hit := gui.ButtonCfg{
			ID: id, A11YCfg: gui.A11YCfg{A11YLabel: name}, Sizing: gui.FixedFixed, Width: cellWidth, Height: trackHeight,
			Padding: gui.NoPadding, SizeBorder: gui.NoBorder, Colors: gui.Flat(gui.ColorTransparent), Disabled: !a.canEdit,
			OnClick: func(ctx gui.EventCtx) { selectMode(ctx.Window, candidate) },
		}
		if candidate == a.current {
			hit.A11YState = gui.AccessStateSelected
		}
		views = append(views, place(float32(candidate-fullscreen)*cellWidth, 0, cellWidth, trackHeight, gui.Button(hit)))
	}
	return gui.Canvas(gui.ContainerCfg{
		ID: "mode-selector", Sizing: gui.FillFill, Padding: gui.NoPadding, SizeBorder: gui.NoBorder,
		Opacity: gui.Some(opacity), Focusable: a.canEdit, Content: views,
		OnKeyDown: func(ctx gui.EventCtx) {
			var step mode
			switch ctx.Event.KeyCode {
			case gui.KeyLeft:
				step = -1
			case gui.KeyRight:
				step = 1
			default:
				return
			}
			// Arrow keys at either edge do not reselect the current mode
			if next := min(borderless, max(fullscreen, a.current+step)); next != a.current {
				selectMode(ctx.Window, next)
			}
			ctx.Consume()
		},
	})
}

// startButton exposes the main action and leaves manual selection available by right click
func startButton(a *application) gui.View {
	primary := a.target != (launchTarget{})
	cfg := pill("start-sim", "Start Sim", 170, 38, 14, primary, startSimulator)
	detail := "Choose the MSFS 2024 executable."
	if a.target.exe != "" {
		detail = a.target.exe + ". Right-click to choose another executable."
	} else if a.target.route != anyEdition {
		detail = "Launch through " + editionNames[a.target.route] + ". Right-click to select an executable."
	}
	cfg.A11YCfg.A11YDescription = detail
	return gui.Canvas(gui.ContainerCfg{
		Sizing: gui.FillFill, Padding: gui.NoPadding, SizeBorder: gui.NoBorder, Content: []gui.View{animatedPill(cfg)},
		OnAnyClick: func(ctx gui.EventCtx) {
			if ctx.Event.MouseButton == gui.MouseRight && !gui.State[application](ctx.Window).busy {
				showEXEPrompt(ctx.Window)
				ctx.Consume()
			}
		},
	})
}

// configBar keeps the entire path clickable, including when its label is elided
func configBar(w *gui.Window, a *application) gui.View {
	path, color := a.config, muted
	if path == "" {
		path, color = "UserCfg.opt not found - click here to browse", warning
	}
	cfg := buttonConfig("configuration", middleElide(w, path, 456, font(11, color, glyph.TypefaceRegular)), path, windowWidth, 32, 0, 11,
		trackFill, gui.ColorTransparent, color, glyph.TypefaceRegular, func(w *gui.Window) {
			a := gui.State[application](w)
			if a.busy {
				return
			}
			if a.config == "" {
				showMissingConfig(w)
			} else {
				chooseConfig(w)
			}
		})
	cfg.Padding, cfg.HAlign = gui.NewPadding(0, 12, 0, 12), gui.Some(gui.HAlignStart)
	cfg.Colors.Hover, cfg.Colors.Click = blend(trackFill, gui.White, .04), blend(trackFill, gui.White, .04)
	return gui.Button(cfg)
}

// buttonConfig holds the geometry and accessibility label for a custom button face
func buttonConfig(id, title, accessible string, width, height, radius, size float32, fill, edge, fg gui.Color,
	face glyph.Typeface, click func(*gui.Window)) gui.ButtonCfg {
	border := gui.NoBorder
	if edge != gui.ColorTransparent {
		border = gui.BorderPx(1)
	}
	return gui.ButtonCfg{
		ID: id, A11YCfg: gui.A11YCfg{A11YLabel: accessible}, Sizing: gui.FixedFixed, Width: width, Height: height,
		HAlign: gui.Some(gui.HAlignCenter), VAlign: gui.Some(gui.VAlignMiddle),
		Radius: gui.RadiusPx(radius), SizeBorder: border, Padding: gui.NoPadding,
		Colors:  gui.ColorSet{Base: fill, Border: edge, Hover: hover, Click: hover},
		Content: []gui.View{label(title, size, fg, face)}, OnClick: func(ctx gui.EventCtx) { click(ctx.Window) },
	}
}

// pill uses the blue fill for the card's primary action
func pill(id, title string, width, height, size float32, primary bool, click func(*gui.Window)) gui.ButtonCfg {
	fill, edge, fg, face := trackFill, hairline, muted, glyph.TypefaceRegular
	if primary {
		fill, edge, fg, face = accent, gui.ColorTransparent, darkText, glyph.TypefaceBold
	}
	cfg := buttonConfig(id, title, title, width, height, 6, size, fill, edge, fg, face, click)
	cfg.Colors.Hover, cfg.Colors.Click = blend(fill, gui.White, .07), blend(fill, gui.White, .07)
	return cfg
}
