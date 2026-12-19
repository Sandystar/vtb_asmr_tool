package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"vtb_asmr_tool/internal/config"
	"vtb_asmr_tool/internal/decompress"
	"vtb_asmr_tool/internal/fnos"
	"vtb_asmr_tool/internal/gitsync"
	"vtb_asmr_tool/internal/history"
	"vtb_asmr_tool/internal/logger"
	"vtb_asmr_tool/internal/pipeline"
	"vtb_asmr_tool/internal/scraper"
	"vtb_asmr_tool/internal/version"
	"vtb_asmr_tool/internal/webdav"
)

var standardCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

type SystemInfo struct {
	AppName     string `json:"app_name"`
	DisplayName string `json:"display_name"`
	Version     string `json:"version"`
	Mode        string `json:"mode"` // "desktop" | "server"
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	DataDir     string `json:"data_dir"`
	ConfigPath  string `json:"config_path"`
	LogsDir     string `json:"logs_dir"`
}

type ActionResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

type SchedulerStatus struct {
	Enabled     bool   `json:"enabled"`
	Mode        string `json:"mode"`
	CronSpec    string `json:"cron_spec"`
	NextRunAt   string `json:"next_run_at"`
	LastRunAt   string `json:"last_run_at"`
	LastResult  string `json:"last_result"`
	LastSummary string `json:"last_summary"`
	ConfigError string `json:"config_error"`
}

type CronValidationResult struct {
	Valid    bool     `json:"valid"`
	CronSpec string   `json:"cron_spec"`
	NextRuns []string `json:"next_runs"`
	Error    string   `json:"error,omitempty"`
}

type StatusResponse struct {
	Pipeline  pipeline.RunState `json:"pipeline"`
	Logs      []logger.LogEntry `json:"logs"`
	Scheduler SchedulerStatus   `json:"scheduler"`
}

type TargetWithStats struct {
	config.VtbTarget
	ArchivedCount int `json:"archived_count"`
}

type FnosStatus struct {
	Configured bool   `json:"configured"`
	HasCookie  bool   `json:"has_cookie"`
	DeviceID   string `json:"device_id"`
	BaseURL    string `json:"base_url"`
	Message    string `json:"message"`
}

type PendingWebDAVSummary struct {
	OutputDir  string               `json:"output_dir"`
	TotalFiles int                  `json:"total_files"`
	TotalBytes int64                `json:"total_bytes"`
	Files      []webdav.PendingFile `json:"files"`
}

type TransferResult struct {
	BatchRoot         string   `json:"batch_root"`
	TransferredCount  int      `json:"transferred_count"`
	FailedCount       int      `json:"failed_count"`
	DownloadSubmitted bool     `json:"download_submitted"`
	Errors            []string `json:"errors,omitempty"`
	Summary           string   `json:"summary"`
}

type AppService struct {
	mode    string
	dataDir string
	cfgMgr  *config.Manager
	logHub  *logger.Hub
	log     *slog.Logger
	orch    *pipeline.Orchestrator
	history *history.Store

	subMu       sync.Mutex
	subscribers map[int]chan map[string]any
	nextSubID   int

	cronMu      sync.Mutex
	cronEngine  *cron.Cron
	cronEntryID cron.EntryID
	schedCfg    config.SchedulerConfig
	lastRunAt   time.Time
	lastResult  string
	lastSummary string
	schedErr    string
}

