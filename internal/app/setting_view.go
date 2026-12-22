package app

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tomato-clock-go/internal/api"
	"tomato-clock-go/internal/clock"
	"tomato-clock-go/internal/config"
	"tomato-clock-go/internal/db"
)

func isValidServerURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	u, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return u.Host != ""
}

func (a *App) uiTokens() (pri, sec, div, accent, chrome func() s.Color) {
	pri = func() s.Color { a.themeSig.Get(); return a.targetTheme().TextPrimary }
	sec = func() s.Color { a.themeSig.Get(); return a.targetTheme().TextSecondary }
	div = func() s.Color { a.themeSig.Get(); return a.targetTheme().Divider }
	accent = func() s.Color { a.themeSig.Get(); return a.targetTheme().Accent }
	chrome = func() s.Color { a.themeSig.Get(); return a.targetTheme().Chrome }
	return
}

func (a *App) luminousInput(sig *ui.Signal[string], placeholder string, onSubmit func()) {
	pri, _, div, _, _ := a.uiTokens()
	inp := ui.TextInput(sig).Placeholder(placeholder)
	if onSubmit != nil {
		inp.OnSubmit(onSubmit)
	}
	inp.Style(
		s.Width(s.Percent(100)),
		s.Height(34),
		s.Padding(0, 2),
		s.Background(s.Transparent),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(div),
		s.TextColor(pri),
		s.Font(a.currentUIFont()),
		s.FontSize(13),
	)
}

func (a *App) renderSettingView() {
	pri, sec, div, _, _ := a.uiTokens()
	enterAnim := ui.NewAnimated(0, ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut})
	enterAnim.Set(1)

	ui.Column().Style(
		s.Width(s.Percent(100)),
		s.Grow(1),
		s.Padding(8, 28, 20, 28),
		s.Gap(18),
		s.Opacity(enterAnim.Get),
		s.Translate(0, 0),
	).Children(func() {
		// Minimal underline tab switcher with smooth dt-aware sliding indicator
		ui.Row().Style(
			s.Width(s.Percent(100)),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(div),
			s.Padding(0, 0, 10, 0),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			a.mu.Lock()
			pos, settled := a.tabAnim.Step(p.Now(), float32(a.settingTab.Peek()), 16.0, 0.002)
			a.mu.Unlock()
			if !settled {
				p.AnimationFrame()
			}
			slotW := r.W / 2
			indW := float32(28)
			p.Fill(ui.Rect{
				X: r.X + pos*slotW + (slotW-indW)/2,
				Y: r.Y + r.H - 2,
				W: indW,
				H: 2,
			}, a.targetTheme().Accent, 1)
		}).Children(func() {
			tabs := []string{"时长设置", "专注日志"}
			for i, label := range tabs {
				idx := i
				fg := func() s.Color {
					if a.settingTab.Get() == idx {
						return pri()
					}
					return sec()
				}
				ui.Row().Style(
					s.Grow(1),
					s.Height(30),
					s.Justify(s.Center),
					s.Align(s.Center),
					s.Cursor(s.CursorPointer),
					s.Pressed(s.Scale(0.96)),
				).OnClick(func() {
					a.confirmDelID.Set(0)
					a.settingTab.Set(idx)
					if idx == 1 {
						a.loadLogs()
					}
				}).Children(func() {
					ui.Text(label).Style(
						s.Font(a.currentUIFont()),
						s.FontSize(12.5),
						s.FontWeight(s.Medium),
						s.LetterSpacing(0.6),
						s.TextColor(fg),
					)
				})
			}
		})

		ui.Column().Style(s.Grow(1), s.Width(s.Percent(100)), s.Gap(20)).Children(func() {
			ui.DynamicOn(func() int { return a.settingTab.Get() }, func(tab int) {
				switch tab {
				case 0:
					a.renderTimerTab()
				default:
					a.renderLogsTab()
				}
			})
		})
	})
}

const (
	minDurationMinutes = 1
	maxDurationMinutes = 180
)

func sanitizeDurationInput(raw string) string {
	var b strings.Builder
	b.Grow(3)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c >= '0' && c <= '9' {
			b.WriteByte(c)
			if b.Len() == 3 {
				break
			}
		}
	}
	return b.String()
}

func parseDurationMinutes(raw string) (int, bool) {
	cleaned := sanitizeDurationInput(raw)
	if cleaned == "" {
		return 0, false
	}
	n, err := strconv.Atoi(cleaned)
	if err != nil || n < minDurationMinutes || n > maxDurationMinutes {
		return 0, false
	}
	return n, true
}

