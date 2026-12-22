package app

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tomato-clock-go/internal/api"
	"tomato-clock-go/internal/clock"
	"tomato-clock-go/internal/config"
	"tomato-clock-go/internal/db"
)

//go:embed fonts/DIN-Regular.otf
var dinFontData []byte

func init() {
	_ = ui.RegisterFont(dinFontData, "D-DIN")
}

const (
	pageClock   = 0
	pageSetting = 1
)

// App holds all application state and services.
type App struct {
	mu         sync.Mutex
	win        *mygo.Window
	ctx        *ui.Context
	appIcon    func() []byte
	lifeCtx    context.Context
	lifeCancel context.CancelFunc
	cfg        *config.Store
	db         *db.Database
	api        *api.Client
	engine     *clock.Engine
	themeAnim  *themeAnimator
	toastTimer *time.Timer
	visible    atomic.Bool

	// Smooth animation state (protected by mu)
	lastFrame  time.Time
	smoothProg float32
	pauseFade  float32
	breathAmp  float32
	rippleAt   time.Time
	tabAnim          dampedFloat
	toggleAnim       dampedFloat
	recordToggleAnim dampedFloat

	// Cached text layouts for DrawCenterTimer (protected by mu)
	timerCacheText string
	timerCacheSize float32
	timerCacheLay  [5]*ui.TextLayout

	// Reactive UI signals
	page       *ui.Signal[int]
	settingTab *ui.Signal[int]
	snap       *ui.Signal[clock.Snapshot]
	themeSig   *ui.Signal[int]    // only changes when stage theme switches (1=focus, 2=short, 3=long)
	uiFont     *ui.Signal[string] // user-selectable system font for non-DIN text

	// Toast
	toastText *ui.Signal[string]
	toastKind *ui.Signal[string]

	// Settings state
	focusMin       *ui.Signal[int]
	shortMin       *ui.Signal[int]
	longMin        *ui.Signal[int]
	focusInput     *ui.Signal[string]
	shortInput     *ui.Signal[string]
	longInput      *ui.Signal[string]
	recordOn       *ui.Signal[bool]
	showFontPicker *ui.Signal[bool]
	fontSearch     *ui.Signal[string]
	fontOptions    []fontOption
	cloudOn        *ui.Signal[bool]
	srvURL         *ui.Signal[string]
	srvState       *ui.Signal[string]
	userName       *ui.Signal[string]

	// Logs tab state
	selectedDate   *ui.Signal[string]
	showDatePicker *ui.Signal[bool]
	calYear        *ui.Signal[int]
	calMonth       *ui.Signal[int]
	logs           []db.TimelineLog
	logsVer        *ui.Signal[int]
	confirmDelID   *ui.Signal[int64]
	uploading      *ui.Signal[bool]

	// Dialog state
	showAddLog   *ui.Signal[bool]
	logContent   *ui.Signal[string]
	logTimeSpan  int
	logCreateAt  string
	latestLabels []string
	labelsVer    *ui.Signal[int]

	showLogin    *ui.Signal[bool]
	loginAccount *ui.Signal[string]
	loginPwd     *ui.Signal[string]
	loginBusy    *ui.Signal[bool]

	showClear      *ui.Signal[bool]
	clearCode      *ui.Signal[string]
	clearInputCode *ui.Signal[string]
}

func themeIDFor(snap clock.Snapshot) int {
	if snap.IsFocus() {
		return 1
	}
	if snap.Stage == 8 {
		return 3
	}
	return 2
}

