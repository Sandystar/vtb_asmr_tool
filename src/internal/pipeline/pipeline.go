package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"vtb_asmr_tool/internal/config"
	"vtb_asmr_tool/internal/decompress"
	"vtb_asmr_tool/internal/fnos"
	"vtb_asmr_tool/internal/gitsync"
	"vtb_asmr_tool/internal/scraper"
	"vtb_asmr_tool/internal/webdav"
)

type StageStatus string

const (
	StagePending StageStatus = "pending"
	StageRunning StageStatus = "running"
	StageSuccess StageStatus = "success"
	StageSkipped StageStatus = "skipped"
	StageWarning StageStatus = "warning"
	StageFailed  StageStatus = "failed"
)

type StageState struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Status     StageStatus `json:"status"`
	Message    string      `json:"message"`
	StartedAt  string      `json:"started_at,omitempty"`
	FinishedAt string      `json:"finished_at,omitempty"`
	DurationMs int64       `json:"duration_ms,omitempty"`
}

type RunRequest struct {
	Trigger          string   `json:"trigger"`
	TagNames         []string `json:"tag_names,omitempty"`
	RunGitPull       bool     `json:"run_git_pull"`
	RunCrawl         bool     `json:"run_crawl"`
	RunTransfer      bool     `json:"run_transfer"`
	RunWaitDownload  bool     `json:"run_wait_download"`
	RunDecompress    bool     `json:"run_decompress"`
	RunWebDAVArchive bool     `json:"run_webdav_archive"`
	RunGitPush       bool     `json:"run_git_push"`
}

type RunState struct {
	Running     bool         `json:"running"`
	RunID       string       `json:"run_id"`
	Trigger     string       `json:"trigger"`
	StartedAt   string       `json:"started_at,omitempty"`
	FinishedAt  string       `json:"finished_at,omitempty"`
	BatchName   string       `json:"batch_name,omitempty"`
	BatchRoot   string       `json:"batch_root,omitempty"`
	LogFilePath string       `json:"log_file_path,omitempty"`
	Summary     string       `json:"summary"`
	Error       string       `json:"error,omitempty"`
	Stages      []StageState `json:"stages"`
}

type RunMetrics struct {
	Targets           []string `json:"targets"`
	CrawledCount      int      `json:"crawled_count"`
	TransferredCount  int      `json:"transferred_count"`
	DecompressedCount int      `json:"decompressed_count"`
	ArchivedCount     int      `json:"archived_count"`
	FailedCount       int      `json:"failed_count"`
	Cancelled         bool     `json:"cancelled"`
}

type Orchestrator struct {
	cfgMgr     *config.Manager
	log        *slog.Logger
	reportsDir string

	mu         sync.RWMutex
	state      RunState
	cancel     context.CancelFunc
	onState    func(RunState)
	onComplete func(RunState, RunMetrics)
}

func NewOrchestrator(cfgMgr *config.Manager, log *slog.Logger, reportsDir string) *Orchestrator {
	return &Orchestrator{
		cfgMgr:     cfgMgr,
		log:        log,
		reportsDir: reportsDir,
		state: RunState{
			Stages: defaultStages(),
		},
	}
}

func (o *Orchestrator) SetCallbacks(onState func(RunState), onComplete func(RunState, RunMetrics)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.onState = onState
	o.onComplete = onComplete
}

func (o *Orchestrator) emitState(snapshot RunState) {
	o.mu.RLock()
	cb := o.onState
	o.mu.RUnlock()
	if cb != nil {
		cb(snapshot)
	}
}

func defaultStages() []StageState {
	return []StageState{
		{ID: "git_pull", Name: "Git Pull", Status: StagePending},
		{ID: "crawl", Name: "Crawl", Status: StagePending},
		{ID: "fnos_auth", Name: "FNOS Auth", Status: StagePending},
		{ID: "transfer", Name: "Transfer & Download", Status: StagePending},
		{ID: "wait_download", Name: "Wait Download", Status: StagePending},
		{ID: "decompress", Name: "Decompress", Status: StagePending},
		{ID: "webdav_archive", Name: "WebDAV Archive", Status: StagePending},
		{ID: "git_push", Name: "Git Push", Status: StagePending},
	}
}