func (a *App) renderTimerTab() {
	pri, sec, div, accent, _ := a.uiTokens()

	applyDurations := func(f, sh, l int) {
		a.focusMin.Set(f)
		a.shortMin.Set(sh)
		a.longMin.Set(l)
		a.focusInput.Set(fmt.Sprintf("%d", f))
		a.shortInput.Set(fmt.Sprintf("%d", sh))
		a.longInput.Set(fmt.Sprintf("%d", l))
		if err := a.cfg.Update(func(cfg *config.Config) {
			cfg.Timer.FocusTime = f
			cfg.Timer.ShortBreakTime = sh
			cfg.Timer.LongBreakTime = l
		}); err != nil {
			a.toast("error", "保存时长设置失败")
			return
		}
		wasActive := a.engine.Snapshot().Status != clock.StatusWaitBegin
		a.engine.SetDurations(clock.Durations{
			FocusMinutes:      f,
			ShortBreakMinutes: sh,
			LongBreakMinutes:  l,
		})
		if wasActive {
			a.toast("success", "已保存，将在下一轮生效")
		} else {
			a.toast("success", "时长已更新")
		}
	}

	renderRow := func(title, desc string, opts []int, current *ui.Signal[int], inputSig *ui.Signal[string], onPick func(int)) {
		commitCustom := func() {
			v, ok := parseDurationMinutes(inputSig.Peek())
			if !ok {
				inputSig.Set(fmt.Sprintf("%d", current.Peek()))
				a.toast("warning", fmt.Sprintf("时长需为 %d~%d 的正整数", minDurationMinutes, maxDurationMinutes))
				return
			}
			inputSig.Set(fmt.Sprintf("%d", v))
			if v == current.Peek() {
				return
			}
			onPick(v)
		}

		ui.Column().Style(
			s.Width(s.Percent(100)),
			s.Padding(0, 0, 14, 0),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(div),
			s.Gap(10),
		).Children(func() {
			ui.Column().Style(s.Width(s.Percent(100)), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Width(s.Percent(100)), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text(title).Style(s.Font(a.currentUIFont()), s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(pri))
					ui.Row().Style(s.Align(s.End), s.Gap(4)).Children(func() {
						ui.TextInput(inputSig).
							MaxLength(3).
							OnChange(func() {
								raw := inputSig.Peek()
								if cleaned := sanitizeDurationInput(raw); cleaned != raw {
									inputSig.Set(cleaned)
								}
							}).
							OnSubmit(commitCustom).
							Style(
								s.Width(44),
								s.MinWidth(0),
								s.Height(24),
								s.MinHeight(0),
								s.Padding(0, 2, 1, 2),
								s.Radius(0),
								s.Background(s.Transparent),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(div),
								s.Hover(s.BorderColor(a.targetTheme().Accent)),
								s.Focused(s.BorderColor(a.targetTheme().Accent)),
								s.TextColor(accent),
								s.TextAlign(s.End),
								s.Font("D-DIN"),
								s.FontSize(19),
								s.FontWeight(s.Bold),
								s.FontFeatures("tnum"),
							)
						ui.Text("分钟").Style(s.Font(a.currentUIFont()), s.FontSize(11), s.TextColor(sec), s.Margin(0, 0, 2, 0))
					})
				})
				ui.Text(desc).Style(s.Font(a.currentUIFont()), s.FontSize(11), s.TextColor(sec))
			})
			ui.Row().Style(s.Gap(18), s.Align(s.Center)).Children(func() {
				for _, val := range opts {
					v := val
					fg := func() s.Color {
						if current.Get() == v {
							return pri()
						}
						return sec()
					}
					ind := func() s.Color {
						if current.Get() == v {
							return accent()
						}
						return s.Transparent
					}
					ui.Column().Style(
						s.Align(s.Center),
						s.Gap(4),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Scale(1.06)),
						s.Pressed(s.Scale(0.92)),
					).OnClick(func() { onPick(v) }).Children(func() {
						ui.Text(fmt.Sprintf("%d", v)).Style(
							s.Font("D-DIN"),
							s.FontSize(18),
							s.TextColor(fg),
							s.FontFeatures("tnum"),
						)
						ui.Row().Style(s.Width(16), s.Height(2), s.Radius(1), s.Background(ind))
					})
				}
			})
		})
	}

	renderRow("专注时长", "单轮心流专注分钟数", []int{25, 30, 35, 40, 45, 60}, a.focusMin, a.focusInput, func(v int) {
		applyDurations(v, a.shortMin.Peek(), a.longMin.Peek())
	})
	renderRow("短休时长", "每轮专注后的短暂放松", []int{5, 10, 15, 20, 25}, a.shortMin, a.shortInput, func(v int) {
		applyDurations(a.focusMin.Peek(), v, a.longMin.Peek())
	})
	renderRow("长休时长", "完成 4 轮后的深度休息", []int{15, 20, 25, 30}, a.longMin, a.longInput, func(v int) {
		applyDurations(a.focusMin.Peek(), a.shortMin.Peek(), v)
	})

	// System UI font searchable dropdown selector (does NOT affect D-DIN digits)
	const maxVisibleFonts = 80
	currentFontLabel := func() string {
		fam := a.uiFont.Get()
		for _, opt := range a.fontOptions {
			if opt.Family == fam {
				return opt.Label
			}
		}
		return fam
	}
	ui.Row().Style(
		s.Width(s.Percent(100)),
		s.Padding(4, 0, 0, 0),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
		s.Gap(12),
	).Children(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text("界面字体").Style(s.Font(a.currentUIFont()), s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(pri))
			ui.Text("仅修改界面文字，数字时钟保留 D-DIN").Style(s.Font(a.currentUIFont()), s.FontSize(11), s.TextColor(sec))
		})

		anchor := ui.Row().Style(
			s.Width(156),
			s.Height(30),
			s.Padding(0, 10),
			s.Radius(8),
			s.Background(s.RGBA(248, 252, 255, 0.72)),
			s.BorderWidth(1),
			s.BorderColor(div),
			s.Justify(s.SpaceBetween),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Opacity(0.90)),
			s.Pressed(s.Scale(0.97)),
		).OnClick(func() {
			opening := !a.showFontPicker.Peek()
			if opening {
				a.fontSearch.Set("")
			}
			a.showFontPicker.Set(opening)
		}).Children(func() {
			ui.Text(currentFontLabel).Style(
				s.Font(a.currentUIFont()),
				s.FontSize(12),
				s.TextColor(pri),
			)
			ui.Text("▾").Style(
				s.FontSize(10),
				s.TextColor(sec),
			)
		})

		ui.Popover(anchor, a.showFontPicker, func(panel ui.Element) {
			panel.Style(
				s.Width(216),
				s.Padding(8),
				s.Radius(12),
				s.Background(s.RGBA(248, 252, 255, 0.98)),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(24, 56, 68, 0.08)),
				s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 28, Color: s.RGBA(18, 48, 59, 0.12)}),
				s.Gap(6),
			).Children(func() {
				ui.TextInput(a.fontSearch).Placeholder("输入字体名联想搜索…").Style(
					s.Width(s.Percent(100)),
					s.Height(28),
					s.Padding(0, 8),
					s.Radius(7),
					s.Background(s.RGBA(24, 56, 68, 0.04)),
					s.BorderWidth(1),
					s.BorderColor(div),
					s.Font(a.currentUIFont()),
					s.FontSize(12),
					s.TextColor(pri),
				)

				ui.ScrollView().Style(s.Width(s.Percent(100)), s.Height(220)).Children(func() {
					ui.Column().Style(s.Width(s.Percent(100)), s.Gap(2)).Children(func() {
						ui.DynamicOn(func() string { return strings.ToLower(strings.TrimSpace(a.fontSearch.Get())) }, func(q string) {
							matched := make([]fontOption, 0, len(a.fontOptions))
							for _, opt := range a.fontOptions {
								if q == "" || strings.Contains(strings.ToLower(opt.Label), q) || strings.Contains(strings.ToLower(opt.Family), q) {
									matched = append(matched, opt)
								}
							}
							if len(matched) == 0 {
								ui.Text("未找到匹配的字体").Style(
									s.Padding(12, 8),
									s.Font(a.currentUIFont()),
									s.FontSize(12),
									s.TextColor(sec),
								)
								return
							}

							limit := len(matched)
							if limit > maxVisibleFonts {
								limit = maxVisibleFonts
							}
							for _, opt := range matched[:limit] {
								f := opt
								selected := func() bool { return a.uiFont.Get() == f.Family }
								bg := func() s.Color {
									if selected() {
										return scaleAlpha(a.targetTheme().Accent, 0.12)
									}
									return s.Transparent
								}
								fg := func() s.Color {
									if selected() {
										return accent()
									}
									return pri()
								}
								ui.Row().Style(
									s.Width(s.Percent(100)),
									s.Height(28),
									s.Padding(0, 10),
									s.Radius(7),
									s.Background(bg),
									s.Justify(s.SpaceBetween),
									s.Align(s.Center),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(s.RGBA(24, 56, 68, 0.05))),
								).OnClick(func() {
									a.showFontPicker.Set(false)
									a.fontSearch.Set("")
									if a.uiFont.Peek() == f.Family {
										return
									}
									if err := a.cfg.Update(func(cfg *config.Config) {
										cfg.Appearance.UIFont = f.Family
									}); err != nil {
										a.toast("error", "保存字体设置失败")
										return
									}
									a.uiFont.Set(f.Family)
									a.toast("success", "已切换字体："+f.Label)
								}).Children(func() {
									ui.Text(f.Label).Style(
										s.Font(f.Family),
										s.FontSize(12.5),
										s.TextColor(fg),
									)
									ui.Show(selected, func() {
										ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(accent))
									})
								})
							}
							if len(matched) > maxVisibleFonts {
								ui.Text(fmt.Sprintf("已显示前 %d / %d 个，输入关键词继续筛选", maxVisibleFonts, len(matched))).Style(
									s.Padding(6, 10, 2, 10),
									s.Font(a.currentUIFont()),
									s.FontSize(11),
									s.TextColor(sec),
								)
							}
						})
					})
				})
			})
		})
		})

		// Focus record toggle row
		ui.Row().Style(
			s.Width(s.Percent(100)),
			s.Justify(s.SpaceBetween),
			s.Align(s.Center),
			s.Padding(4, 0, 0, 0),
		).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("专注记录").Style(s.Font(a.currentUIFont()), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pri))
				ui.Text("专注结束后弹窗记录本次专注内容").Style(s.Font(a.currentUIFont()), s.FontSize(11.5), s.TextColor(sec))
			})
			toggle := ui.Row().Style(
				s.Width(42),
				s.Height(24),
				s.Radius(12),
				s.Cursor(s.CursorPointer),
				s.Pressed(s.Scale(0.94)),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				target := float32(0)
				if a.recordOn.Peek() {
					target = 1
				}
				a.mu.Lock()
				t, settled := a.recordToggleAnim.Step(p.Now(), target, 18.0, 0.002)
				a.mu.Unlock()
				if !settled {
					p.AnimationFrame()
				}
				trackCol := lerpColor(s.RGBA(24, 56, 68, 0.12), a.targetTheme().Accent, t)
				p.Fill(r, trackCol, r.H/2)
				thumbR := float32(9)
				cx := r.X + 3 + thumbR + t*(r.W-6-thumbR*2)
				cy := r.Y + r.H/2
				var thumb ui.Path
				thumb.Circle(cx, cy, thumbR)
				p.FillPath(&thumb, s.Hex("#FFFFFF"))
			}).OnClick(func() {
				next := !a.recordOn.Peek()
				if err := a.cfg.Update(func(cfg *config.Config) {
					cfg.Timer.EnableRecord = next
				}); err != nil {
					a.toast("error", "保存专注记录开关失败")
					return
				}
				a.recordOn.Set(next)
			})
			ui.Watch(a.recordOn.Get, func(_, _ bool) { toggle.Repaint() })
			ui.Watch(a.themeSig.Get, func(_, _ int) { toggle.Repaint() })
		})
}

