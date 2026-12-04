package main

import (
	"time"

	"github.com/go-gui-org/go-gui/gui"
)

const (
	thumbDuration = 180 * time.Millisecond
	labelDuration = 140 * time.Millisecond
	pressDuration = 80 * time.Millisecond
	shadeDuration = 150 * time.Millisecond
)

type pressState struct {
	pressed bool
	scale   float32
}

type windowMotion struct {
	thumb  float32
	labels [4]float32
	shade  float32
	pills  map[string]*pressState
}

// motionFor keeps animation state on the UI thread, outside worker results
func motionFor(w *gui.Window) *windowMotion {
	a := gui.State[application](w)
	if a.motion == nil {
		a.motion = &windowMotion{thumb: thumbX(a.current), pills: make(map[string]*pressState)}
		a.motion.labels[a.current] = 1
	}
	return a.motion
}

// thumbX aligns the thumb with the inset cells inside the track
func thumbX(current mode) float32 {
	return 4 + float32(max(0, current-fullscreen))*thumbWidth
}

// animate moves one paint value from its current position, including after interruption
func animate(w *gui.Window, id string, from, to float32, duration time.Duration, easing gui.EasingFn, set func(float32)) {
	w.AnimationRemove(id)
	if from == to {
		return
	}
	tween := gui.NewTweenAnimation(id, from, to, func(value float32, _ *gui.Window) { set(value) })
	tween.Duration, tween.Easing = duration, easing
	w.AnimationAdd(tween)
}

// animateSelection slides the thumb and runs the shorter label transitions separately
func animateSelection(w *gui.Window, previous, next mode) {
	m := motionFor(w)
	if previous == unknown || next == unknown {
		w.AnimationRemove("mode-thumb")
		m.thumb = thumbX(next)
	} else {
		animate(w, "mode-thumb", m.thumb, thumbX(next), thumbDuration, gui.EaseOutCubic, func(value float32) { m.thumb = value })
	}
	for _, option := range []mode{fullscreen, windowed, borderless} {
		var target float32
		if option == next {
			target = 1
		}
		animate(w, "label-"+modeNames[option], m.labels[option], target, labelDuration, gui.EaseLinear, func(value float32) {
			m.labels[option] = value
		})
	}
}

// shadeWindow fades the backdrop independently of the card
func shadeWindow(w *gui.Window, target float32) {
	m := motionFor(w)
	animate(w, "modal-shade", m.shade, target, shadeDuration, gui.EaseLinear, func(value float32) { m.shade = value })
}

// animatedPill scales the button around its center and keeps its layout slot fixed
func animatedPill(cfg gui.ButtonCfg) gui.View {
	return gui.ViewFunc(func(w *gui.Window) gui.View {
		id := w.EffID(cfg.ID)
		m := motionFor(w)
		state := m.pills[id]
		if state == nil {
			state = &pressState{scale: 1}
			m.pills[id] = state
		}
		pressed := !cfg.Disabled && w.IsPressed(id)
		if pressed != state.pressed {
			state.pressed = pressed
			target := float32(1)
			if pressed {
				target = .97
			}
			w.QueueCommand(func(w *gui.Window) {
				animate(w, "pill-"+id, state.scale, target, pressDuration, gui.EaseLinear, func(value float32) { state.scale = value })
			})
		}
		return gui.Canvas(gui.ContainerCfg{
			Sizing: gui.FixedFixed, Width: cfg.Width, Height: cfg.Height, Padding: gui.NoPadding, SizeBorder: gui.NoBorder,
			Transform: gui.Scale(state.scale), Content: []gui.View{gui.Button(cfg)},
		})
	})
}

// blend interpolates label colors without changing their geometry or weight
func blend(a, b gui.Color, factor float32) gui.Color {
	mix := func(from, to uint8) uint8 { return uint8(float32(from) + (float32(to)-float32(from))*factor + .5) }
	return gui.RGBA(mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), mix(a.A, b.A))
}