func (o *Orchestrator) State() RunState {
	o.mu.RLock()
	defer o.mu.RUnlock()
	cp := o.state
	cp.Stages = append([]StageState(nil), o.state.Stages...)
	return cp
}

func (o *Orchestrator) IsRunning() bool {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.state.Running
}

func (o *Orchestrator) Cancel() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.state.Running || o.cancel == nil {
		return false
	}
	o.cancel()
	o.log.Warn("Pipeline cancellation requested", "stage", "pipeline")
	return true
}

func (o *Orchestrator) Start(req RunRequest) (RunState, error) {
	o.mu.Lock()
	if o.state.Running {
		o.mu.Unlock()
		return o.State(), errors.New("流水线正在运行中，请等待当前任务完成或手动取消")
	}
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	runID := now.Format("20060102-150405")
	if req.Trigger == "" {
		req.Trigger = "manual"
	}
	o.cancel = cancel
	o.state = RunState{
		Running:   true,
		RunID:     runID,
		Trigger:   req.Trigger,
		StartedAt: now.Format("2006-01-02 15:04:05"),
		Summary:   "流水线运行中...",
		Stages:    defaultStages(),
	}
	snapshot := o.state
	snapshot.Stages = append([]StageState(nil), o.state.Stages...)
	o.mu.Unlock()

	o.emitState(snapshot)
	go o.execute(ctx, req)
	return snapshot, nil
}

