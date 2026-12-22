package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tomato-clock-go/internal/api"
	"tomato-clock-go/internal/config"
	"tomato-clock-go/internal/db"
)

func (a *App) luminousModal(panel ui.Element, children func()) {
	panel.Style(
		s.Width(320),
		s.Padding(24),
		s.Radius(16),
		s.Background(s.RGBA(248, 252, 255, 0.96)),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(24, 56, 68, 0.08)),
		s.Shadow(s.BoxShadow{X: 0, Y: 16, Blur: 40, Color: s.RGBA(18, 48, 59, 0.12)}),
		s.Gap(14),
	).Children(children)
}

func (a *App) renderAddWorkLogDialog() {
	pri, sec, div, accent, _ := a.uiTokens()

	ui.Dialog(a.showAddLog, func(panel ui.Element) {
		a.luminousModal(panel, func() {
			ui.Text("记录本轮专注").Style(s.Font(a.currentUIFont()), s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(pri))

			ui.DynamicOn(func() int { return a.labelsVer.Get() }, func(_ int) {
				if len(a.latestLabels) == 0 {
					return
				}
				limit := len(a.latestLabels)
				if limit > 6 {
					limit = 6
				}
				ui.Row().Style(s.Gap(12), s.Wrap(true)).Children(func() {
					for _, lbl := range a.latestLabels[:limit] {
						v := lbl
						ui.Text(v).Style(
							s.Font(a.currentUIFont()),
							s.FontSize(12),
							s.TextColor(sec),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Opacity(0.75)),
						).OnClick(func() { a.logContent.Set(v) })
					}
				})
			})

			ui.TextInput(a.logContent).
				Placeholder("记录刚刚专注的事情...").
				OnSubmit(func() { a.submitWorkLog() }).
				Style(
					s.Width(s.Percent(100)), s.Height(34), s.Padding(0, 2),
					s.Background(s.Transparent), s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(div), s.TextColor(pri), s.Font(a.currentUIFont()), s.FontSize(13.5),
				)

			ui.Row().Style(s.Width(s.Percent(100)), s.Justify(s.End), s.Gap(20)).Children(func() {
				ui.Text("取消").Style(
					s.Font(a.currentUIFont()), s.FontSize(12.5), s.TextColor(sec),
					s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.7)),
				).OnClick(func() { a.showAddLog.Set(false) })
				ui.Text("提交记录").Style(
					s.Font(a.currentUIFont()), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(accent),
					s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.75)),
				).OnClick(func() { a.submitWorkLog() })
			})
		})
	})
}

func (a *App) renderLoginDialog() {
	pri, sec, div, accent, _ := a.uiTokens()

	ui.Dialog(a.showLogin, func(panel ui.Element) {
		a.luminousModal(panel, func() {
			ui.Text("登录云端服务").Style(s.Font(a.currentUIFont()), s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(pri))
			ui.TextInput(a.loginAccount).Placeholder("用户名").Style(
				s.Width(s.Percent(100)), s.Height(34), s.Background(s.Transparent),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(div), s.TextColor(pri), s.Font(a.currentUIFont()), s.FontSize(13.5),
			)
			ui.TextInput(a.loginPwd).Placeholder("密码").OnSubmit(func() { a.submitLogin() }).Style(
				s.Width(s.Percent(100)), s.Height(34), s.Background(s.Transparent),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(div), s.TextColor(pri), s.Font(a.currentUIFont()), s.FontSize(13.5),
			)
			ui.Row().Style(s.Width(s.Percent(100)), s.Justify(s.End), s.Gap(20)).Children(func() {
				ui.Text("取消").Style(
					s.Font(a.currentUIFont()), s.FontSize(12.5), s.TextColor(sec),
					s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.7)),
				).OnClick(func() { a.showLogin.Set(false) })
				ui.Text(func() string {
					if a.loginBusy.Get() {
						return "登录中..."
					}
					return "登录"
				}).Style(
					s.Font(a.currentUIFont()),
					s.FontSize(12.5),
					s.FontWeight(s.Medium),
					s.TextColor(accent),
					s.Opacity(func() float32 {
						if a.loginBusy.Get() {
							return 0.45
						}
						return 1.0
					}),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Opacity(0.75)),
				).OnClick(func() { a.submitLogin() })
			})
		})
	})
}

func (a *App) confirmClearLogs() {
	if strings.TrimSpace(a.clearInputCode.Peek()) != a.clearCode.Peek() {
		a.toast("warning", "确认码不正确")
		return
	}
	a.showClear.Set(false)
	if err := a.db.ClearAll(); err != nil {
		a.toast("error", "清空日志失败")
		return
	}
	a.loadLogs()
	a.toast("success", "已清空全部日志")
}