func (a *App) renderCloudTab() {
	pri, sec, div, accent, _ := a.uiTokens()

	saveAndTestURL := func() {
		u := strings.TrimSpace(a.srvURL.Peek())
		if !isValidServerURL(u) {
			a.toast("warning", "请输入有效的 http/https 服务器地址")
			return
		}
		a.srvURL.Set(u)
		if err := a.cfg.Update(func(cfg *config.Config) {
			cfg.Cloud.ServerURL = u
		}); err != nil {
			a.toast("error", "保存服务器地址失败")
			return
		}
		a.testServer()
	}

	// Cloud toggle row
	ui.Row().Style(
		s.Width(s.Percent(100)),
		s.Padding(4, 0, 18, 0),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(div),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
	).Children(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text("云端同步").Style(s.Font(a.currentUIFont()), s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(pri))
			ui.Text("自动将专注日志同步至远端").Style(s.Font(a.currentUIFont()), s.FontSize(11), s.TextColor(sec))
		})
		cloudToggle := ui.Row().Style(
			s.Width(42),
			s.Height(24),
			s.Radius(12),
			s.Cursor(s.CursorPointer),
			s.Pressed(s.Scale(0.94)),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			target := float32(0)
			if a.cloudOn.Peek() {
				target = 1
			}
			a.mu.Lock()
			t, settled := a.toggleAnim.Step(p.Now(), target, 18.0, 0.002)
			a.mu.Unlock()
			if !settled {
				p.AnimationFrame()
			}
			trackCol := lerpColor(s.RGBA(24, 56, 68, 0.12), a.targetTheme().Accent, t)
			p.Fill(r, trackCol, r.H/2)
			thumbR := float32(9)
			cx := r.X + 3 + thumbR + t*(r.W-6-thumbR*2)
			cy := r.Y + r.H/2
			var thumb ui.Path
			thumb.Circle(cx, cy, thumbR)
			p.FillPath(&thumb, s.Hex("#FFFFFF"))
		}).OnClick(func() {
			next := !a.cloudOn.Peek()
			if err := a.cfg.Update(func(cfg *config.Config) {
				cfg.Cloud.Open = next
			}); err != nil {
				a.toast("error", "保存云端开关失败")
				return
			}
			a.cloudOn.Set(next)
			if next {
				a.testServer()
			} else {
				a.srvState.Set("waiting")
			}
		})
		ui.Watch(a.cloudOn.Get, func(_, _ bool) { cloudToggle.Repaint() })
		ui.Watch(a.themeSig.Get, func(_, _ int) { cloudToggle.Repaint() })
	})

	// Account row
	ui.Row().Style(
		s.Width(s.Percent(100)),
		s.Padding(0, 0, 18, 0),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(div),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
	).Children(func() {
		ui.Text("账户信息").Style(s.Font(a.currentUIFont()), s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(pri))
		ui.DynamicOn(func() bool { return a.userName.Get() != "" }, func(loggedIn bool) {
			if loggedIn {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Icon(iconUser).Style(s.Width(14), s.Height(14), s.TextColor(sec))
					ui.Text(a.userName).Style(s.Font(a.currentUIFont()), s.FontSize(13), s.TextColor(pri))
					ui.Row().Style(
						s.Width(26), s.Height(26),
						s.Justify(s.Center), s.Align(s.Center),
						s.Cursor(s.CursorPointer), s.Opacity(0.58),
						s.Hover(s.Opacity(1), s.Scale(1.06)), s.Pressed(s.Scale(0.92)),
					).Tooltip("退出登录").OnClick(func() {
						if err := a.cfg.Update(func(cfg *config.Config) {
							cfg.User = config.UserState{}
						}); err != nil {
							a.toast("error", "退出登录保存失败")
							return
						}
						a.userName.Set("")
						a.toast("success", "已退出登录")
					}).Children(func() {
						ui.Icon(iconLogOut).Style(s.Width(14), s.Height(14), s.TextColor(pri))
					})
				})
			} else {
				ui.Text("登录账户 →").Style(
					s.Font(a.currentUIFont()),
					s.FontSize(12.5),
					s.FontWeight(s.Medium),
					s.TextColor(accent),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Opacity(0.8)),
				).OnClick(func() {
					a.loginAccount.Set("")
					a.loginPwd.Set("")
					a.showLogin.Set(true)
				})
			}
		})
	})

	// Server URL row
	ui.Column().Style(s.Width(s.Percent(100)), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Percent(100)), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text("服务器地址").Style(s.Font(a.currentUIFont()), s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(pri))
			srvColor := func() s.Color {
				switch a.srvState.Get() {
				case "running":
					return s.Hex("#2AA889")
				case "stopped":
					return s.Hex("#D9534F")
				case "connecting":
					return sec()
				default:
					return accent()
				}
			}
			ui.Text(func() string {
				switch a.srvState.Get() {
				case "running":
					return "● 地址可用"
				case "stopped":
					return "● 不可用"
				case "connecting":
					return "连接中..."
				default:
					return "测试连接"
				}
			}).Style(
				s.Font(a.currentUIFont()),
				s.FontSize(11.5),
				s.TextColor(srvColor),
				s.Cursor(s.CursorPointer),
			).OnClick(saveAndTestURL)
		})
		a.luminousInput(a.srvURL, "http://localhost:3000/", saveAndTestURL)
	})
}