func NewAppService(mode string, cfgMgr *config.Manager, logHub *logger.Hub) *AppService {
	log := logHub.Logger()
	dataDir := config.GetPortableDataDir()
	cfg := cfgMgr.Get()
	orch := pipeline.NewOrchestrator(cfgMgr, log, config.GetReportsDir())
	hist := history.NewStore(config.GetTaskHistoryPath(), cfg.TaskHistoryLimit)

	s := &AppService{
		mode:        mode,
		dataDir:     dataDir,
		cfgMgr:      cfgMgr,
		logHub:      logHub,
		log:         log,
		orch:        orch,
		history:     hist,
		subscribers: make(map[int]chan map[string]any),
	}

	logHub.SetOnLog(func(entry logger.LogEntry) {
		s.emit(map[string]any{
			"type":  "log",
			"entry": entry,
		})
	})

	orch.SetCallbacks(
		func(state pipeline.RunState) {
			s.emit(map[string]any{
				"type":  "pipeline_state",
				"state": state,
			})
		},
		func(finalState pipeline.RunState, metrics pipeline.RunMetrics) {
			rec := buildTaskRecord(finalState, metrics)
			if err := s.history.Add(rec); err != nil {
				s.log.Warn("failed to persist task history", "component", "history", "err", err)
			}
			s.emit(map[string]any{
				"type": "task_history_updated",
			})

			if finalState.Trigger == "scheduled" {
				s.recordSchedulerRun(rec.Status, finalState.Summary)
				s.emit(map[string]any{
					"type":      "scheduler_updated",
					"scheduler": s.GetSchedulerStatus(),
				})
			}
		},
	)

	s.reloadScheduler()
	return s
}

func (s *AppService) Close() {
	s.logHub.SetOnLog(nil)
	s.cronMu.Lock()
	if s.cronEngine != nil {
		ctx := s.cronEngine.Stop()
		<-ctx.Done()
		s.cronEngine = nil
		s.cronEntryID = 0
	}
	s.cronMu.Unlock()
}

func (s *AppService) LogHub() *logger.Hub {
	return s.logHub
}

func (s *AppService) Subscribe() (int, <-chan map[string]any) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	id := s.nextSubID
	s.nextSubID++
	ch := make(chan map[string]any, 128)
	s.subscribers[id] = ch
	return id, ch
}

func (s *AppService) Unsubscribe(id int) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	if ch, ok := s.subscribers[id]; ok {
		delete(s.subscribers, id)
		close(ch)
	}
}

func (s *AppService) emit(payload map[string]any) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for _, ch := range s.subscribers {
		select {
		case ch <- payload:
		default:
		}
	}
}

func buildCronSpec(cfg config.SchedulerConfig) (string, cron.Schedule, error) {
	var spec string
	switch cfg.Mode {
	case "daily":
		parts := strings.Split(strings.TrimSpace(cfg.DailyTime), ":")
		if len(parts) != 2 {
			return "", nil, fmt.Errorf("daily_time must use HH:MM format (e.g. 03:00)")
		}
		h, err1 := strconv.Atoi(parts[0])
		m, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
			return "", nil, fmt.Errorf("invalid daily_time: %s", cfg.DailyTime)
		}
		spec = fmt.Sprintf("%d %d * * *", m, h)
	case "interval":
		mins := cfg.IntervalMinutes
		if mins < 5 {
			mins = 5
		}
		spec = fmt.Sprintf("@every %dm", mins)
	default: // "cron"
		spec = strings.TrimSpace(cfg.CronExpression)
		if spec == "" {
			return "", nil, fmt.Errorf("cron_expression cannot be empty")
		}
	}

	sched, err := standardCronParser.Parse(spec)
	if err != nil {
		return spec, nil, fmt.Errorf("failed to parse schedule (%s): %w", spec, err)
	}
	return spec, sched, nil
}

func (s *AppService) reloadScheduler() {
	cfg := s.cfgMgr.Get().Scheduler

	s.cronMu.Lock()
	if s.cronEngine != nil {
		ctx := s.cronEngine.Stop()
		<-ctx.Done()
		s.cronEngine = nil
		s.cronEntryID = 0
	}
	s.schedCfg = cfg
	s.schedErr = ""

	if !cfg.Enabled {
		s.cronMu.Unlock()
		return
	}

	spec, _, err := buildCronSpec(cfg)
	if err != nil {
		s.schedErr = err.Error()
		s.cronMu.Unlock()
		s.log.Error("Invalid scheduler config", "component", "scheduler", "err", err)
		return
	}

	c := cron.New(cron.WithParser(standardCronParser))
	entryID, err := c.AddFunc(spec, func() {
		s.handleScheduledTrigger()
	})
	if err != nil {
		s.schedErr = err.Error()
		s.cronMu.Unlock()
		s.log.Error("Failed to register scheduler job", "component", "scheduler", "spec", spec, "err", err)
		return
	}

	c.Start()
	s.cronEngine = c
	s.cronEntryID = entryID
	s.cronMu.Unlock()

	s.log.Info("Scheduler active", "component", "scheduler", "mode", cfg.Mode, "spec", spec)
}

