package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tomato-clock-go/internal/clock"
)

// renderClockView renders Layer 5: calm status caption inside the ring,
// click-digits-to-toggle hit target with subtle 1.015x hover scale, and
// minimalist bottom dock (重置 | 4 hairline ticks | 跳过).
func (a *App) renderClockView() {
	txtSec := func() s.Color { a.themeSig.Get(); return a.targetTheme().TextSecondary }
	chrome := func() s.Color { a.themeSig.Get(); return a.targetTheme().Chrome }

	statusCaption := func() string {
		snap := a.snap.Get()
		switch snap.Status {
		case clock.StatusWork:
			if snap.IsFocus() {
				return "清昼心流 · 光晕渐盛"
			}
			if snap.Stage == 8 {
				return "暖阳小憩 · 温柔治愈"
			}
			return "微风小憩 · 舒缓呼吸"
		case clock.StatusPause:
			return "已暂停 · 点击时间继续"
		default:
			if snap.IsFocus() {
				return "专注 · 点击时间开始"
			}
			if snap.Stage == 8 {
				return "长休 · 点击时间开始"
			}
			return "短休 · 点击时间开始"
		}
	}

	completedCount := func() int {
		return (a.snap.Get().Stage - 1) / 2
	}

	dockOpacity := func() float32 {
		if a.snap.Get().Status == clock.StatusPause {
			return 0.85
		}
		return 0.38
	}

	ui.Column().Style(
		s.Width(s.Percent(100)),
		s.Grow(1),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
	).Children(func() {
		ui.Row().Style(s.Grow(1))

		// Interactive hit-target over the center ring & DIN digits
		ui.Column().Style(
			s.Width(s.Percent(72)),
			s.Height(s.Percent(38)),
			s.Align(s.Center),
			s.Justify(s.Start),
			s.Padding(18, 0, 0, 0),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Scale(1.015)),
			s.Pressed(s.Scale(0.98)),
		).Tooltip("点击开始 / 暂停 (Shift+Space)").OnClick(func() {
			a.engine.Switch()
			a.triggerRipple()
		}).Children(func() {
			ui.Text(statusCaption).Style(
				s.Font(a.currentUIFont()),
				s.FontSize(12.5),
				s.LetterSpacing(2.0), // ~0.16em tracking
				s.TextColor(txtSec),
			)
		})

		ui.Row().Style(s.Grow(1))

		// Bottom minimalist dock (20px from bottom, 34px side margins)
		ui.Row().Style(
			s.Width(s.Percent(100)),
			s.Height(32),
			s.Margin(0, 0, 20, 0),
			s.Padding(0, 34),
			s.Justify(s.SpaceBetween),
			s.Align(s.Center),
		).Children(func() {
			// Left: 重置
			ui.Row().Style(
				s.Width(48),
				s.Height(28),
				s.Justify(s.Start),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Opacity(dockOpacity),
				s.Hover(s.Opacity(1), s.Translate(0, -1)),
				s.Pressed(s.Scale(0.94)),
			).OnClick(func() {
				a.engine.Restart()
				a.triggerRipple()
				a.toast("info", "已重置本轮计时")
			}).Children(func() {
				ui.Text("重置").Style(
					s.Font(a.currentUIFont()),
					s.FontSize(12),
					s.LetterSpacing(0.4),
					s.TextColor(chrome),
				)
			})

			// Center: 4 hairline cycle ticks (18x2px, radius 2px, gap 9px)
			ui.Row().Style(
				s.Height(28),
				s.Align(s.Center),
				s.Gap(9),
			).Tooltip(func() string {
				return fmt.Sprintf("本轮已完成 %d / 4", completedCount())
			}).Children(func() {
				for i := 0; i < 4; i++ {
					idx := i
					tickCol := func() s.Color {
						a.themeSig.Get()
						if idx < completedCount() {
							return a.targetTheme().Accent
						}
						return scaleAlpha(a.targetTheme().Chrome, 0.22)
					}
					ui.Row().Style(
						s.Width(18),
						s.Height(2),
						s.Radius(2),
						s.Background(tickCol),
					)
				}
			})

			// Right: 跳过
			ui.Row().Style(
				s.Width(48),
				s.Height(28),
				s.Justify(s.End),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Opacity(dockOpacity),
				s.Hover(s.Opacity(1), s.Translate(0, -1)),
				s.Pressed(s.Scale(0.94)),
			).OnClick(func() {
				a.engine.NextStage()
				a.triggerRipple()
			}).Children(func() {
				ui.Text("跳过").Style(
					s.Font(a.currentUIFont()),
					s.FontSize(12),
					s.LetterSpacing(0.4),
					s.TextColor(chrome),
				)
			})
		})
	})
}