func (a *App) selectedTime() time.Time {
	t, err := time.ParseInLocation("2006-01-02", a.selectedDate.Peek(), time.Local)
	if err != nil {
		return time.Now()
	}
	return t
}

func (a *App) setSelectedTime(t time.Time) {
	a.confirmDelID.Set(0)
	a.selectedDate.Set(t.Format("2006-01-02"))
	a.calYear.Set(t.Year())
	a.calMonth.Set(int(t.Month()))
	a.loadLogs()
}

func (a *App) renderLogsTab() {
	pri, sec, div, accent, _ := a.uiTokens()

	// Date picker bar + hairline upload / clear icon actions
	ui.Row().Style(
		s.Width(s.Percent(100)),
		s.Padding(0, 0, 12, 0),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(div),
		s.Gap(8),
		s.Align(s.Center),
	).Children(func() {
		anchor := ui.Row().Style(
			s.Grow(1),
			s.Height(30),
			s.Align(s.Center),
			s.Justify(s.Start),
			s.Gap(4),
		).Children(func() {
			ui.Row().Style(
				s.Width(24), s.Height(24),
				s.Justify(s.Center), s.Align(s.Center),
				s.Cursor(s.CursorPointer), s.Opacity(0.55),
				s.Hover(s.Opacity(1), s.Scale(1.08)), s.Pressed(s.Scale(0.90)),
			).Tooltip("前一天").OnClick(func() {
				a.setSelectedTime(a.selectedTime().AddDate(0, 0, -1))
			}).Children(func() {
				ui.Icon(iconBack).Style(s.Width(13), s.Height(13), s.TextColor(pri))
			})

			ui.Row().Style(
				s.Height(28), s.Padding(0, 6), s.Gap(6),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Opacity(0.88), s.Hover(s.Opacity(1)),
			).Tooltip("选择日期").OnClick(func() {
				cur := a.selectedTime()
				a.calYear.Set(cur.Year())
				a.calMonth.Set(int(cur.Month()))
				a.showDatePicker.Set(!a.showDatePicker.Peek())
			}).Children(func() {
				ui.Icon(iconCalendar).Style(s.Width(13), s.Height(13), s.TextColor(accent))
				ui.Text(func() string {
					t, err := time.ParseInLocation("2006-01-02", a.selectedDate.Get(), time.Local)
					if err != nil {
						return a.selectedDate.Get()
					}
					return fmt.Sprintf("%d年%02d月%02d日", t.Year(), t.Month(), t.Day())
				}).Style(
					s.Font("D-DIN"),
					s.FontSize(13),
					s.TextColor(pri),
					s.FontFeatures("tnum"),
				)
			})

			ui.Row().Style(
				s.Width(24), s.Height(24),
				s.Justify(s.Center), s.Align(s.Center),
				s.Cursor(s.CursorPointer), s.Opacity(0.55),
				s.Hover(s.Opacity(1), s.Scale(1.08)), s.Pressed(s.Scale(0.90)),
			).Tooltip("后一天").OnClick(func() {
				a.setSelectedTime(a.selectedTime().AddDate(0, 0, 1))
			}).Children(func() {
				ui.Icon(iconChevronRight).Style(s.Width(13), s.Height(13), s.TextColor(pri))
			})
		})

		ui.Popover(anchor, a.showDatePicker, func(panel ui.Element) {
			panel.Style(
				s.Width(256),
				s.Padding(14),
				s.Radius(14),
				s.Background(s.RGBA(248, 252, 255, 0.96)),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(24, 56, 68, 0.08)),
				s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 28, Color: s.RGBA(18, 48, 59, 0.10)}),
				s.Gap(8),
			).Children(func() {
				ui.Row().Style(s.Width(s.Percent(100)), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Row().Style(
						s.Width(26), s.Height(26), s.Justify(s.Center), s.Align(s.Center),
						s.Cursor(s.CursorPointer), s.Opacity(0.6), s.Hover(s.Opacity(1)),
					).OnClick(func() {
						m := a.calMonth.Peek() - 1
						if m < 1 {
							a.calMonth.Set(12)
							a.calYear.Update(func(y int) int { return y - 1 })
						} else {
							a.calMonth.Set(m)
						}
					}).Children(func() {
						ui.Icon(iconBack).Style(s.Width(13), s.Height(13), s.TextColor(pri))
					})

					ui.Text(func() string {
						return fmt.Sprintf("%d年%02d月", a.calYear.Get(), a.calMonth.Get())
					}).Style(s.Font(a.currentUIFont()), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pri))

					ui.Row().Style(
						s.Width(26), s.Height(26), s.Justify(s.Center), s.Align(s.Center),
						s.Cursor(s.CursorPointer), s.Opacity(0.6), s.Hover(s.Opacity(1)),
					).OnClick(func() {
						m := a.calMonth.Peek() + 1
						if m > 12 {
							a.calMonth.Set(1)
							a.calYear.Update(func(y int) int { return y + 1 })
						} else {
							a.calMonth.Set(m)
						}
					}).Children(func() {
						ui.Icon(iconChevronRight).Style(s.Width(13), s.Height(13), s.TextColor(pri))
					})
				})

				ui.Row().Style(s.Width(s.Percent(100))).Children(func() {
					for _, wd := range []string{"一", "二", "三", "四", "五", "六", "日"} {
						ui.Row().Style(s.Grow(1), s.Height(22), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
							ui.Text(wd).Style(s.Font(a.currentUIFont()), s.FontSize(11), s.TextColor(sec))
						})
					}
				})

				ui.DynamicOn(func() string {
					return fmt.Sprintf("%d-%d-%s", a.calYear.Get(), a.calMonth.Get(), a.selectedDate.Get())
				}, func(_ string) {
					y, m := a.calYear.Peek(), time.Month(a.calMonth.Peek())
					first := time.Date(y, m, 1, 0, 0, 0, 0, time.Local)
					offset := (int(first.Weekday()) + 6) % 7
					start := first.AddDate(0, 0, -offset)
					selStr := a.selectedDate.Peek()
					todayStr := time.Now().Format("2006-01-02")

					ui.Column().Style(s.Width(s.Percent(100)), s.Gap(2)).Children(func() {
						for row := 0; row < 6; row++ {
							ui.Row().Style(s.Width(s.Percent(100))).Children(func() {
								for col := 0; col < 7; col++ {
									day := start.AddDate(0, 0, row*7+col)
									dayStr := day.Format("2006-01-02")
									inMonth := day.Month() == m
									isSelected := dayStr == selStr
									isToday := dayStr == todayStr

									bg := s.Transparent
									fg := pri()
									if isSelected {
										bg = a.targetTheme().Accent
										fg = s.Hex("#FFFFFF")
									} else if isToday {
										bg = scaleAlpha(a.targetTheme().Accent, 0.14)
									} else if !inMonth {
										fg = scaleAlpha(fg, 0.28)
									}

									d := day
									ui.Row().Style(
										s.Grow(1),
										s.Height(28),
										s.Radius(14),
										s.Background(bg),
										s.Justify(s.Center),
										s.Align(s.Center),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Scale(1.06)),
										s.Pressed(s.Scale(0.92)),
									).OnClick(func() {
										a.setSelectedTime(d)
										a.showDatePicker.Set(false)
									}).Children(func() {
										ui.Text(fmt.Sprintf("%d", d.Day())).Style(
											s.Font("D-DIN"),
											s.FontSize(12),
											s.TextColor(fg),
											s.FontFeatures("tnum"),
										)
									})
								}
							})
						}
					})
				})

				ui.Row().Style(s.Width(s.Percent(100)), s.Justify(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.Text("回到今天").Style(
						s.Font(a.currentUIFont()), s.FontSize(11.5), s.TextColor(accent),
						s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.75)),
					).OnClick(func() {
						a.setSelectedTime(time.Now())
						a.showDatePicker.Set(false)
					})
				})
			})
		})

		iconAction := func(svg *ui.SVG, tip string, tint func() s.Color, onClick func()) {
			ui.Row().Style(
				s.Width(28),
				s.Height(28),
				s.Justify(s.Center),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Opacity(0.65),
				s.Hover(s.Opacity(1), s.Scale(1.06)),
				s.Pressed(s.Scale(0.92)),
			).Tooltip(tip).OnClick(onClick).Children(func() {
				ui.Icon(svg).Style(s.Width(15), s.Height(15), s.TextColor(tint))
			})
		}
		iconAction(iconUpload, "上传全部未同步日志", accent, func() { a.uploadAllLogs() })
		iconAction(iconTrash, "清空日志", pri, func() { a.openClearConfirm() })
	})

	// Clean hairline scrollable timeline list with daily summary & two-step delete
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Percent(100))).Children(func() {
		ui.Column().Style(s.Width(s.Percent(100))).Children(func() {
			ui.DynamicOn(func() int { return a.logsVer.Get() }, func(_ int) {
				if len(a.logs) == 0 {
					ui.Column().Style(
						s.Width(s.Percent(100)),
						s.Padding(72, 0),
						s.Align(s.Center),
						s.Gap(10),
					).Children(func() {
						ui.Icon(iconClock).Style(s.Width(24), s.Height(24), s.TextColor(sec), s.Opacity(0.45))
						ui.Text("今日留白").Style(
							s.Font(a.currentUIFont()),
							s.FontSize(12.5),
							s.LetterSpacing(2),
							s.TextColor(sec),
						)
					})
					return
				}
				totalMinutes := 0
				for _, item := range a.logs {
					totalMinutes += item.TimeSpan
				}
				ui.Row().Style(
					s.Width(s.Percent(100)),
					s.Padding(8, 0, 10, 0),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(div),
					s.Justify(s.SpaceBetween),
					s.Align(s.Center),
				).Children(func() {
					ui.Text(fmt.Sprintf("共 %d 轮专注", len(a.logs))).Style(
						s.Font(a.currentUIFont()), s.FontSize(11.5), s.TextColor(sec),
					)
					ui.Row().Style(s.Gap(4), s.Align(s.End)).Children(func() {
						ui.Text(fmt.Sprintf("%d", totalMinutes)).Style(
							s.Font("D-DIN"), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(accent), s.FontFeatures("tnum"),
						)
						ui.Text("分钟").Style(s.Font(a.currentUIFont()), s.FontSize(11), s.TextColor(sec))
					})
				})

				for _, item := range a.logs {
					l := item
					ui.Row().Style(
						s.Width(s.Percent(100)),
						s.Padding(12, 0),
						s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(div),
						s.Gap(14),
						s.Align(s.Center),
					).Children(func() {
						ui.Text(formatTimeOnly(l.CreatedAt)).Style(
							s.Font("D-DIN"),
							s.FontSize(14),
							s.FontWeight(s.Bold),
							s.TextColor(accent),
							s.FontFeatures("tnum"),
						)
						ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
							ui.Text(l.Content).Style(s.Font(a.currentUIFont()), s.FontSize(13.5), s.TextColor(pri))
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text(fmt.Sprintf("%d", l.TimeSpan)).Style(
									s.Font("D-DIN"),
									s.FontSize(11),
									s.TextColor(sec),
									s.FontFeatures("tnum"),
								)
								ui.Text("分钟").Style(s.Font(a.currentUIFont()), s.FontSize(10.5), s.TextColor(sec))
								if l.SyncStatus != db.SyncStatusSynced {
									ui.Row().Tooltip("尚未同步").Children(func() {
										ui.Icon(iconCloudOff).Style(s.Width(11), s.Height(11), s.TextColor(sec))
									})
								} else {
									ui.Row().Tooltip("已同步").Children(func() {
										ui.Icon(iconCheck).Style(s.Width(11), s.Height(11), s.TextColor(accent))
									})
								}
							})
						})

						ui.DynamicOn(func() bool { return a.confirmDelID.Get() == l.ID }, func(confirming bool) {
							if confirming {
								ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
									ui.Text("取消").Style(
										s.Font(a.currentUIFont()), s.FontSize(11.5), s.TextColor(sec),
										s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.75)),
									).OnClick(func() {
										a.confirmDelID.Set(0)
									})
									ui.Text("确认").Style(
										s.Font(a.currentUIFont()), s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Hex("#D9624B")),
										s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.75)),
									).OnClick(func() {
										a.confirmDelID.Set(0)
										if err := a.db.Delete(l.ID); err != nil {
											a.toast("error", "删除记录失败")
											return
										}
										a.loadLogs()
										a.toast("success", "已删除记录")
									})
								})
								return
							}
							ui.Row().Style(
								s.Width(24), s.Height(24),
								s.Justify(s.Center), s.Align(s.Center),
								s.Cursor(s.CursorPointer), s.Opacity(0.42),
								s.Hover(s.Opacity(0.95), s.Scale(1.06)), s.Pressed(s.Scale(0.92)),
							).Tooltip("删除此条记录").OnClick(func() {
								a.confirmDelID.Set(l.ID)
							}).Children(func() {
								ui.Icon(iconTrash).Style(s.Width(13), s.Height(13), s.TextColor(sec))
							})
						})
					})
				}
			})
		})
	})
}