func (s *AppService) handleScheduledTrigger() {
	res := s.TriggerScheduledNow()
	if !res.OK {
		s.recordSchedulerRun("skipped", res.Error)
		s.log.Warn("Scheduled pipeline skipped", "component", "scheduler", "reason", res.Error)
		s.emit(map[string]any{
			"type":      "scheduler_updated",
			"scheduler": s.GetSchedulerStatus(),
		})
	}
}

func (s *AppService) recordSchedulerRun(result, summary string) {
	s.cronMu.Lock()
	defer s.cronMu.Unlock()
	s.lastRunAt = time.Now()
	s.lastResult = result
	s.lastSummary = summary
}

func (s *AppService) GetSchedulerStatus() SchedulerStatus {
	s.cronMu.Lock()
	defer s.cronMu.Unlock()

	spec, _, _ := buildCronSpec(s.schedCfg)
	st := SchedulerStatus{
		Enabled:     s.schedCfg.Enabled,
		Mode:        s.schedCfg.Mode,
		CronSpec:    spec,
		LastResult:  s.lastResult,
		LastSummary: s.lastSummary,
		ConfigError: s.schedErr,
	}
	if !s.lastRunAt.IsZero() {
		st.LastRunAt = s.lastRunAt.Format(time.RFC3339)
	}
	if s.cronEngine != nil && s.cronEntryID != 0 {
		entry := s.cronEngine.Entry(s.cronEntryID)
		if !entry.Next.IsZero() {
			st.NextRunAt = entry.Next.Format(time.RFC3339)
		}
	}
	return st
}

func (s *AppService) ValidateCron(cfg config.SchedulerConfig) CronValidationResult {
	spec, sched, err := buildCronSpec(cfg)
	if err != nil {
		return CronValidationResult{
			Valid:    false,
			CronSpec: spec,
			NextRuns: []string{},
			Error:    err.Error(),
		}
	}
	nextRuns := make([]string, 0, 5)
	cursor := time.Now()
	for i := 0; i < 5; i++ {
		cursor = sched.Next(cursor)
		if cursor.IsZero() {
			break
		}
		nextRuns = append(nextRuns, cursor.Format(time.RFC3339))
	}
	return CronValidationResult{
		Valid:    true,
		CronSpec: spec,
		NextRuns: nextRuns,
	}
}

func (s *AppService) TriggerScheduledNow() ActionResult {
	if s.orch.IsRunning() {
		return ActionResult{OK: false, Error: "Pipeline is already running"}
	}
	cur := s.cfgMgr.Get()
	_, err := s.orch.Start(pipeline.RunRequest{
		Trigger:          "scheduled",
		RunGitPull:       cur.Scheduler.RunGitPull,
		RunCrawl:         cur.Scheduler.RunCrawl,
		RunTransfer:      cur.Scheduler.RunTransfer,
		RunWaitDownload:  cur.Scheduler.RunWaitDownload,
		RunDecompress:    cur.Scheduler.RunDecompress,
		RunWebDAVArchive: cur.Scheduler.RunWebDAVArchive,
		RunGitPush:       cur.Scheduler.RunGitPush,
	})
	if err != nil {
		return ActionResult{OK: false, Error: err.Error()}
	}
	return ActionResult{OK: true, Message: "Scheduled pipeline started"}
}

func (s *AppService) GetSystemInfo() SystemInfo {
	return SystemInfo{
		AppName:     version.AppName,
		DisplayName: version.DisplayName,
		Version:     version.Version,
		Mode:        s.mode,
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		DataDir:     s.dataDir,
		ConfigPath:  s.cfgMgr.FilePath(),
		LogsDir:     config.GetLogsDir(),
	}
}

func (s *AppService) GetStatus() StatusResponse {
	return StatusResponse{
		Pipeline:  s.orch.State(),
		Logs:      s.logHub.Recent(200),
		Scheduler: s.GetSchedulerStatus(),
	}
}