func (o *Orchestrator) execute(ctx context.Context, req RunRequest) {
	cfg := o.cfgMgr.Get()
	metrics := RunMetrics{
		Targets: []string{},
	}
	for _, t := range filterTargets(cfg.VtbTargets, req.TagNames) {
		metrics.Targets = append(metrics.Targets, t.Name)
	}

	defer func() {
		o.mu.Lock()
		o.state.Running = false
		o.state.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		if o.cancel != nil {
			o.cancel()
			o.cancel = nil
		}
		finalState := o.state
		finalState.Stages = append([]StageState(nil), o.state.Stages...)
		onComplete := o.onComplete
		o.mu.Unlock()

		o.saveReport(finalState)
		o.emitState(finalState)
		if onComplete != nil {
			onComplete(finalState, metrics)
		}
		o.log.Info("Pipeline finished", "stage", "pipeline", "run_id", finalState.RunID, "summary", finalState.Summary)
	}()

	workDir := gitsync.ResolveWorkDir(cfg.GitSync)
	_ = gitsync.EnsureWorkLayout(workDir)

	var crawledRecords []scraper.LogRecord
	var batchName string
	var batchLocalDir string
	var fnosClient *fnos.Client
	var extraPasswords []string

	// Stage 1: Git Pull
	if req.RunGitPull && cfg.GitSync.Enabled {
		o.runStage("git_pull", func() (StageStatus, string) {
			res, err := gitsync.Pull(ctx, cfg.GitSync, cfg.ProxyURL)
			if err != nil {
				return StageWarning, fmt.Sprintf("Git Pull 失败（继续执行）: %v", err)
			}
			return StageSuccess, res.Message
		})
	} else {
		o.skipStage("git_pull", "已跳过")
	}

	if ctx.Err() != nil {
		metrics.Cancelled = true
		o.finishCancelled()
		return
	}

	// Stage 2: Crawl
	if req.RunCrawl {
		o.runStage("crawl", func() (StageStatus, string) {
			sc, err := scraper.NewClient(cfg.Site, cfg.ProxyURL)
			if err != nil {
				return StageFailed, err.Error()
			}
			targets := filterTargets(cfg.VtbTargets, req.TagNames)
			if len(targets) == 0 {
				return StageSkipped, "没有已启用的主播抓取目标"
			}
			batchRes, err := sc.CrawlTargets(ctx, targets, workDir, func(tag, msg string) {
				o.log.Info(msg, "stage", "crawl", "tag", tag)
			})
			// Persist refreshed cookie if updated
			if ck := sc.CookieHeader(); ck != "" && ck != cfg.Site.CookieHeader {
				_, _ = o.cfgMgr.Mutate(func(c *config.AppConfig) {
					c.Site.CookieHeader = ck
				})
			}
			if err != nil {
				return StageFailed, err.Error()
			}
			crawledRecords = batchRes.Records
			metrics.CrawledCount = batchRes.TotalSaved
			metrics.FailedCount += len(batchRes.FailedTags)
			for _, rec := range crawledRecords {
				if rec.ArchivePassword != "" {
					extraPasswords = append(extraPasswords, rec.ArchivePassword)
				}
			}
			o.mu.Lock()
			o.state.LogFilePath = batchRes.LogFilePath
			o.mu.Unlock()

			msg := fmt.Sprintf("抓取完成：新增 %d 条，失败主播 %d 个 (stopped=%s)",
				batchRes.TotalSaved, len(batchRes.FailedTags), batchRes.StoppedReason)
			if batchRes.StoppedReason == "daily_limit_reached" || len(batchRes.FailedTags) > 0 {
				return StageWarning, msg
			}
			return StageSuccess, msg
		})
	} else {
		o.skipStage("crawl", "已跳过")
	}

	if ctx.Err() != nil {
		metrics.Cancelled = true
		o.finishCancelled()
		return
	}

	// Stage 3: FNOS Auth (only needed if transfer or wait_download is enabled)
	needFnos := (req.RunTransfer && len(crawledRecords) > 0) || (req.RunTransfer && !req.RunCrawl)
	if needFnos {
		o.runStage("fnos_auth", func() (StageStatus, string) {
			cfg = o.cfgMgr.Get()
			client := fnos.NewClient(cfg.Fnos, cfg.ProxyURL)
			authRes, refreshed, err := client.EnsureAuth(ctx)
			if err != nil {
				return StageFailed, err.Error()
			}
			fnosClient = client
			if refreshed {
				_, _ = o.cfgMgr.Mutate(func(c *config.AppConfig) {
					c.Fnos.Cookie = authRes.Cookie
					if authRes.DeviceID != "" {
						c.Fnos.DeviceID = authRes.DeviceID
					}
					if authRes.AppID != "" {
						c.Fnos.AppID = authRes.AppID
					}
				})
				return StageSuccess, "FNOS 纯 Go 认证刷新成功 (device=" + authRes.DeviceID + ")"
			}
			return StageSuccess, "FNOS 认证复用有效"
		})
	} else {
		o.skipStage("fnos_auth", "无待转存资源，跳过认证")
	}

	if ctx.Err() != nil {
		metrics.Cancelled = true
		o.finishCancelled()
		return
	}

	// Stage 4: Transfer & Submit NAS Download
	downloadSubmitted := false
	if req.RunTransfer && len(crawledRecords) > 0 && fnosClient != nil {
		o.runStage("transfer", func() (StageStatus, string) {
			cfg = o.cfgMgr.Get()
			batchName = time.Now().Format("2006-01-02 15-04-05") + "-" + o.state.RunID[len(o.state.RunID)-6:]
			batchRoot := fnos.NormalizeNetdiskPath(cfg.Fnos.TransferRootDir + "/" + batchName)
			o.mu.Lock()
			o.state.BatchName = batchName
			o.state.BatchRoot = batchRoot
			o.mu.Unlock()

			var transferredPaths []string
			var failedCount int
			created := make(map[string]bool)

			for _, rec := range crawledRecords {
				if ctx.Err() != nil {
					break
				}
				stem := strings.TrimSuffix(filepath.Base(rec.SavedDetailFilePath), filepath.Ext(rec.SavedDetailFilePath))
				if stem == "" {
					stem = "item"
				}
				pubDate := rec.PublishedAt
				if pubDate == "" {
					pubDate = time.Now().Format("2006-01-02")
				}
				targetPath := fnos.NormalizeNetdiskPath(strings.Join([]string{
					batchRoot,
					fnos.SafeSegment(rec.TagName),
					fnos.SafeSegment(stem),
					fnos.SafeSegment(pubDate),
				}, "/"))

				for _, dl := range rec.DownloadLinks {
					if !created[targetPath] {
						if err := fnosClient.CreateFolder(ctx, targetPath); err != nil {
							o.log.Warn("Create netdisk folder warning", "stage", "transfer", "path", targetPath, "err", err)
						}
						created[targetPath] = true
					}
					if err := fnosClient.TransferShareAll(ctx, dl.LinkURL, targetPath); err != nil {
						failedCount++
						o.log.Error("Transfer share failed", "stage", "transfer", "url", dl.LinkURL, "err", err)
						continue
					}
					transferredPaths = append(transferredPaths, targetPath)
					o.log.Info("Transferred share", "stage", "transfer", "target", targetPath)
				}
			}

			metrics.TransferredCount = len(transferredPaths)
			metrics.FailedCount += failedCount
			if len(transferredPaths) == 0 {
				return StageFailed, fmt.Sprintf("转存全部失败 (%d 条)", failedCount)
			}

			submitPaths := []string{batchRoot}
			if failedCount > 0 {
				submitPaths = transferredPaths
			}
			if err := fnosClient.DownloadByPaths(ctx, cfg.Fnos.NasDownloadDir, submitPaths); err != nil {
				return StageWarning, fmt.Sprintf("已转存 %d 条，但提交 NAS 下载失败: %v", len(transferredPaths), err)
			}
			downloadSubmitted = true
			batchLocalDir = filepath.Join(config.ResolvePath(cfg.Fnos.LocalDownloadDir), batchName)
			if failedCount > 0 {
				return StageWarning, fmt.Sprintf("已转存 %d 条（失败 %d 条）并提交 NAS 下载", len(transferredPaths), failedCount)
			}
			return StageSuccess, fmt.Sprintf("已转存 %d 条并提交 NAS 下载: %s", len(transferredPaths), batchRoot)
		})
	} else {
		o.skipStage("transfer", "无新增待转存资源")
	}

	if ctx.Err() != nil {
		metrics.Cancelled = true
		o.finishCancelled()
		return
	}

	// Stage 5: Wait for NAS Download Completion
	if req.RunWaitDownload && downloadSubmitted && fnosClient != nil {
		o.runStage("wait_download", func() (StageStatus, string) {
			cfg = o.cfgMgr.Get()
			interval := time.Duration(cfg.Fnos.PollIntervalSec) * time.Second
			if interval < 3*time.Second {
				interval = 10 * time.Second
			}
			timeout := time.Duration(cfg.Fnos.DownloadTimeoutMinutes) * time.Minute
			if timeout <= 0 {
				timeout = 240 * time.Minute
			}
			deadline := time.Now().Add(timeout)

			// Give NAS 5 seconds to register the task in fileTask/list
			select {
			case <-time.After(5 * time.Second):
			case <-ctx.Done():
				return StageWarning, "等待下载已取消"
			}

			for time.Now().Before(deadline) {
				if ctx.Err() != nil {
					return StageWarning, "等待下载已取消"
				}
				runningTasks, err := fnosClient.ListRunningDownloadTasks(ctx)
				if err != nil {
					o.log.Warn("Poll fileTask/list failed", "stage", "wait_download", "err", err)
				} else {
					active := 0
					failed := 0
					paused := 0
					for _, t := range runningTasks {
						switch t.Status {
						case "failed":
							failed++
						case "paused":
							paused++
						case "completed":
							// ignore
						default:
							// pending, waiting, downloading
							active++
						}
					}
					o.log.Info("Polling NAS download", "stage", "wait_download", "active", active, "paused", paused, "failed", failed)
					if active == 0 {
						if failed > 0 {
							return StageWarning, fmt.Sprintf("下载结束但存在 %d 个失败任务，将继续处理已完成文件", failed)
						}
						return StageSuccess, "NAS 百度网盘下载任务已全部完成"
					}
				}
				select {
				case <-time.After(interval):
				case <-ctx.Done():
					return StageWarning, "等待下载已取消"
				}
			}
			return StageWarning, "等待下载超时，将尝试解压已落盘的文件"
		})
	} else {
		o.skipStage("wait_download", "无需等待下载")
	}

	if ctx.Err() != nil {
		metrics.Cancelled = true
		o.finishCancelled()
		return
	}

	// Stage 6: Pure-Go Decompress
	if req.RunDecompress {
		o.runStage("decompress", func() (StageStatus, string) {
			cfg = o.cfgMgr.Get()
			localRoot := config.ResolvePath(cfg.Fnos.LocalDownloadDir)
			sourceDir := batchLocalDir
			if sourceDir == "" {
				sourceDir = localRoot
			} else if _, err := os.Stat(sourceDir); err != nil && localRoot != "" {
				// Fall back to local_download_dir if NAS downloaded directly without batch wrapper folder
				sourceDir = localRoot
			}
			outDir := config.ResolvePath(cfg.Decompress.OutputDir)
			if sourceDir == "" || outDir == "" {
				return StageSkipped, "未配置本地下载目录或解压输出目录"
			}
			if _, err := os.Stat(sourceDir); err != nil {
				return StageSkipped, fmt.Sprintf("下载目录不可访问或不存在 (%s)", sourceDir)
			}

			pwds := append([]string(nil), extraPasswords...)
			pwds = append(pwds, cfg.Decompress.DefaultPasswords...)

			res, err := decompress.Run(ctx, sourceDir, outDir, decompress.Options{
				Passwords:            pwds,
				MaxDepth:             cfg.Decompress.MaxDepth,
				SkipExistingSameSize: cfg.Decompress.SkipExistingSameSize,
				OnProgress: func(msg string) {
					o.log.Info(msg, "stage", "decompress")
				},
			})
			if err != nil {
				return StageFailed, err.Error()
			}
			metrics.DecompressedCount = res.SuccessCount
			metrics.FailedCount += res.FailedCount
			if res.ProcessedCount == 0 {
				return StageSkipped, "未发现待解压的压缩包"
			}
			if res.FailedCount > 0 {
				return StageWarning, res.Summary
			}
			return StageSuccess, res.Summary
		})
	} else {
		o.skipStage("decompress", "已跳过")
	}

	if ctx.Err() != nil {
		metrics.Cancelled = true
		o.finishCancelled()
		return
	}

	// Stage 7: WebDAV Archive (skip gracefully if unreachable!)
	if req.RunWebDAVArchive && cfg.WebDAV.Enabled {
		o.runStage("webdav_archive", func() (StageStatus, string) {
			cfg = o.cfgMgr.Get()
			outDir := config.ResolvePath(cfg.Decompress.OutputDir)
			davClient := webdav.NewClient(cfg.WebDAV)
			res, err := davClient.ArchiveDirectory(ctx, outDir, cfg.Decompress.CleanupAfterArchive, func(msg string) {
				o.log.Info(msg, "stage", "webdav_archive")
			})
			if err != nil {
				return StageWarning, fmt.Sprintf("WebDAV 归档异常: %v", err)
			}
			if res.Skipped {
				return StageSkipped, res.Summary
			}
			metrics.ArchivedCount = res.UploadedFiles
			metrics.FailedCount += res.FailedFiles
			if cfg.Decompress.CleanupAfterArchive && res.FailedFiles == 0 {
				downloadRoot := config.ResolvePath(cfg.Fnos.LocalDownloadDir)
				removed, cleanErr := decompress.CleanupDecompressed(downloadRoot)
				if cleanErr != nil {
					o.log.Warn("Failed to clean up decompressed download dirs", "stage", "webdav_archive", "dir", downloadRoot, "err", cleanErr)
				} else if removed > 0 {
					o.log.Info("Cleaned up decompressed download dirs after WebDAV archive", "stage", "webdav_archive", "removed_dirs", removed)
				}
			}
			if res.FailedFiles > 0 {
				return StageWarning, res.Summary
			}
			return StageSuccess, res.Summary
		})
	} else {
		o.skipStage("webdav_archive", "已跳过")
	}

	if ctx.Err() != nil {
		metrics.Cancelled = true
		o.finishCancelled()
		return
	}

	// Stage 8: Git Commit & Push (runs even if WebDAV was skipped!)
	if req.RunGitPush && cfg.GitSync.Enabled {
		o.runStage("git_push", func() (StageStatus, string) {
			msg := fmt.Sprintf("chore: pipeline sync %s (%d records)", o.state.RunID, len(crawledRecords))
			res, err := gitsync.CommitAndPush(ctx, cfg.GitSync, cfg.ProxyURL, msg)
			if err != nil {
				return StageFailed, err.Error()
			}
			return StageSuccess, res.Message
		})
	} else {
		o.skipStage("git_push", "已跳过")
	}

	// Build overall summary
	o.mu.Lock()
	var failed, warned, skipped int
	for _, st := range o.state.Stages {
		switch st.Status {
		case StageFailed:
			failed++
		case StageWarning:
			warned++
		case StageSkipped:
			skipped++
		}
	}
	o.state.Summary = fmt.Sprintf("流水线执行完成（失败 %d，警告 %d，跳过 %d）", failed, warned, skipped)
	o.mu.Unlock()
}

