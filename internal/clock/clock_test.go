package clock

import "testing"

func TestEngineStageFlow(t *testing.T) {
	eng := NewEngine(Durations{
		FocusMinutes:      25,
		ShortBreakMinutes: 5,
		LongBreakMinutes:  15,
	}, nil, nil)
	defer eng.Stop()

	snap := eng.Snapshot()
	if snap.Stage != 1 || !snap.IsFocus() || snap.TotalSeconds != 25*60 {
		t.Fatalf("unexpected initial snapshot: %+v", snap)
	}
	if snap.CycleText() != "1/4" {
		t.Fatalf("expected cycle 1/4, got %s", snap.CycleText())
	}

	eng.NextStage()
	snap = eng.Snapshot()
	if snap.Stage != 2 || snap.IsFocus() || snap.TotalSeconds != 5*60 {
		t.Fatalf("expected short break at stage 2, got %+v", snap)
	}

	for i := 2; i < 8; i++ {
		eng.NextStage()
	}
	snap = eng.Snapshot()
	if snap.Stage != 8 || snap.IsFocus() || snap.TotalSeconds != 15*60 {
		t.Fatalf("expected long break at stage 8, got %+v", snap)
	}
	if snap.CycleText() != "4/4" {
		t.Fatalf("expected cycle 4/4, got %s", snap.CycleText())
	}

	eng.NextStage()
	snap = eng.Snapshot()
	if snap.Stage != 1 {
		t.Fatalf("expected wrap to stage 1, got %d", snap.Stage)
	}
}

func TestSetDurationsPreservesActiveSession(t *testing.T) {
	eng := NewEngine(Durations{
		FocusMinutes:      25,
		ShortBreakMinutes: 5,
		LongBreakMinutes:  15,
	}, nil, nil)
	defer eng.Stop()

	// Idle update applies immediately.
	eng.SetDurations(Durations{
		FocusMinutes:      30,
		ShortBreakMinutes: 5,
		LongBreakMinutes:  15,
	})
	if got := eng.Snapshot().TotalSeconds; got != 30*60 {
		t.Fatalf("expected idle duration update to 30m, got %ds", got)
	}

	// Active/paused session should not be reset when durations change.
	eng.Switch() // start
	eng.Switch() // pause
	before := eng.Snapshot()
	eng.SetDurations(Durations{
		FocusMinutes:      40,
		ShortBreakMinutes: 10,
		LongBreakMinutes:  20,
	})
	after := eng.Snapshot()
	if after.Status != StatusPause || after.Stage != before.Stage || after.TotalSeconds != before.TotalSeconds {
		t.Fatalf("expected paused session preserved, before=%+v after=%+v", before, after)
	}
}