func (s *AppService) GetConfig() config.AppConfig {
	return s.cfgMgr.Get()
}

func (s *AppService) UpdateConfig(next config.AppConfig) (config.AppConfig, error) {
	saved, err := s.cfgMgr.Update(next)
	if err != nil {
		return config.AppConfig{}, err
	}
	s.logHub.SetConfig(saved.LogLevel, saved.LogRetentionDays)
	if err := s.history.SetLimit(saved.TaskHistoryLimit); err != nil {
		s.log.Warn("failed to update task history limit", "component", "history", "err", err)
	}
	s.reloadScheduler()
	s.emit(map[string]any{
		"type":      "scheduler_updated",
		"scheduler": s.GetSchedulerStatus(),
	})
	s.log.Info("Configuration updated", "component", "config")
	return saved, nil
}

func (s *AppService) GetRecentLogs(limit int) []logger.LogEntry {
	return s.logHub.Recent(limit)
}

func (s *AppService) ClearLogs() ActionResult {
	s.logHub.ClearRing()
	return ActionResult{OK: true, Message: "Logs cleared"}
}

func (s *AppService) GetPipelineState() pipeline.RunState {
	return s.orch.State()
}

func (s *AppService) GetRunReports(limit int) []pipeline.RunState {
	if limit <= 0 {
		limit = 20
	}
	return s.orch.ListReports(limit)
}

func (s *AppService) StartPipeline(req pipeline.RunRequest) (pipeline.RunState, error) {
	return s.orch.Start(req)
}

func (s *AppService) CancelPipeline() bool {
	return s.orch.Cancel()
}

func (s *AppService) GetTaskHistory() history.TaskHistoryResponse {
	return s.history.List()
}

func (s *AppService) DeleteTaskHistory(id string) ActionResult {
	if err := s.history.Delete(id); err != nil {
		return ActionResult{OK: false, Error: err.Error()}
	}
	s.emit(map[string]any{
		"type": "task_history_updated",
	})
	return ActionResult{OK: true, Message: "Task history record deleted"}
}

func (s *AppService) ClearTaskHistory() ActionResult {
	if err := s.history.Clear(); err != nil {
		return ActionResult{OK: false, Error: err.Error()}
	}
	s.emit(map[string]any{
		"type": "task_history_updated",
	})
	return ActionResult{OK: true, Message: "Task history cleared"}
}

func (s *AppService) GetTargetsWithStats() []TargetWithStats {
	cfg := s.cfgMgr.Get()
	workDir := gitsync.ResolveWorkDir(cfg.GitSync)
	out := make([]TargetWithStats, 0, len(cfg.VtbTargets))
	for _, t := range cfg.VtbTargets {
		out = append(out, TargetWithStats{
			VtbTarget:     t,
			ArchivedCount: scraper.CountArchived(workDir, t.Name),
		})
	}
	return out
}

func (s *AppService) TestSiteLogin() (string, error) {
	cfg := s.cfgMgr.Get()
	sc, err := scraper.NewClient(cfg.Site, cfg.ProxyURL)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cookie, err := sc.Login(ctx)
	if err != nil {
		return "", err
	}
	_, _ = s.cfgMgr.Mutate(func(c *config.AppConfig) {
		c.Site.CookieHeader = cookie
	})
	s.log.Info("Site HTTP login succeeded", "component", "scraper")
	return "站点登录成功，Cookie 已保存", nil
}

func (s *AppService) RunCrawl(tagNames []string) (scraper.BatchCrawlResult, error) {
	cfg := s.cfgMgr.Get()
	workDir := gitsync.ResolveWorkDir(cfg.GitSync)
	_ = gitsync.EnsureWorkLayout(workDir)
	sc, err := scraper.NewClient(cfg.Site, cfg.ProxyURL)
	if err != nil {
		return scraper.BatchCrawlResult{}, err
	}

	targets := cfg.VtbTargets
	if len(tagNames) > 0 {
		wanted := make(map[string]bool, len(tagNames))
		for _, n := range tagNames {
			wanted[n] = true
		}
		var filtered []config.VtbTarget
		for _, t := range cfg.VtbTargets {
			if wanted[t.Name] {
				cp := t
				cp.Enabled = true
				filtered = append(filtered, cp)
			}
		}
		targets = filtered
	}

	res, err := sc.CrawlTargets(context.Background(), targets, workDir, func(tag, msg string) {
		s.log.Info(msg, "component", "crawl", "tag", tag)
	})
	if ck := sc.CookieHeader(); ck != "" && ck != cfg.Site.CookieHeader {
		_, _ = s.cfgMgr.Mutate(func(c *config.AppConfig) {
			c.Site.CookieHeader = ck
		})
	}
	return res, err
}