func (a *App) testServer() {
	if a.srvState.Peek() == "connecting" {
		return
	}
	u := strings.TrimSpace(a.srvURL.Peek())
	if !isValidServerURL(u) {
		a.toast("warning", "请输入有效的 http/https 服务器地址")
		return
	}
	a.srvState.Set("connecting")
	ctx := a.appCtx()
	go func() {
		err := a.api.TestServerCtx(ctx, u)
		a.post(func() {
			if err != nil {
				a.srvState.Set("stopped")
			} else {
				a.srvState.Set("running")
			}
		})
	}()
}

func (a *App) loadLogs() {
	dateStr := a.selectedDate.Peek()
	logs, err := a.db.GetByDate(dateStr)
	if err != nil {
		a.toast("error", "读取日志失败")
		return
	}
	a.logs = logs
	a.logsVer.Update(func(v int) int { return v + 1 })
}

func (a *App) uploadAllLogs() {
	if a.uploading.Peek() {
		return
	}
	cfg := a.cfg.Get()
	if !cfg.Cloud.Open {
		a.toast("warning", "请先开启云端同步")
		return
	}
	if cfg.User.Token == "" {
		a.toast("warning", "请先登录云端账户")
		return
	}
	if !isValidServerURL(cfg.Cloud.ServerURL) {
		a.toast("warning", "服务器地址无效")
		return
	}
	unsynced, err := a.db.GetUnsynced()
	if err != nil {
		a.toast("error", "读取待上传日志失败")
		return
	}
	if len(unsynced) == 0 {
		a.toast("info", "没有需要上传的日志")
		return
	}
	a.uploading.Set(true)
	ctx := a.appCtx()
	go func() {
		okCount, failCount := 0, 0
		for _, item := range unsynced {
			serverID, err := a.api.UploadWorkLogCtx(ctx, cfg.Cloud.ServerURL, cfg.User.Token, api.WorkLogRequest{
				Content:    item.Content,
				TimeSpan:   item.TimeSpan,
				CreateDate: item.CreatedAt,
			})
			if err != nil {
				failCount++
				continue
			}
			if err := a.db.MarkSynced(item.ID, serverID); err != nil {
				failCount++
				continue
			}
			okCount++
		}
		a.post(func() {
			a.uploading.Set(false)
			if okCount > 0 && failCount == 0 {
				a.toast("success", fmt.Sprintf("已上传 %d 条记录", okCount))
			} else if failCount > 0 {
				a.toast("warning", fmt.Sprintf("成功 %d 条 · 失败 %d 条", okCount, failCount))
			}
			a.loadLogs()
		})
	}()
}

func formatTimeOnly(str string) string {
	for _, layout := range []string{db.TimeLayout, time.RFC3339} {
		if t, err := time.ParseInLocation(layout, str, time.Local); err == nil {
			return t.Format("15:04")
		}
	}
	if len(str) >= 16 {
		return str[11:16]
	}
	return str
}
