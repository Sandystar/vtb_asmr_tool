package history

import (
	"path/filepath"
	"testing"

	"vtb_asmr_tool/internal/pipeline"
)

func TestStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "task_history.json")

	store := NewStore(path, 3)
	if got := store.List(); len(got.Records) != 0 || got.Summary.TotalRuns != 0 {
		t.Fatalf("expected empty store, got %+v", got)
	}

	records := []TaskRecord{
		{
			ID:            "run-1",
			Trigger:       "manual",
			StartedAt:     "2026-12-19T10:00:00Z",
			FinishedAt:    "2026-12-19T10:01:00Z",
			DurationMs:    60000,
			Status:        "success",
			Targets:       []string{"vtbA"},
			ArchivedCount: 4,
			Stages:        []pipeline.StageState{{ID: "crawl", Name: "Crawl", Status: pipeline.StageSuccess}},
		},
		{
			ID:            "run-2",
			Trigger:       "scheduled",
			StartedAt:     "2026-12-19T11:00:00Z",
			FinishedAt:    "2026-12-19T11:02:00Z",
			DurationMs:    120000,
			Status:        "partial",
			Targets:       []string{"vtbB"},
			ArchivedCount: 2,
			FailedCount:   1,
		},
		{
			ID:          "run-3",
			Trigger:     "manual",
			StartedAt:   "2026-12-19T12:00:00Z",
			FinishedAt:  "2026-12-19T12:00:30Z",
			DurationMs:  30000,
			Status:      "failed",
			FailedCount: 2,
		},
		{
			ID:         "run-4",
			Trigger:    "manual",
			StartedAt:  "2026-12-19T13:00:00Z",
			FinishedAt: "2026-12-19T13:00:10Z",
			DurationMs: 10000,
			Status:     "cancelled",
		},
	}

	for _, rec := range records {
		if err := store.Add(rec); err != nil {
			t.Fatalf("Add(%s) failed: %v", rec.ID, err)
		}
	}

	// Limit is 3, so run-1 should be evicted and newest-first order is run-4, run-3, run-2.
	resp := store.List()
	if len(resp.Records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(resp.Records))
	}
	if resp.Records[0].ID != "run-4" || resp.Records[2].ID != "run-2" {
		t.Fatalf("unexpected record order: %+v", resp.Records)
	}
	if resp.Summary.TotalRuns != 3 || resp.Summary.PartialRuns != 1 || resp.Summary.FailedRuns != 1 || resp.Summary.CancelledRuns != 1 {
		t.Fatalf("unexpected summary: %+v", resp.Summary)
	}
	if resp.Summary.TotalArchived != 2 || resp.Summary.TotalFailed != 3 || resp.Summary.LastRunAt != "2026-12-19T13:00:10Z" {
		t.Fatalf("unexpected summary totals: %+v", resp.Summary)
	}

	// Reload from disk and verify persistence.
	reloaded := NewStore(path, 3)
	if len(reloaded.List().Records) != 3 {
		t.Fatalf("expected 3 reloaded records, got %d", len(reloaded.List().Records))
	}

	if err := reloaded.SetLimit(2); err != nil {
		t.Fatalf("SetLimit failed: %v", err)
	}
	if len(reloaded.List().Records) != 2 {
		t.Fatalf("expected 2 records after SetLimit(2), got %d", len(reloaded.List().Records))
	}

	if err := reloaded.Delete("run-4"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if err := reloaded.Delete("missing"); err == nil {
		t.Fatalf("expected error deleting non-existent record")
	}
	if len(reloaded.List().Records) != 1 || reloaded.List().Records[0].ID != "run-3" {
		t.Fatalf("unexpected records after delete: %+v", reloaded.List().Records)
	}

	if err := reloaded.Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if len(reloaded.List().Records) != 0 {
		t.Fatalf("expected 0 records after Clear")
	}
}