func (s *AppService) GetFnosStatus() FnosStatus {
	cfg := s.cfgMgr.Get().Fnos
	st := FnosStatus{
		Configured: strings.TrimSpace(cfg.BaseURL) != "",
		HasCookie:  strings.TrimSpace(cfg.Cookie) != "",
		DeviceID:   cfg.DeviceID,
		BaseURL:    cfg.BaseURL,
	}
	if !st.Configured {
		st.Message = "未配置 FNOS 地址"
	} else if st.HasCookie {
		st.Message = "已保存 FNOS 认证 Cookie，可自动复用或刷新"
	} else {
		st.Message = "尚未认证，点击刷新将使用纯 Go 协议直连登录"
	}
	return st
}

func (s *AppService) RefreshFnosAuth() (fnos.AuthResult, error) {
	cfg := s.cfgMgr.Get()
	client := fnos.NewClient(cfg.Fnos, cfg.ProxyURL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := client.LoginPureGo(ctx)
	if res.Cookie != "" {
		_, _ = s.cfgMgr.Mutate(func(c *config.AppConfig) {
			c.Fnos.Cookie = res.Cookie
			if res.DeviceID != "" {
				c.Fnos.DeviceID = res.DeviceID
			}
			if res.AppID != "" {
				c.Fnos.AppID = res.AppID
			}
		})
	}
	if err != nil {
		s.log.Error("FNOS pure-Go login failed", "component", "fnos", "err", err)
		return res, err
	}
	s.log.Info("FNOS pure-Go auth refreshed", "component", "fnos", "device_id", res.DeviceID)
	return res, nil
}

func (s *AppService) ListDownloadTasks() ([]fnos.FileTask, error) {
	cfg := s.cfgMgr.Get()
	client := fnos.NewClient(cfg.Fnos, cfg.ProxyURL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, refreshed, err := client.EnsureAuth(ctx); err != nil {
		return nil, err
	} else if refreshed {
		c2 := client.Config()
		_, _ = s.cfgMgr.Mutate(func(c *config.AppConfig) {
			c.Fnos.Cookie = c2.Cookie
			c.Fnos.DeviceID = c2.DeviceID
		})
	}
	return client.ListDownloadTasks(ctx)
}

func (s *AppService) ListCrawlLogs() ([]string, error) {
	cfg := s.cfgMgr.Get()
	workDir := gitsync.ResolveWorkDir(cfg.GitSync)
	return scraper.ListLogFiles(workDir)
}

func (s *AppService) ParseCrawlLog(logPath string) ([]scraper.LogRecord, error) {
	return scraper.ParseLogFile(logPath)
}

func (s *AppService) TransferFromLog(logPath string) (TransferResult, error) {
	records, err := scraper.ParseLogFile(logPath)
	if err != nil {
		return TransferResult{}, err
	}
	if len(records) == 0 {
		return TransferResult{}, errors.New("日志文件中没有可转存记录")
	}

	cfg := s.cfgMgr.Get()
	client := fnos.NewClient(cfg.Fnos, cfg.ProxyURL)
	ctx := context.Background()
	if authRes, refreshed, err := client.EnsureAuth(ctx); err != nil {
		return TransferResult{}, err
	} else if refreshed {
		_, _ = s.cfgMgr.Mutate(func(c *config.AppConfig) {
			c.Fnos.Cookie = authRes.Cookie
			c.Fnos.DeviceID = authRes.DeviceID
		})
	}

	batchName := time.Now().Format("2006-01-02 15-04-05") + "-" + fmt.Sprintf("%06d", time.Now().Nanosecond()/1000)
	batchRoot := fnos.NormalizeNetdiskPath(cfg.Fnos.TransferRootDir + "/" + batchName)
	var transferred []string
	var errs []string
	created := make(map[string]bool)

	for _, rec := range records {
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
				_ = client.CreateFolder(ctx, targetPath)
				created[targetPath] = true
			}
			if err := client.TransferShareAll(ctx, dl.LinkURL, targetPath); err != nil {
				errs = append(errs, fmt.Sprintf("%s/%s: %v", rec.TagName, stem, err))
				continue
			}
			transferred = append(transferred, targetPath)
		}
	}

	submitted := false
	if len(transferred) > 0 {
		submitPaths := []string{batchRoot}
		if len(errs) > 0 {
			submitPaths = transferred
		}
		if err := client.DownloadByPaths(ctx, cfg.Fnos.NasDownloadDir, submitPaths); err != nil {
			errs = append(errs, "提交 NAS 下载失败: "+err.Error())
		} else {
			submitted = true
		}
	}

	summary := fmt.Sprintf("已转存 %d 条，失败 %d 条，%s",
		len(transferred), len(errs),
		map[bool]string{true: "已提交 NAS 下载", false: "未提交 NAS 下载"}[submitted])
	s.log.Info(summary, "component", "transfer", "batch_root", batchRoot)

	return TransferResult{
		BatchRoot:         batchRoot,
		TransferredCount:  len(transferred),
		FailedCount:       len(errs),
		DownloadSubmitted: submitted,
		Errors:            errs,
		Summary:           summary,
	}, nil
}