// New initializes the App.
func New(cfg *config.Store, database *db.Database) *App {
	c := cfg.Get()
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	a := &App{
		lifeCtx:        lifeCtx,
		lifeCancel:     lifeCancel,
		cfg:            cfg,
		db:             database,
		api:            api.NewClient(),
		themeAnim:      newThemeAnimator(themeFocus),
		breathAmp:      0,
		page:           ui.NewSignal(pageClock),
		settingTab:     ui.NewSignal(0),
		snap:           ui.NewSignal(clock.Snapshot{}),
		themeSig:       ui.NewSignal(1),
		uiFont:         ui.NewSignal(c.Appearance.UIFont),
		toastText:      ui.NewSignal(""),
		toastKind:      ui.NewSignal("info"),
		focusMin:       ui.NewSignal(c.Timer.FocusTime),
		shortMin:       ui.NewSignal(c.Timer.ShortBreakTime),
		longMin:        ui.NewSignal(c.Timer.LongBreakTime),
		focusInput:     ui.NewSignal(fmt.Sprintf("%d", c.Timer.FocusTime)),
		shortInput:     ui.NewSignal(fmt.Sprintf("%d", c.Timer.ShortBreakTime)),
		longInput:      ui.NewSignal(fmt.Sprintf("%d", c.Timer.LongBreakTime)),
		recordOn:       ui.NewSignal(c.Timer.EnableRecord),
		showFontPicker: ui.NewSignal(false),
		fontSearch:     ui.NewSignal(""),
		fontOptions:    loadSystemFonts(),
		cloudOn:        ui.NewSignal(c.Cloud.Open),
		srvURL:         ui.NewSignal(c.Cloud.ServerURL),
		srvState:       ui.NewSignal("waiting"),
		userName:       ui.NewSignal(c.User.Username),
		selectedDate:   ui.NewSignal(time.Now().Format("2006-01-02")),
		showDatePicker: ui.NewSignal(false),
		calYear:        ui.NewSignal(time.Now().Year()),
		calMonth:       ui.NewSignal(int(time.Now().Month())),
		logsVer:        ui.NewSignal(0),
		confirmDelID:   ui.NewSignal(int64(0)),
		uploading:      ui.NewSignal(false),
		showAddLog:     ui.NewSignal(false),
		logContent:     ui.NewSignal(""),
		labelsVer:      ui.NewSignal(0),
		showLogin:      ui.NewSignal(false),
		loginAccount:   ui.NewSignal(""),
		loginPwd:       ui.NewSignal(""),
		loginBusy:      ui.NewSignal(false),
		showClear:      ui.NewSignal(false),
		clearCode:      ui.NewSignal(""),
		clearInputCode: ui.NewSignal(""),
	}
	a.visible.Store(true)

	a.engine = clock.NewEngine(
		clock.Durations{
			FocusMinutes:      c.Timer.FocusTime,
			ShortBreakMinutes: c.Timer.ShortBreakTime,
			LongBreakMinutes:  c.Timer.LongBreakTime,
		},
		func(snap clock.Snapshot) {
			a.post(func() {
				a.snap.Set(snap)
				if tid := themeIDFor(snap); tid != a.themeSig.Peek() {
					a.themeSig.Set(tid)
				}
				a.syncTheme()
			})
		},
		func(finishedFocus bool, durationMinutes int) {
			a.mu.Lock()
			hasCtx := a.ctx != nil
			hasWin := a.win != nil
			a.mu.Unlock()
			log.Printf("timer: onFinish fired (focus=%v duration=%dm visible=%v hasCtx=%v hasWin=%v)",
				finishedFocus, durationMinutes, a.visible.Load(), hasCtx, hasWin)
			a.post(func() {
				log.Printf("timer: onFinish dispatched on UI thread (focus=%v duration=%dm)", finishedFocus, durationMinutes)
				if finishedFocus {
					if a.cfg.Get().Timer.EnableRecord {
						a.notify("", "😊 专注结束啦，记录一下吧")
						a.openAddWorkLog(durationMinutes)
					} else {
						a.notify("", "😊 专注结束啦，休息一下吧")
					}
				} else {
					a.notify("", "🤪 休息结束啦，继续专注吧")
				}
				a.triggerRipple()
				a.showWindow()
			})
		},
	)
	initial := a.engine.Snapshot()
	a.snap.Set(initial)
	a.themeSig.Set(themeIDFor(initial))
	if c.Timer.EnableRecord {
		a.recordToggleAnim.val = 1
	}
	return a
}

// SetVisible notifies the canvas whether the host window is currently visible.
func (a *App) SetVisible(v bool) {
	a.visible.Store(v)
	if v {
		a.post(func() {
			a.syncTheme()
		})
	}
}

func (a *App) currentUIFont() string {
	return a.uiFont.Get()
}

