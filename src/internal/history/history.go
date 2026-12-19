package history

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"vtb_asmr_tool/internal/pipeline"
)

// TaskRecord represents one completed pipeline execution in task history.
type TaskRecord struct {
	ID                string                `json:"id"`
	Trigger           string                `json:"trigger"` // "manual" | "scheduled"
	StartedAt         string                `json:"started_at"`
	FinishedAt        string                `json:"finished_at"`
	DurationMs        int64                 `json:"duration_ms"`
	Status            string                `json:"status"` // "success" | "partial" | "failed" | "cancelled"
	Targets           []string              `json:"targets"`
	Summary           string                `json:"summary"`
	Error             string                `json:"error,omitempty"`
	BatchName         string                `json:"batch_name,omitempty"`
	BatchRoot         string                `json:"batch_root,omitempty"`
	CrawledCount      int                   `json:"crawled_count"`
	TransferredCount  int                   `json:"transferred_count"`
	DecompressedCount int                   `json:"decompressed_count"`
	ArchivedCount     int                   `json:"archived_count"`
	FailedCount       int                   `json:"failed_count"`
	Stages            []pipeline.StageState `json:"stages"`
}

// TaskHistorySummary aggregates metrics across all stored task records.
type TaskHistorySummary struct {
	TotalRuns     int    `json:"total_runs"`
	SuccessRuns   int    `json:"success_runs"`
	PartialRuns   int    `json:"partial_runs"`
	FailedRuns    int    `json:"failed_runs"`
	CancelledRuns int    `json:"cancelled_runs"`
	TotalArchived int    `json:"total_archived"`
	TotalFailed   int    `json:"total_failed"`
	LastRunAt     string `json:"last_run_at,omitempty"`
}

// TaskHistoryResponse is returned by List() for UI rendering.
type TaskHistoryResponse struct {
	Records []TaskRecord       `json:"records"`
	Summary TaskHistorySummary `json:"summary"`
}

// Store manages atomic JSON persistence of pipeline TaskRecords.
type Store struct {
	mu      sync.Mutex
	path    string
	limit   int
	records []TaskRecord
}

// NewStore loads existing task history from path or initializes an empty store.
func NewStore(path string, limit int) *Store {
	if limit <= 0 {
		limit = 200
	}
	s := &Store{
		path:    path,
		limit:   limit,
		records: []TaskRecord{},
	}
	s.load()
	return s
}

// SetLimit updates the maximum number of retained records and trims if needed.
func (s *Store) SetLimit(limit int) error {
	if limit <= 0 {
		limit = 200
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limit = limit
	if len(s.records) > s.limit {
		s.records = s.records[:s.limit]
		return s.saveLocked()
	}
	return nil
}

// Add inserts a new task record at the front of the history and persists atomically.
func (s *Store) Add(rec TaskRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.Targets == nil {
		rec.Targets = []string{}
	}
	if rec.Stages == nil {
		rec.Stages = []pipeline.StageState{}
	}
	s.records = append([]TaskRecord{rec}, s.records...)
	if len(s.records) > s.limit {
		s.records = s.records[:s.limit]
	}
	return s.saveLocked()
}

// List returns a copy of all stored records and computed summary statistics.
func (s *Store) List() TaskHistoryResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	records := make([]TaskRecord, len(s.records))
	var summary TaskHistorySummary
	summary.TotalRuns = len(s.records)

	for i, r := range s.records {
		cp := r
		cp.Targets = append([]string{}, r.Targets...)
		cp.Stages = append([]pipeline.StageState{}, r.Stages...)
		records[i] = cp

		switch r.Status {
		case "success":
			summary.SuccessRuns++
		case "partial":
			summary.PartialRuns++
		case "failed":
			summary.FailedRuns++
		case "cancelled":
			summary.CancelledRuns++
		}
		summary.TotalArchived += r.ArchivedCount
		summary.TotalFailed += r.FailedCount
		if i == 0 {
			if r.FinishedAt != "" {
				summary.LastRunAt = r.FinishedAt
			} else {
				summary.LastRunAt = r.StartedAt
			}
		}
	}

	return TaskHistoryResponse{
		Records: records,
		Summary: summary,
	}
}

// Delete removes a single record by ID.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, r := range s.records {
		if r.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("task history record not found")
	}
	s.records = append(s.records[:idx], s.records[idx+1:]...)
	return s.saveLocked()
}

// Clear removes all task history records.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = []TaskRecord{}
	return s.saveLocked()
}

func (s *Store) load() {
	if s.path == "" {
		return
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var records []TaskRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return
	}
	if len(records) > s.limit {
		records = records[:s.limit]
	}
	s.records = records
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.records, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
