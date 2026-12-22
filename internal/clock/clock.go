package clock

import (
	"fmt"
	"math"
	"sync"
	"time"
)

// Status represents the timer running state.
type Status string

const (
	StatusWaitBegin Status = "waitBegin"
	StatusWork      Status = "work"
	StatusPause     Status = "pause"
)

// Durations holds phase lengths in minutes.
type Durations struct {
	FocusMinutes      int
	ShortBreakMinutes int
	LongBreakMinutes  int
}

// Snapshot is an immutable view of the clock state for rendering.
type Snapshot struct {
	Status       Status
	Stage        int // 1..8 (odd=focus, even=break, 8=long break)
	LeftSeconds  int
	TotalSeconds int
	Progress     float64 // 0..1 elapsed ratio
}

// IsFocus returns true when the current stage is a focus session.
func (s Snapshot) IsFocus() bool {
	return s.Stage%2 == 1
}

// StageText returns "专注" or "休息".
func (s Snapshot) StageText() string {
	if s.IsFocus() {
		return "专注"
	}
	return "休息"
}

// CycleText returns "1/4" .. "4/4".
func (s Snapshot) CycleText() string {
	cycle := (s.Stage + 1) / 2
	if cycle < 1 {
		cycle = 1
	} else if cycle > 4 {
		cycle = 4
	}
	return fmt.Sprintf("%d/4", cycle)
}

// TimeText formats remaining seconds as MM:SS.
func (s Snapshot) TimeText() string {
	left := s.LeftSeconds
	if left < 0 {
		left = 0
	}
	return fmt.Sprintf("%02d:%02d", left/60, left%60)
}

// Engine manages the 8-stage Pomodoro timer using deadline timestamps to avoid sleep drift.
type Engine struct {
	mu          sync.Mutex
	durations   Durations
	status      Status
	stage       int
	leftSeconds int
	totalSecs   int
	endAt       time.Time
	stopCh      chan struct{}
	onChange    func(Snapshot)
	onFinish    func(finishedFocus bool, durationMinutes int)
}

func NewEngine(d Durations, onChange func(Snapshot), onFinish func(finishedFocus bool, durationMinutes int)) *Engine {
	e := &Engine{
		durations: d,
		status:    StatusWaitBegin,
		stage:     1,
		onChange:  onChange,
		onFinish:  onFinish,
	}
	e.resetStageTimeLocked()
	return e
}

// SetDurations updates phase durations.
// If currently idle (StatusWaitBegin), the current stage length updates immediately;
// if running or paused mid-session, the active countdown is preserved and the new
// durations take effect on the next stage.
func (e *Engine) SetDurations(d Durations) {
	e.mu.Lock()
	e.durations = d
	if e.status == StatusWaitBegin {
		e.resetStageTimeLocked()
	}
	snap := e.snapshotLocked()
	e.mu.Unlock()
	e.emit(snap)
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked()
}

func (e *Engine) Switch() {
	e.mu.Lock()
	switch e.status {
	case StatusWork:
		e.updateLeftFromDeadlineLocked()
		e.stopLocked()
		e.status = StatusPause
	case StatusPause:
		e.startTickerLocked()
	case StatusWaitBegin:
		e.resetStageTimeLocked()
		e.startTickerLocked()
	}
	snap := e.snapshotLocked()
	e.mu.Unlock()
	e.emit(snap)
}

func (e *Engine) NextStage() {
	e.mu.Lock()
	e.stopLocked()
	e.status = StatusWaitBegin
	if e.stage < 8 {
		e.stage++
	} else {
		e.stage = 1
	}
	e.resetStageTimeLocked()
	snap := e.snapshotLocked()
	e.mu.Unlock()
	e.emit(snap)
}

func (e *Engine) Restart() {
	e.mu.Lock()
	e.stopLocked()
	e.status = StatusWaitBegin
	e.stage = 1
	e.resetStageTimeLocked()
	snap := e.snapshotLocked()
	e.mu.Unlock()
	e.emit(snap)
}

func (e *Engine) Stop() {
	e.mu.Lock()
	e.stopLocked()
	e.mu.Unlock()
}

func (e *Engine) resetStageTimeLocked() {
	switch {
	case e.stage%2 == 1:
		e.totalSecs = e.durations.FocusMinutes * 60
	case e.stage == 8:
		e.totalSecs = e.durations.LongBreakMinutes * 60
	default:
		e.totalSecs = e.durations.ShortBreakMinutes * 60
	}
	if e.totalSecs <= 0 {
		e.totalSecs = 60
	}
	e.leftSeconds = e.totalSecs
	e.endAt = time.Time{}
}

func (e *Engine) updateLeftFromDeadlineLocked() {
	if e.endAt.IsZero() {
		return
	}
	rem := time.Until(e.endAt)
	if rem <= 0 {
		e.leftSeconds = 0
		return
	}
	e.leftSeconds = int(math.Ceil(rem.Seconds()))
	if e.leftSeconds > e.totalSecs {
		e.leftSeconds = e.totalSecs
	}
}

func (e *Engine) snapshotLocked() Snapshot {
	progress := 0.0
	if e.totalSecs > 0 {
		progress = float64(e.totalSecs-e.leftSeconds) / float64(e.totalSecs)
		if progress < 0 {
			progress = 0
		} else if progress > 1 {
			progress = 1
		}
	}
	return Snapshot{
		Status:       e.status,
		Stage:        e.stage,
		LeftSeconds:  e.leftSeconds,
		TotalSeconds: e.totalSecs,
		Progress:     progress,
	}
}

func (e *Engine) stopLocked() {
	if e.stopCh != nil {
		close(e.stopCh)
		e.stopCh = nil
	}
}

func (e *Engine) startTickerLocked() {
	e.stopLocked()
	e.status = StatusWork
	e.endAt = time.Now().Add(time.Duration(e.leftSeconds) * time.Second)
	ch := make(chan struct{})
	e.stopCh = ch
	go e.runTicker(ch)
}

func (e *Engine) runTicker(stopCh chan struct{}) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			e.mu.Lock()
			if e.stopCh != stopCh || e.status != StatusWork {
				e.mu.Unlock()
				return
			}
			prevLeft := e.leftSeconds
			e.updateLeftFromDeadlineLocked()
			if e.leftSeconds <= 0 {
				finishedFocus := e.stage%2 == 1
				durationMinutes := e.totalSecs / 60
				e.stopLocked()
				e.status = StatusWaitBegin
				if e.stage < 8 {
					e.stage++
				} else {
					e.stage = 1
				}
				e.resetStageTimeLocked()
				snap := e.snapshotLocked()
				e.mu.Unlock()
				e.emit(snap)
				if e.onFinish != nil {
					e.onFinish(finishedFocus, durationMinutes)
				}
				return
			}
			if e.leftSeconds == prevLeft {
				e.mu.Unlock()
				continue
			}
			snap := e.snapshotLocked()
			e.mu.Unlock()
			e.emit(snap)
		}
	}
}

func (e *Engine) emit(snap Snapshot) {
	if e.onChange != nil {
		e.onChange(snap)
	}
}
