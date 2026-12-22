package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
)

// LuminousTheme holds all color tokens for a Luminous Color Field state.
type LuminousTheme struct {
	BgTop    s.Color
	BgMid    s.Color
	BgBottom s.Color

	OrbSky     s.Color // top-right sky blue
	OrbSkyMid  s.Color
	OrbMint    s.Color // bottom-left mint
	OrbMintMid s.Color
	OrbGold    s.Color // progress-driven warm hero orb
	OrbGoldMid s.Color

	TextPrimary   s.Color
	TextSecondary s.Color
	Chrome        s.Color // window icons & dock labels
	RingTrack     s.Color
	RingArc       s.Color
	Divider       s.Color
	Accent        s.Color // active highlight (gold / teal / peach)
}

var (
	// 专注态 · 清昼晴空 (Default)
	themeFocus = LuminousTheme{
		BgTop:         s.Hex("#EDF7FD"),
		BgMid:         s.Hex("#F8FCFF"),
		BgBottom:      s.Hex("#FFFDF7"),
		OrbSky:        s.RGBA(0x76, 0xCE, 0xFA, 0.72),
		OrbSkyMid:     s.RGBA(0xAE, 0xE4, 0xFE, 0.34),
		OrbMint:       s.RGBA(0x7C, 0xE8, 0xD8, 0.54),
		OrbMintMid:    s.RGBA(0xB6, 0xF5, 0xEC, 0.22),
		OrbGold:       s.RGBA(0xFF, 0xC7, 0x54, 0.84),
		OrbGoldMid:    s.RGBA(0xFF, 0xE0, 0x8A, 0.44),
		TextPrimary:   s.Hex("#12303B"),
		TextSecondary: s.RGBA(18, 48, 59, 0.52),
		Chrome:        s.Hex("#183844"),
		RingTrack:     s.RGBA(24, 56, 68, 0.08),
		RingArc:       s.Hex("#E59C32"),
		Divider:       s.RGBA(24, 56, 68, 0.08),
		Accent:        s.Hex("#E59C32"),
	}

	// 短休态 · 微风清岚 (Cooling & Refreshing)
	themeShortBreak = LuminousTheme{
		BgTop:         s.Hex("#ECF9F6"),
		BgMid:         s.Hex("#F7FCFB"),
		BgBottom:      s.Hex("#F5FAFF"),
		OrbSky:        s.RGBA(0x6E, 0xD0, 0xFA, 0.68),
		OrbSkyMid:     s.RGBA(0xAD, 0xE4, 0xFE, 0.30),
		OrbMint:       s.RGBA(0x6C, 0xE3, 0xB5, 0.60),
		OrbMintMid:    s.RGBA(0xB2, 0xF2, 0xD8, 0.24),
		OrbGold:       s.RGBA(0xFF, 0xE4, 0x9E, 0.62),
		OrbGoldMid:    s.RGBA(0xFF, 0xF0, 0xC4, 0.30),
		TextPrimary:   s.Hex("#12303B"),
		TextSecondary: s.RGBA(18, 48, 59, 0.52),
		Chrome:        s.Hex("#183844"),
		RingTrack:     s.RGBA(24, 56, 68, 0.08),
		RingArc:       s.Hex("#2AA889"),
		Divider:       s.RGBA(24, 56, 68, 0.08),
		Accent:        s.Hex("#2AA889"),
	}

	// 长休态 · 暖阳蜜桃 (Warm & Restorative)
	themeLongBreak = LuminousTheme{
		BgTop:         s.Hex("#FFF5EC"),
		BgMid:         s.Hex("#FFFBF7"),
		BgBottom:      s.Hex("#F7FBFF"),
		OrbSky:        s.RGBA(0xA6, 0xE0, 0xFC, 0.58),
		OrbSkyMid:     s.RGBA(0xCC, 0xED, 0xFE, 0.24),
		OrbMint:       s.RGBA(0xFF, 0xB4, 0x85, 0.62),
		OrbMintMid:    s.RGBA(0xFF, 0xD3, 0xB5, 0.28),
		OrbGold:       s.RGBA(0xFF, 0xE0, 0x8C, 0.72),
		OrbGoldMid:    s.RGBA(0xFF, 0xED, 0xBD, 0.34),
		TextPrimary:   s.Hex("#38261E"),
		TextSecondary: s.RGBA(56, 38, 30, 0.52),
		Chrome:        s.Hex("#38261E"),
		RingTrack:     s.RGBA(56, 38, 30, 0.08),
		RingArc:       s.Hex("#E8834F"),
		Divider:       s.RGBA(56, 38, 30, 0.08),
		Accent:        s.Hex("#E8834F"),
	}
)

