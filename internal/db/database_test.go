package db

import "testing"

func TestDatabaseCRUDAndDateRange(t *testing.T) {
	database, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer database.Close()

	if err := database.Add(AddTimelineLog{
		Content:    "morning focus",
		TimeSpan:   25,
		SyncStatus: SyncStatusPending,
		CreatedAt:  "2026-12-21 09:00:00",
	}); err != nil {
		t.Fatalf("Add 1 failed: %v", err)
	}
	if err := database.Add(AddTimelineLog{
		Content:    "next day focus",
		TimeSpan:   30,
		SyncStatus: SyncStatusPending,
		CreatedAt:  "2026-12-22 00:05:00",
	}); err != nil {
		t.Fatalf("Add 2 failed: %v", err)
	}

	logs, err := database.GetByDate("2026-12-21")
	if err != nil {
		t.Fatalf("GetByDate failed: %v", err)
	}
	if len(logs) != 1 || logs[0].Content != "morning focus" {
		t.Fatalf("unexpected logs for 2026-12-21: %+v", logs)
	}

	unsynced, err := database.GetUnsynced()
	if err != nil {
		t.Fatalf("GetUnsynced failed: %v", err)
	}
	if len(unsynced) != 2 {
		t.Fatalf("expected 2 unsynced logs, got %d", len(unsynced))
	}

	if err := database.MarkSynced(logs[0].ID, 99); err != nil {
		t.Fatalf("MarkSynced failed: %v", err)
	}
	unsynced, err = database.GetUnsynced()
	if err != nil {
		t.Fatalf("GetUnsynced after mark failed: %v", err)
	}
	if len(unsynced) != 1 {
		t.Fatalf("expected 1 unsynced log after mark, got %d", len(unsynced))
	}

	if err := database.Delete(unsynced[0].ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	remaining, err := database.GetLatest()
	if err != nil {
		t.Fatalf("GetLatest failed: %v", err)
	}
	if len(remaining) != 1 || remaining[0].ServerID != 99 {
		t.Fatalf("expected only synced log remaining, got %+v", remaining)
	}

	if err := database.ClearAll(); err != nil {
		t.Fatalf("ClearAll failed: %v", err)
	}
	remaining, err = database.GetLatest()
	if err != nil {
		t.Fatalf("GetLatest after clear failed: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected empty table after ClearAll, got %d", len(remaining))
	}
}