func (a *App) renderClearConfirmDialog() {
	pri, sec, div, accent, _ := a.uiTokens()

	ui.Dialog(a.showClear, func(panel ui.Element) {
		a.luminousModal(panel, func() {
			ui.Text("确认清空日志").Style(s.Font(a.currentUIFont()), s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(pri))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text("请输入确认码").Style(s.Font(a.currentUIFont()), s.FontSize(12.5), s.TextColor(sec))
				ui.Text(a.clearCode).Style(s.Font("D-DIN"), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(accent), s.FontFeatures("tnum"))
				ui.Text("继续操作").Style(s.Font(a.currentUIFont()), s.FontSize(12.5), s.TextColor(sec))
			})
			ui.TextInput(a.clearInputCode).
				Placeholder("输入 5 位确认码").
				OnSubmit(func() { a.confirmClearLogs() }).
				Style(
					s.Width(s.Percent(100)), s.Height(34), s.Background(s.Transparent),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(div), s.TextColor(pri), s.Font("D-DIN"), s.FontSize(14),
				)
			ui.Row().Style(s.Width(s.Percent(100)), s.Justify(s.End), s.Gap(20)).Children(func() {
				ui.Text("取消").Style(
					s.Font(a.currentUIFont()), s.FontSize(12.5), s.TextColor(sec),
					s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.7)),
				).OnClick(func() { a.showClear.Set(false) })
				ui.Text("确认清空").Style(
					s.Font(a.currentUIFont()), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Hex("#D9624B")),
					s.Cursor(s.CursorPointer), s.Hover(s.Opacity(0.75)),
				).OnClick(func() { a.confirmClearLogs() })
			})
		})
	})
}

func (a *App) loadLatestLabels() {
	list, err := a.db.GetLatestContents(6)
	if err != nil {
		list = nil
	}
	a.latestLabels = append([]string(nil), list...)
	a.labelsVer.Update(func(v int) int { return v + 1 })

	cfg := a.cfg.Get()
	if cfg.Cloud.Open && cfg.User.Token != "" {
		ctx := a.appCtx()
		baseCopy := append([]string(nil), list...)
		go func() {
			remote, err := a.api.GetLatestContentsCtx(ctx, cfg.Cloud.ServerURL, cfg.User.Token)
			if err != nil {
				return
			}
			mergedSeen := make(map[string]struct{}, len(baseCopy)+len(remote))
			var merged []string
			for _, item := range baseCopy {
				if _, ok := mergedSeen[item]; !ok {
					mergedSeen[item] = struct{}{}
					merged = append(merged, item)
				}
			}
			for _, r := range remote {
				r = strings.TrimSpace(r)
				if r == "" {
					continue
				}
				if _, ok := mergedSeen[r]; !ok {
					mergedSeen[r] = struct{}{}
					merged = append(merged, r)
				}
			}
			a.post(func() {
				a.latestLabels = merged
				a.labelsVer.Update(func(v int) int { return v + 1 })
			})
		}()
	}
}

func (a *App) saveLocalPendingLog(content string, timeSpan int, createAt string, userID int) error {
	return a.db.Add(db.AddTimelineLog{
		Content:    content,
		TimeSpan:   timeSpan,
		SyncStatus: db.SyncStatusPending,
		UserID:     userID,
		CreatedAt:  createAt,
	})
}

func (a *App) submitWorkLog() {
	content := strings.TrimSpace(a.logContent.Peek())
	if content == "" {
		a.toast("warning", "工作内容不能为空")
		return
	}
	a.showAddLog.Set(false)
	cfg := a.cfg.Get()
	timeSpan := a.logTimeSpan
	createAt := a.logCreateAt

	if !cfg.Cloud.Open || cfg.User.Token == "" {
		if err := a.saveLocalPendingLog(content, timeSpan, createAt, cfg.User.UserID); err != nil {
			a.toast("error", "保存本地日志失败")
			return
		}
		a.toast("success", "已保存至本地")
		a.loadLogs()
		return
	}

	ctx := a.appCtx()
	go func() {
		serverID, err := a.api.UploadWorkLogCtx(ctx, cfg.Cloud.ServerURL, cfg.User.Token, api.WorkLogRequest{
			Content:    content,
			TimeSpan:   timeSpan,
			CreateDate: createAt,
		})
		if err != nil {
			saveErr := a.saveLocalPendingLog(content, timeSpan, createAt, cfg.User.UserID)
			a.post(func() {
				if saveErr != nil {
					a.toast("error", "上传及本地暂存均失败")
				} else {
					a.toast("warning", "上传失败，已暂存本地")
				}
				a.loadLogs()
			})
			return
		}
		saveErr := a.db.Add(db.AddTimelineLog{
			Content:    content,
			TimeSpan:   timeSpan,
			SyncStatus: db.SyncStatusSynced,
			ServerID:   serverID,
			UserID:     cfg.User.UserID,
			CreatedAt:  createAt,
		})
		a.post(func() {
			if saveErr != nil {
				a.toast("warning", "已上传，但本地保存失败")
			} else {
				a.toast("success", "记录已上传")
			}
			a.loadLogs()
		})
	}()
}

func (a *App) submitLogin() {
	if a.loginBusy.Peek() {
		return
	}
	acc := strings.TrimSpace(a.loginAccount.Peek())
	pwd := a.loginPwd.Peek()
	if acc == "" || pwd == "" {
		a.toast("warning", "用户名或密码不能为空")
		return
	}
	cfg := a.cfg.Get()
	a.loginBusy.Set(true)
	ctx := a.appCtx()
	go func() {
		resp, err := a.api.LoginCtx(ctx, cfg.Cloud.ServerURL, acc, pwd)
		a.post(func() {
			a.loginBusy.Set(false)
			if err != nil {
				a.toast("error", err.Error())
				return
			}
			if err := a.cfg.Update(func(c *config.Config) {
				c.User = config.UserState{
					UserID:   resp.UserID,
					Username: resp.Username,
					Token:    resp.Token,
				}
			}); err != nil {
				a.toast("error", "登录成功但保存配置失败")
				return
			}
			a.userName.Set(resp.Username)
			a.showLogin.Set(false)
			a.toast("success", "登录成功")
		})
	}()
}