func (o *Orchestrator) runStage(stageID string, fn func() (StageStatus, string)) {
	start := time.Now()
	o.updateStage(stageID, StageRunning, "执行中...", start.Format("15:04:05"), "", 0)
	o.log.Info("Stage started", "stage", stageID)
	status, msg := fn()
	end := time.Now()
	o.updateStage(stageID, status, msg, start.Format("15:04:05"), end.Format("15:04:05"), end.Sub(start).Milliseconds())
	o.log.Info("Stage finished", "stage", stageID, "status", status, "msg", msg)
}

func (o *Orchestrator) skipStage(stageID, reason string) {
	o.updateStage(stageID, StageSkipped, reason, "", "", 0)
}

func (o *Orchestrator) updateStage(stageID string, status StageStatus, msg, startAt, endAt string, durMs int64) {
	o.mu.Lock()
	for i := range o.state.Stages {
		if o.state.Stages[i].ID == stageID {
			o.state.Stages[i].Status = status
			o.state.Stages[i].Message = msg
			if startAt != "" {
				o.state.Stages[i].StartedAt = startAt
			}
			if endAt != "" {
				o.state.Stages[i].FinishedAt = endAt
			}
			o.state.Stages[i].DurationMs = durMs
			break
		}
	}
	snapshot := o.state
	snapshot.Stages = append([]StageState(nil), o.state.Stages...)
	o.mu.Unlock()
	o.emitState(snapshot)
}