// dampedFloat provides dt-clamped exponential smoothing toward a target value.
type dampedFloat struct {
	val    float32
	lastAt time.Time
}

func (d *dampedFloat) Step(now time.Time, target, rate, epsilon float32) (val float32, settled bool) {
	dt := float32(0.016)
	if !d.lastAt.IsZero() {
		delta := float32(now.Sub(d.lastAt).Seconds())
		if delta > 0 && delta < 0.1 {
			dt = delta
		}
	}
	d.lastAt = now
	alpha := float32(1.0 - math.Exp(float64(-rate*dt)))
	d.val += (target - d.val) * alpha
	if math.Abs(float64(target-d.val)) < float64(epsilon) {
		d.val = target
		return d.val, true
	}
	return d.val, false
}

func lerpFloat(a, b, t float32) float32 {
	return a + (b-a)*t
}

func lerpU8(a, b uint8, t float32) uint8 {
	return uint8(float32(a) + (float32(b)-float32(a))*t + 0.5)
}

func lerpColor(a, b s.Color, t float32) s.Color {
	return s.RGBA(
		lerpU8(a.R, b.R, t),
		lerpU8(a.G, b.G, t),
		lerpU8(a.B, b.B, t),
		lerpFloat(float32(a.A)/255, float32(b.A)/255, t),
	)
}

func scaleAlpha(c s.Color, factor float32) s.Color {
	if factor < 0 {
		factor = 0
	} else if factor > 1 {
		factor = 1
	}
	return s.RGBA(c.R, c.G, c.B, (float32(c.A)/255)*factor)
}

func lerpTheme(a, b LuminousTheme, t float32) LuminousTheme {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return LuminousTheme{
		BgTop:         lerpColor(a.BgTop, b.BgTop, t),
		BgMid:         lerpColor(a.BgMid, b.BgMid, t),
		BgBottom:      lerpColor(a.BgBottom, b.BgBottom, t),
		OrbSky:        lerpColor(a.OrbSky, b.OrbSky, t),
		OrbSkyMid:     lerpColor(a.OrbSkyMid, b.OrbSkyMid, t),
		OrbMint:       lerpColor(a.OrbMint, b.OrbMint, t),
		OrbMintMid:    lerpColor(a.OrbMintMid, b.OrbMintMid, t),
		OrbGold:       lerpColor(a.OrbGold, b.OrbGold, t),
		OrbGoldMid:    lerpColor(a.OrbGoldMid, b.OrbGoldMid, t),
		TextPrimary:   lerpColor(a.TextPrimary, b.TextPrimary, t),
		TextSecondary: lerpColor(a.TextSecondary, b.TextSecondary, t),
		Chrome:        lerpColor(a.Chrome, b.Chrome, t),
		RingTrack:     lerpColor(a.RingTrack, b.RingTrack, t),
		RingArc:       lerpColor(a.RingArc, b.RingArc, t),
		Divider:       lerpColor(a.Divider, b.Divider, t),
		Accent:        lerpColor(a.Accent, b.Accent, t),
	}
}

func easeOutCubic(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	inv := 1 - t
	return 1 - inv*inv*inv
}

func sinWave(nowSec, period, phase float64) float32 {
	return float32(math.Sin(nowSec*2*math.Pi/period + phase))
}

// themeAnimator smoothly interpolates between LuminousThemes over ~0.9s (Cubic Ease-Out).
type themeAnimator struct {
	from    LuminousTheme
	to      LuminousTheme
	current LuminousTheme
	startAt time.Time
	dur     time.Duration
}

func newThemeAnimator(initial LuminousTheme) *themeAnimator {
	return &themeAnimator{
		from:    initial,
		to:      initial,
		current: initial,
		dur:     900 * time.Millisecond,
	}
}

func (ta *themeAnimator) SetTarget(target LuminousTheme, now time.Time) {
	if target == ta.to {
		return
	}
	ta.from = ta.Step(now)
	ta.to = target
	ta.startAt = now
}

func (ta *themeAnimator) Step(now time.Time) LuminousTheme {
	if ta.from == ta.to || ta.startAt.IsZero() {
		ta.current = ta.to
		return ta.current
	}
	raw := float32(now.Sub(ta.startAt)) / float32(ta.dur)
	t := easeOutCubic(raw)
	ta.current = lerpTheme(ta.from, ta.to, t)
	if raw >= 1 {
		ta.from = ta.to
	}
	return ta.current
}

func (ta *themeAnimator) IsAnimating(now time.Time) bool {
	if ta.from == ta.to || ta.startAt.IsZero() {
		return false
	}
	return now.Sub(ta.startAt) < ta.dur
}
