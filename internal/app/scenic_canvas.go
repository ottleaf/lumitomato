package app

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tomato-clock-go/internal/clock"
)

// fieldState is the unified per-frame interpolated snapshot passed to pure Draw* layers.
type fieldState struct {
	nowSec     float64
	prog       float32
	pauseFade  float32 // 0 = active/idle, 1 = paused
	breathAmp  float32 // 1 = breathing, 0 = paused still
	isClock    bool
	timeText   string
	rippleAge  float32 // < 0 means inactive
	theme      LuminousTheme
	ringCX     float32
	ringCY     float32
	ringRadius float32
}

func (a *App) buildFieldState(p *ui.Painter, r ui.Rect) (fieldState, bool) {
	now := p.Now()
	nowSec := float64(now.UnixNano()) / 1e9
	theme := a.themeAnim.Step(now)
	snap := a.snap.Get()

	targetProg := float32(snap.Progress)
	if targetProg < 0 {
		targetProg = 0
	} else if targetProg > 1 {
		targetProg = 1
	}

	a.mu.Lock()
	dt := float32(0.016)
	if !a.lastFrame.IsZero() {
		d := float32(now.Sub(a.lastFrame).Seconds())
		if d > 0 && d < 0.12 {
			dt = d
		}
	}
	a.lastFrame = now

	alphaProg := float32(1.0 - math.Exp(float64(-4.8*dt)))
	diff := targetProg - a.smoothProg
	if diff < -0.25 || diff > 0.25 {
		alphaProg = float32(1.0 - math.Exp(float64(-10.0*dt)))
	}
	a.smoothProg += diff * alphaProg
	progSettled := math.Abs(float64(diff)) < 0.0005
	if progSettled {
		a.smoothProg = targetProg
	}
	prog := a.smoothProg

	pauseTarget := float32(0)
	breathTarget := float32(0)
	if snap.Status == clock.StatusWork {
		breathTarget = 1.0
	} else if snap.Status == clock.StatusPause {
		pauseTarget = 1.0
	}
	alphaState := float32(1.0 - math.Exp(float64(-5.2*dt)))
	a.pauseFade += (pauseTarget - a.pauseFade) * alphaState
	a.breathAmp += (breathTarget - a.breathAmp) * alphaState
	stateSettled := math.Abs(float64(pauseTarget-a.pauseFade)) < 0.002 &&
		math.Abs(float64(breathTarget-a.breathAmp)) < 0.002
	if stateSettled {
		a.pauseFade = pauseTarget
		a.breathAmp = breathTarget
	}
	pauseFade := a.pauseFade
	breathAmp := a.breathAmp

	rippleAge := float32(-1)
	rippleActive := false
	if !a.rippleAt.IsZero() {
		e := float32(now.Sub(a.rippleAt).Seconds())
		if e < 1.1 {
			rippleAge = e
			rippleActive = true
		}
	}
	a.mu.Unlock()

	isClock := a.page.Peek() == pageClock
	needFrame := a.visible.Load() && (a.themeAnim.IsAnimating(now) || !progSettled || !stateSettled || rippleActive)
	if a.visible.Load() && snap.Status == clock.StatusWork && isClock {
		needFrame = true
	}

	ringR := r.W * 0.385
	if ringR > r.H*0.32 {
		ringR = r.H * 0.32
	}

	return fieldState{
		nowSec:     nowSec,
		prog:       prog,
		pauseFade:  pauseFade,
		breathAmp:  breathAmp,
		isClock:    isClock,
		timeText:   snap.TimeText(),
		rippleAge:  rippleAge,
		theme:      theme,
		ringCX:     r.X + r.W*0.50,
		ringCY:     r.Y + r.H*0.48,
		ringRadius: ringR,
	}, needFrame
}

// renderLuminousCanvas executes the 5-layer Luminous Color Field Painter's Algorithm.
func (a *App) renderLuminousCanvas(p *ui.Painter, r ui.Rect) {
	st, needFrame := a.buildFieldState(p, r)
	if needFrame {
		p.AnimationFrame()
	}

	DrawCanvasBackground(p, r, st)
	DrawColorFieldOrbs(p, r, st)
	if st.isClock {
		DrawProgressRing(p, r, st)
		a.drawCenterTimer(p, r, st)
	} else {
		// Soft translucent veil for crisp readability across all settings tabs
		p.Fill(r, s.RGBA(250, 253, 255, 0.35), 0)
	}
}

// DrawCanvasBackground renders Layer 1: airy 3-stop vertical gradient backdrop.
func DrawCanvasBackground(p *ui.Painter, r ui.Rect, st fieldState) {
	p.FillGradient(r, ui.LinearGradient{
		Angle: 180,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: st.theme.BgTop, At: 0.00},
			{Color: st.theme.BgMid, At: 0.55},
			{Color: st.theme.BgBottom, At: 1.00},
		},
	}, 0)
}