func (s *AppService) PreviewDecompress(sourceDir, outputDir string) ([]decompress.DiscoveredArchive, error) {
	cfg := s.cfgMgr.Get()
	if strings.TrimSpace(sourceDir) == "" {
		sourceDir = config.ResolvePath(cfg.Fnos.LocalDownloadDir)
	}
	if strings.TrimSpace(outputDir) == "" {
		outputDir = config.ResolvePath(cfg.Decompress.OutputDir)
	}
	return decompress.Discover(sourceDir, outputDir)
}

func (s *AppService) RunDecompress(sourceDir, outputDir, extraPassword string) (decompress.RunResult, error) {
	cfg := s.cfgMgr.Get()
	if strings.TrimSpace(sourceDir) == "" {
		sourceDir = config.ResolvePath(cfg.Fnos.LocalDownloadDir)
	}
	if strings.TrimSpace(outputDir) == "" {
		outputDir = config.ResolvePath(cfg.Decompress.OutputDir)
	}
	pwds := make([]string, 0, len(cfg.Decompress.DefaultPasswords)+1)
	if strings.TrimSpace(extraPassword) != "" {
		pwds = append(pwds, strings.TrimSpace(extraPassword))
	}
	pwds = append(pwds, cfg.Decompress.DefaultPasswords...)

	return decompress.Run(context.Background(), sourceDir, outputDir, decompress.Options{
		Passwords:            pwds,
		MaxDepth:             cfg.Decompress.MaxDepth,
		SkipExistingSameSize: cfg.Decompress.SkipExistingSameSize,
		OnProgress: func(msg string) {
			s.log.Info(msg, "component", "decompress")
		},
	})
}

func (s *AppService) ProbeWebDAV() webdav.ProbeResult {
	cfg := s.cfgMgr.Get().WebDAV
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.ConnectTimeoutSec+2)*time.Second)
	defer cancel()
	return webdav.NewClient(cfg).Probe(ctx)
}

func (s *AppService) ScanPendingWebDAV() (PendingWebDAVSummary, error) {
	cfg := s.cfgMgr.Get()
	outDir := config.ResolvePath(cfg.Decompress.OutputDir)
	files, totalBytes, err := webdav.ScanPending(outDir)
	if err != nil {
		return PendingWebDAVSummary{}, err
	}
	return PendingWebDAVSummary{
		OutputDir:  outDir,
		TotalFiles: len(files),
		TotalBytes: totalBytes,
		Files:      files,
	}, nil
}