func (a *App) appCtx() context.Context {
	a.mu.Lock()
	ctx := a.lifeCtx
	a.mu.Unlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func (a *App) window() *mygo.Window {
	a.mu.Lock()
	w := a.win
	a.mu.Unlock()
	return w
}

func (a *App) targetTheme() LuminousTheme {
	switch themeIDFor(a.snap.Peek()) {
	case 3:
		return themeLongBreak
	case 2:
		return themeShortBreak
	default:
		return themeFocus
	}
}

func (a *App) syncTheme() {
	a.themeAnim.SetTarget(a.targetTheme(), time.Now())
}

func (a *App) triggerRipple() {
	a.mu.Lock()
	a.rippleAt = time.Now()
	a.mu.Unlock()
}

// SetWindow attaches the host mygo.Window.
func (a *App) SetWindow(w *mygo.Window) {
	a.mu.Lock()
	a.win = w
	a.mu.Unlock()
}

// SetAppIconProvider supplies the app icon PNG used when registering Windows toast identity.
func (a *App) SetAppIconProvider(fn func() []byte) {
	a.mu.Lock()
	a.appIcon = fn
	a.mu.Unlock()
}

// SwitchClock toggles start/pause/resume.
func (a *App) SwitchClock() {
	a.engine.Switch()
	a.triggerRipple()
}

// SkipStage advances to the next Pomodoro stage.
func (a *App) SkipStage() {
	a.engine.NextStage()
	a.triggerRipple()
}

// RestartClock resets the timer back to stage 1.
func (a *App) RestartClock() {
	a.engine.Restart()
	a.triggerRipple()
}

// Stop cleans up background goroutines, timers, and in-flight HTTP requests.
func (a *App) Stop() {
	a.mu.Lock()
	if a.toastTimer != nil {
		a.toastTimer.Stop()
		a.toastTimer = nil
	}
	cancel := a.lifeCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.engine.Stop()
}

func (a *App) post(fn func()) {
	a.mu.Lock()
	ctx := a.ctx
	w := a.win
	a.mu.Unlock()
	if ctx != nil {
		ctx.Post(fn)
		return
	}
	if w != nil {
		w.Update(fn)
		return
	}
	fn()
}

func (a *App) showWindow() {
	a.visible.Store(true)
	w := a.window()
	if w == nil {
		log.Printf("window: showWindow skipped (win is nil)")
		return
	}
	wasTop := w.IsAlwaysOnTop()
	log.Printf("window: showWindow before (visible=%v minimized=%v focused=%v alwaysOnTop=%v)",
		w.IsVisible(), w.IsMinimized(), w.IsFocused(), wasTop)
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	mygo.App.Focus()
	w.Focus()
	if !wasTop {
		// Pulse AlwaysOnTop briefly to bypass Windows foreground lock restrictions.
		w.SetAlwaysOnTop(true)
		time.AfterFunc(120*time.Millisecond, func() {
			a.post(func() {
				if cur := a.window(); cur != nil {
					cur.SetAlwaysOnTop(false)
				}
			})
		})
	}
	if !w.IsFocused() {
		w.FlashFrame(true)
	}
	log.Printf("window: showWindow after (visible=%v minimized=%v focused=%v)",
		w.IsVisible(), w.IsMinimized(), w.IsFocused())
}

func (a *App) notify(title, body string) {
	a.mu.Lock()
	iconFn := a.appIcon
	a.mu.Unlock()
	var iconPNG []byte
	if iconFn != nil {
		iconPNG = iconFn()
	}
	go func() {
		if err := showPlatformNotification("微光番茄", title, body, iconPNG); err == nil {
			log.Printf("notify: native toast submitted (%q)", title)
			return
		} else {
			log.Printf("notify: native toast fallback (%q): %v", title, err)
		}
		a.post(func() {
			fbTitle := "微光番茄"
			if title != "" {
				fbTitle = "微光番茄 · " + title
			}
			n := mygo.NewNotification(mygo.NotificationOptions{
				Title: fbTitle,
				Body:  body,
			})
			if err := n.Show(); err != nil {
				log.Printf("notify: fallback notification failed (%q): %v", body, err)
				return
			}
			log.Printf("notify: fallback notification submitted (%q)", body)
		})
	}()
}

func (a *App) toast(kind, text string) {
	a.toastKind.Set(kind)
	a.toastText.Set(text)
	a.mu.Lock()
	if a.toastTimer != nil {
		a.toastTimer.Stop()
	}
	a.toastTimer = time.AfterFunc(2400*time.Millisecond, func() {
		a.post(func() {
			if a.toastText.Peek() == text {
				a.toastText.Set("")
			}
		})
	})
	a.mu.Unlock()
}

func (a *App) openAddWorkLog(durationMinutes int) {
	a.logContent.Set("")
	a.logTimeSpan = durationMinutes
	a.logCreateAt = time.Now().Format(db.TimeLayout)
	a.loadLatestLabels()
	a.showAddLog.Set(true)
}

func (a *App) openClearConfirm() {
	a.clearInputCode.Set("")
	a.clearCode.Set(fmt.Sprintf("%05d", rand.Intn(90000)+10000))
	a.showClear.Set(true)
}

// View builds the Luminous Color Field root UI tree.
func (a *App) View() {
	a.mu.Lock()
	a.ctx = ui.Current()
	a.mu.Unlock()

	ui.Shortcut(ui.Shift, ui.KeySpace, func() {
		a.engine.Switch()
		a.triggerRipple()
	})
	ui.Shortcut(ui.Shift, ui.KeyM, func() {
		if w := a.window(); w != nil {
			w.Minimize()
		}
	})

	txtPri := func() s.Color { a.themeSig.Get(); return a.targetTheme().TextPrimary }
	chrome := func() s.Color { a.themeSig.Get(); return a.targetTheme().Chrome }

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Draw(a.renderLuminousCanvas).Children(func() {
		a.renderTopControls(chrome)

		// Main page content (never shifts when toast appears)
		ui.Column().Style(s.Grow(1), s.Width(s.Percent(100))).Children(func() {
			ui.DynamicOn(func() int { return a.page.Get() }, func(p int) {
				if p == pageClock {
					a.renderClockView()
				} else {
					a.renderSettingView()
				}
			})
		})

		// Floating toast overlay ABOVE the UI
		ui.Show(func() bool { return a.toastText.Get() != "" }, func() {
			dotColor := func() s.Color {
				switch a.toastKind.Get() {
				case "success":
					return s.Hex("#2AA889")
				case "warning":
					return s.Hex("#E59C32")
				case "error":
					return s.Hex("#E06C54")
				default:
					return a.targetTheme().Accent
				}
			}
			toastSlide := ui.NewAnimated(0, ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut})
			toastSlide.Set(1)
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Top(func() float32 { return 38 + toastSlide.Get()*10 }),
				s.Left(0),
				s.Right(0),
				s.ZIndex(60),
				s.Justify(s.Center),
				s.Opacity(toastSlide.Get),
			).Children(func() {
				ui.Row().Style(
					s.Padding(6, 16),
					s.Radius(999),
					s.Background(s.RGBA(248, 252, 255, 0.94)),
					s.BorderWidth(1),
					s.BorderColor(s.RGBA(24, 56, 68, 0.08)),
					s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Color: s.RGBA(18, 48, 59, 0.08)}),
					s.Align(s.Center),
					s.Gap(7),
				).Children(func() {
					ui.Row().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dotColor))
					ui.Text(a.toastText).Style(
						s.Font(a.currentUIFont()),
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.TextColor(txtPri),
					)
				})
			})
		})

		a.renderAddWorkLogDialog()
		a.renderLoginDialog()
		a.renderClearConfirmDialog()
	})
}