// DrawColorFieldOrbs renders Layer 2: three softly feathered radial luminous orbs.
func DrawColorFieldOrbs(p *ui.Painter, r ui.Rect, st fieldState) {
	w, h := r.W, r.H
	orbDim := 1.0 - st.pauseFade*0.20

	drawOrb := func(cx, cy, radius float32, c0, c1 s.Color) {
		box := ui.Rect{X: cx - radius, Y: cy - radius, W: radius * 2, H: radius * 2}
		p.FillRadialGradient(box, ui.RadialGradient{
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: scaleAlpha(c0, orbDim), At: 0.00},
				{Color: scaleAlpha(c1, orbDim), At: 0.52},
				{Color: s.RGBA(c1.R, c1.G, c1.B, 0.0), At: 1.00},
			},
			Radius: radius,
		}, radius)
	}

	// Orb 1: Sky Blue (top-right, 13s breath)
	skyBreath := 1.0 + 0.03*(1+sinWave(st.nowSec, 13.0, 0.0))*st.breathAmp
	drawOrb(r.X+w*0.66, r.Y+h*0.23, w*0.52*skyBreath, st.theme.OrbSky, st.theme.OrbSkyMid)

	// Orb 2: Pure Aqua-Mint (bottom-left, 9s breath)
	mintBreath := 1.0 + 0.03*(1+sinWave(st.nowSec, 9.0, 1.7))*st.breathAmp
	drawOrb(r.X+w*0.18, r.Y+h*0.81, w*0.46*mintBreath, st.theme.OrbMint, st.theme.OrbMintMid)

	// Orb 3: Progress-driven Warm Gold Hero Orb
	pVal := st.prog
	if !st.isClock {
		pVal = 0.45
	}
	gx := r.X + w*(0.34+pVal*0.31)
	gy := r.Y + h*(0.76-pVal*0.39)
	gScale := 0.88 + pVal*0.24
	drawOrb(gx, gy, w*0.49*gScale, st.theme.OrbGold, st.theme.OrbGoldMid)

	// Subtle completion / toggle light ripple around the center ring
	if st.rippleAge >= 0 && st.isClock {
		rt := easeOutCubic(st.rippleAge / 1.1)
		var rip ui.Path
		rip.Circle(st.ringCX, st.ringCY, st.ringRadius+rt*44)
		p.StrokePath(&rip, 1.6*(1-rt*0.7), scaleAlpha(st.theme.RingArc, (1-rt)*0.34))
	}
}

// DrawProgressRing renders Layer 3: ultra-fine hairline circle track, round-cap progress arc
// starting at 12 o'clock (-90°), and a luminous star dot at the leading tip.
func DrawProgressRing(p *ui.Painter, _ ui.Rect, st fieldState) {
	cx, cy, rad := st.ringCX, st.ringCY, st.ringRadius

	var track ui.Path
	track.Circle(cx, cy, rad)
	p.StrokePath(&track, 1.0, st.theme.RingTrack)

	if st.prog > 0.002 {
		p.Transform(ui.Rotation(-90).Around(cx, cy), func() {
			var arc ui.Path
			arc.Circle(cx, cy, rad).Trim(0, st.prog).Cap(ui.RoundCap)
			p.StrokePath(&arc, 1.8, st.theme.RingArc)
		})
	}

	ang := -math.Pi/2 + float64(st.prog)*2*math.Pi
	dx := cx + rad*float32(math.Cos(ang))
	dy := cy + rad*float32(math.Sin(ang))

	var dot ui.Path
	dot.Circle(dx, dy, 4.0)
	p.FillPath(&dot, st.theme.RingArc)
}

// drawCenterTimer renders Layer 4: oversized fixed-slot D-DIN countdown digits
// with per-(timeText, fontSize) cached text layouts.
// D-DIN font is strictly preserved here regardless of user UI font selection.
func (a *App) drawCenterTimer(p *ui.Painter, r ui.Rect, st fieldState) {
	fontSize := r.W * 0.225
	if fontSize > 110 {
		fontSize = 110
	}
	if fontSize < 60 {
		fontSize = 60
	}

	slotW := fontSize * 0.56
	colonW := fontSize * 0.26
	colonX := st.ringCX - colonW/2
	slotCenters := [5]float32{
		colonX - slotW*1.5,          // M1
		colonX - slotW*0.5,          // M2
		st.ringCX,                   // :
		colonX + colonW + slotW*0.5, // S1
		colonX + colonW + slotW*1.5, // S2
	}
	digitsY := st.ringCY - fontSize*0.36

	alpha := 1.0 - st.pauseFade*0.56 // 1.00 active -> 0.44 paused
	digitCol := scaleAlpha(st.theme.TextPrimary, alpha)

	a.mu.Lock()
	if a.timerCacheText != st.timeText || a.timerCacheSize != fontSize {
		digitStyle := s.Of(
			s.Font("D-DIN"),
			s.FontSize(fontSize),
			s.FontWeight(s.Bold),
			s.FontFeatures("tnum"),
		)
		var layouts [5]*ui.TextLayout
		for i := 0; i < len(st.timeText) && i < 5; i++ {
			layouts[i] = p.ShapeText(string(st.timeText[i]), digitStyle, slotW*2)
		}
		a.timerCacheText = st.timeText
		a.timerCacheSize = fontSize
		a.timerCacheLay = layouts
	}
	layouts := a.timerCacheLay
	a.mu.Unlock()

	for i := 0; i < len(st.timeText) && i < 5; i++ {
		if layout := layouts[i]; layout != nil {
			gx := slotCenters[i] - layout.Width/2
			p.Text(layout, gx, digitsY, digitCol)
		}
	}
}
