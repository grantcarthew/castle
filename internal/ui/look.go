package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Colours of castle's own. The rest are the theme's, which follow the desktop's
// accent and its light or dark setting.
var (
	backdrop  = s.LightDark(s.Hex("#f1f0f5"), s.Hex("#17161b"))
	cardColor = s.LightDark(s.Hex("#ffffff"), s.Hex("#232228"))
	tileOff   = s.LightDark(s.Hex("#eceaf1"), s.Hex("#34323b"))
	track     = s.LightDark(s.Hex("#e4e2ea"), s.Hex("#3d3b45"))
	airColor  = s.Hex("#1f9bb8")
	lampInk   = s.Hex("#3b2a14")
	knobEdge  = s.RGBA(0, 0, 0, 0.22)

	amber   = s.Hex("#ffa64d")
	neutral = s.Hex("#ffe2b0")
	daylit  = s.Hex("#a3c9ff")
)

// neutralKelvin is the warmth shown as neutral.
const neutralKelvin = 5000

// kelvinColor is how a light of that warmth is shown: stronger than it looks to
// the eye, so that the ends are easy to tell apart.
func kelvinColor(kelvin int) s.Color {
	if kelvin <= neutralKelvin {
		return amber.Mix(neutral, float32(kelvin-minKelvin)/(neutralKelvin-minKelvin))
	}
	return neutral.Mix(daylit, float32(kelvin-neutralKelvin)/(maxKelvin-neutralKelvin))
}

var card = s.Of(
	s.Width(s.Fill), s.MaxWidth(600), s.Padding(20), s.Gap(12), s.Radius(16),
	s.Background(cardColor), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	s.Shadow(
		s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)},
		s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.06)},
	),
)

var (
	lampIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#000" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 17.500C9 15.500 8.200 14.600 7.300 13.500A6.500 6.500 0 1 1 16.700 13.500C15.800 14.600 15 15.500 15 17.500Z"/><path d="M10 21.500h4"/></svg>`))
	fanIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="#000"><path transform="rotate(0 12 12)" d="M12 11C7.400 9.600 6.400 1.600 12 1.300C17.400 1.100 17.600 7 13.600 11Z"/><path transform="rotate(120 12 12)" d="M12 11C7.400 9.600 6.400 1.600 12 1.300C17.400 1.100 17.600 7 13.600 11Z"/><path transform="rotate(240 12 12)" d="M12 11C7.400 9.600 6.400 1.600 12 1.300C17.400 1.100 17.600 7 13.600 11Z"/><circle cx="12" cy="12" r="2"/></svg>`))
)

// tile is the picture of a device, lit while the device is on.
type tile struct {
	icon *ui.SVG
	// ink is the colour of the icon while lit.
	ink s.Color
	// lit gives the colour of the tile and how strongly it glows, from 0 to 1.
	// on is false for a device that is off or whose state is not known.
	lit func() (color s.Color, glow float32, on bool)
}

var tileFade = &ui.Transition{
	Animation: ui.Animation{Duration: 180 * time.Millisecond},
	Colors:    true,
}

func (t tile) show(size float32) {
	ui.Box().Style(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size*0.28),
		s.Align(s.Center), s.Justify(s.Center), ui.Animate(tileFade),
		s.Background(func() s.Color {
			if c, _, on := t.lit(); on {
				return c
			}
			return tileOff
		}),
		s.Shadow(func() []s.BoxShadow {
			c, glow, on := t.lit()
			if !on || glow == 0 {
				return nil
			}
			return []s.BoxShadow{{Blur: 8 + 16*glow, Spread: 3 * glow, Color: c.Alpha(0.35 + 0.45*glow)}}
		}),
	).Children(func() {
		ui.Icon(t.icon).Style(s.Width(size*0.55), s.Height(size*0.55), s.TextColor(func() s.Color {
			if _, _, on := t.lit(); on {
				return t.ink
			}
			return s.Palette.TextMuted
		}))
	})
}

// health is how well a device answers, shown as a dot beside its status.
type health int

const (
	healthWaiting health = iota
	healthGood
	healthBad
)

func healthDot(h func() health) {
	ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), s.Radius(4), s.Background(func() s.Color {
		switch h() {
		case healthGood:
			return s.Palette.Success
		case healthBad:
			return s.Palette.Danger
		default:
			return s.Palette.Warning
		}
	}))
}

// The sizes of a slider's parts.
const (
	knobSize    = 20
	trackHeight = 8
)

var sliderLook = s.Of(
	// Half the knob goes past the ends of the values.
	wide, s.Height(28), s.Padding(0, knobSize/2), s.Radius(8), s.Cursor(s.CursorPointer),
	s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
)

// drawSlider paints a slider whose knob is at the fraction at of its track.
// paint paints the track's box, given the x of the knob.
func drawSlider(p *ui.Painter, r ui.Rect, at float32, knob s.Color, paint func(bar ui.Rect, x float32)) {
	middle := r.Y + r.H/2
	bar := ui.Rect{X: r.X, Y: middle - trackHeight/2, W: r.W, H: trackHeight}
	x := r.X + knobSize/2 + (r.W-knobSize)*at
	paint(bar, x)

	k := ui.Rect{X: x - knobSize/2, Y: middle - knobSize/2, W: knobSize, H: knobSize}
	p.Shadow(k, knobSize/2, 0, 1, 4, 0, s.RGBA(0, 0, 0, 0.25))
	p.Fill(k, s.RGB(255, 255, 255), knobSize/2)
	p.Border(k, knobEdge, 1, knobSize/2)
	const inset = 5
	p.Fill(ui.Rect{X: k.X + inset, Y: k.Y + inset, W: k.W - 2*inset, H: k.H - 2*inset}, knob, knobSize/2-inset)
}