// renderTopControls places Back (<) at top-left on the settings page (symmetrical with - and ×)
// and Settings gear at top-right on the clock page. All hairline icons, 15px, 1.6px stroke.
func (a *App) renderTopControls(chrome func() s.Color) {
	ui.Row().Style(
		s.Height(40),
		s.Width(s.Percent(100)),
		s.Padding(6, 14, 0, 14),
		s.Align(s.Center),
		s.Gap(10),
	).Children(func() {
		// Top-left: Back icon ONLY when on settings page
		ui.Show(func() bool { return a.page.Get() == pageSetting }, func() {
			ui.Row().Style(
				s.Width(26),
				s.Height(26),
				s.Justify(s.Center),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Opacity(0.55),
				s.Hover(s.Opacity(0.95), s.Scale(1.06)),
				s.Pressed(s.Scale(0.92)),
			).Tooltip("返回计时").OnClick(func() {
				a.page.Set(pageClock)
			}).Children(func() {
				ui.Icon(iconBack).Style(s.Width(15), s.Height(15), s.TextColor(chrome))
			})
		})

		ui.Row().Style(s.Grow(1), s.Height(34)).DragWindow()

		// Top-right: Settings gear ONLY when on clock page
		ui.Show(func() bool { return a.page.Get() == pageClock }, func() {
			ui.Row().Style(
				s.Width(26),
				s.Height(26),
				s.Justify(s.Center),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Opacity(0.38),
				s.Hover(s.Opacity(0.95), s.Scale(1.06)),
				s.Pressed(s.Scale(0.92)),
			).Tooltip("设置").OnClick(func() {
				if a.settingTab.Peek() == 2 {
					a.loadLogs()
				}
				a.page.Set(pageSetting)
			}).Children(func() {
				ui.Icon(iconSettings).Style(s.Width(15), s.Height(15), s.TextColor(chrome))
			})
		})

		ui.Row().Style(
			s.Width(26),
			s.Height(26),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Opacity(0.38),
			s.Hover(s.Opacity(0.95), s.Scale(1.06)),
			s.Pressed(s.Scale(0.92)),
		).Tooltip("最小化 (Shift+M)").OnClick(func() {
			if w := a.window(); w != nil {
				w.Minimize()
			}
		}).Children(func() {
			ui.Icon(iconMinus).Style(s.Width(15), s.Height(15), s.TextColor(chrome))
		})

		ui.Row().Style(
			s.Width(26),
			s.Height(26),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Opacity(0.38),
			s.Hover(s.Opacity(0.95), s.Scale(1.06)),
			s.Pressed(s.Scale(0.92)),
		).Tooltip("隐藏到托盘").OnClick(func() {
			a.visible.Store(false)
			if w := a.window(); w != nil {
				w.Hide()
			}
		}).Children(func() {
			ui.Icon(iconClose).Style(s.Width(15), s.Height(15), s.TextColor(chrome))
		})
	})
}