func (s *AppService) RunWebDAVArchive() (webdav.ArchiveResult, error) {
	cfg := s.cfgMgr.Get()
	outDir := config.ResolvePath(cfg.Decompress.OutputDir)
	res, err := webdav.NewClient(cfg.WebDAV).ArchiveDirectory(
		context.Background(),
		outDir,
		cfg.Decompress.CleanupAfterArchive,
		func(msg string) {
			s.log.Info(msg, "component", "webdav")
		},
	)
	if err != nil {
		return res, err
	}
	if cfg.Decompress.CleanupAfterArchive && !res.Skipped && res.FailedFiles == 0 {
		downloadRoot := config.ResolvePath(cfg.Fnos.LocalDownloadDir)
		removed, cleanErr := decompress.CleanupDecompressed(downloadRoot)
		if cleanErr != nil {
			s.log.Warn("Failed to clean up decompressed download dirs", "component", "webdav", "dir", downloadRoot, "err", cleanErr)
		} else if removed > 0 {
			s.log.Info("Cleaned up decompressed download dirs after WebDAV archive", "component", "webdav", "removed_dirs", removed)
		}
	}
	return res, nil
}

func (s *AppService) GetGitStatus() gitsync.RepoStatus {
	return gitsync.Status(s.cfgMgr.Get().GitSync)
}

func (s *AppService) RunGitPull() (gitsync.SyncResult, error) {
	cfg := s.cfgMgr.Get()
	res, err := gitsync.Pull(context.Background(), cfg.GitSync, cfg.ProxyURL)
	if err != nil {
		s.log.Error("Git pull failed", "component", "gitsync", "err", err)
		return res, err
	}
	s.log.Info(res.Message, "component", "gitsync")
	return res, nil
}

func (s *AppService) RunGitPush(message string) (gitsync.SyncResult, error) {
	cfg := s.cfgMgr.Get()
	res, err := gitsync.CommitAndPush(context.Background(), cfg.GitSync, cfg.ProxyURL, message)
	if err != nil {
		s.log.Error("Git push failed", "component", "gitsync", "err", err)
		return res, err
	}
	s.log.Info(res.Message, "component", "gitsync")
	return res, nil
}

func buildTaskRecord(st pipeline.RunState, m pipeline.RunMetrics) history.TaskRecord {
	var durMs int64
	if start, err1 := time.ParseInLocation("2006-01-02 15:04:05", st.StartedAt, time.Local); err1 == nil {
		if end, err2 := time.ParseInLocation("2006-01-02 15:04:05", st.FinishedAt, time.Local); err2 == nil {
			durMs = end.Sub(start).Milliseconds()
		}
	}

	status := "success"
	if m.Cancelled {
		status = "cancelled"
	} else {
		var failedStages, okStages, warnStages int
		for _, stage := range st.Stages {
			switch stage.Status {
			case pipeline.StageFailed:
				failedStages++
			case pipeline.StageSuccess:
				okStages++
			case pipeline.StageWarning:
				warnStages++
			}
		}
		if failedStages > 0 {
			if okStages > 0 || warnStages > 0 {
				status = "partial"
			} else {
				status = "failed"
			}
		} else if warnStages > 0 || m.FailedCount > 0 {
			status = "partial"
		}
	}

	trigger := st.Trigger
	if trigger != "scheduled" {
		trigger = "manual"
	}

	return history.TaskRecord{
		ID:                st.RunID,
		Trigger:           trigger,
		StartedAt:         st.StartedAt,
		FinishedAt:        st.FinishedAt,
		DurationMs:        durMs,
		Status:            status,
		Targets:           append([]string{}, m.Targets...),
		Summary:           st.Summary,
		Error:             st.Error,
		BatchName:         st.BatchName,
		BatchRoot:         st.BatchRoot,
		CrawledCount:      m.CrawledCount,
		TransferredCount:  m.TransferredCount,
		DecompressedCount: m.DecompressedCount,
		ArchivedCount:     m.ArchivedCount,
		FailedCount:       m.FailedCount,
		Stages:            append([]pipeline.StageState{}, st.Stages...),
	}
}