func (o *Orchestrator) finishCancelled() {
	o.mu.Lock()
	o.state.Summary = "流水线已手动取消"
	snapshot := o.state
	snapshot.Stages = append([]StageState(nil), o.state.Stages...)
	o.mu.Unlock()
	o.emitState(snapshot)
}

func (o *Orchestrator) saveReport(st RunState) {
	if o.reportsDir == "" || st.RunID == "" {
		return
	}
	_ = os.MkdirAll(o.reportsDir, 0o755)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(o.reportsDir, st.RunID+".json"), b, 0o644)
}

func (o *Orchestrator) ListReports(limit int) []RunState {
	entries, err := os.ReadDir(o.reportsDir)
	if err != nil {
		return []RunState{}
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	if limit > 0 && len(names) > limit {
		names = names[:limit]
	}
	out := make([]RunState, 0, len(names))
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(o.reportsDir, n))
		if err != nil {
			continue
		}
		var st RunState
		if json.Unmarshal(b, &st) == nil {
			out = append(out, st)
		}
	}
	return out
}

func filterTargets(all []config.VtbTarget, names []string) []config.VtbTarget {
	if len(names) == 0 {
		var out []config.VtbTarget
		for _, t := range all {
			if t.Enabled {
				out = append(out, t)
			}
		}
		return out
	}
	wanted := make(map[string]bool, len(names))
	for _, n := range names {
		wanted[n] = true
	}
	var out []config.VtbTarget
	for _, t := range all {
		if wanted[t.Name] {
			cp := t
			cp.Enabled = true
			out = append(out, cp)
		}
	}
	return out
}
