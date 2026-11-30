package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"vtb-asmr-tool/internal/config"
	"vtb-asmr-tool/internal/decompress"
	"vtb-asmr-tool/internal/fnos"
	"vtb-asmr-tool/internal/gitsync"
	"vtb-asmr-tool/internal/logger"
	"vtb-asmr-tool/internal/pipeline"
	"vtb-asmr-tool/internal/scraper"
	"vtb-asmr-tool/internal/version"
	"vtb-asmr-tool/internal/webdav"
)

type SystemInfo struct {
	AppName         string `json:"app_name"`
	Version         string `json:"version"`
	Mode            string `json:"mode"`
	PortableDataDir string `json:"portable_data_dir"`
	ConfigPath      string `json:"config_path"`
	LogsDir         string `json:"logs_dir"`
	SchedulerActive bool   `json:"scheduler_active"`
	NextCronRun     string `json:"next_cron_run"`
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
	mode   string
	cfgMgr *config.Manager
	logHub *logger.Hub
	log    *slog.Logger
	orch   *pipeline.Orchestrator

	cronMu      sync.Mutex
	cronEngine  *cron.Cron
	cronEntryID cron.EntryID
}

func NewAppService(mode string, cfgMgr *config.Manager, logHub *logger.Hub) *AppService {
	log := logHub.Logger()
	orch := pipeline.NewOrchestrator(cfgMgr, log, config.GetReportsDir())
	s := &AppService{
		mode:   mode,
		cfgMgr: cfgMgr,
		logHub: logHub,
		log:    log,
		orch:   orch,
	}
	s.reloadScheduler()
	return s
}

func (s *AppService) Close() {
	s.cronMu.Lock()
	if s.cronEngine != nil {
		s.cronEngine.Stop()
		s.cronEngine = nil
	}
	s.cronMu.Unlock()
}

func (s *AppService) LogHub() *logger.Hub {
	return s.logHub
}

func (s *AppService) reloadScheduler() {
	s.cronMu.Lock()
	defer s.cronMu.Unlock()

	if s.cronEngine != nil {
		s.cronEngine.Stop()
		s.cronEngine = nil
		s.cronEntryID = 0
	}

	cfg := s.cfgMgr.Get()
	if !cfg.Scheduler.Enabled || strings.TrimSpace(cfg.Scheduler.CronExpr) == "" {
		return
	}

	c := cron.New()
	entryID, err := c.AddFunc(cfg.Scheduler.CronExpr, func() {
		if s.orch.IsRunning() {
			s.log.Warn("Scheduled pipeline skipped because previous run is still active", "component", "scheduler")
			return
		}
		cur := s.cfgMgr.Get()
		s.log.Info("Triggering scheduled pipeline", "component", "scheduler", "cron", cur.Scheduler.CronExpr)
		_, err := s.orch.Start(pipeline.RunRequest{
			Trigger:          "cron",
			RunGitPull:       cur.Scheduler.RunGitPull,
			RunCrawl:         cur.Scheduler.RunCrawl,
			RunTransfer:      cur.Scheduler.RunTransfer,
			RunWaitDownload:  cur.Scheduler.RunWaitDownload,
			RunDecompress:    cur.Scheduler.RunDecompress,
			RunWebDAVArchive: cur.Scheduler.RunWebDAVArchive,
			RunGitPush:       cur.Scheduler.RunGitPush,
		})
		if err != nil {
			s.log.Error("Scheduled pipeline start failed", "component", "scheduler", "err", err)
		}
	})
	if err != nil {
		s.log.Error("Invalid cron expression", "component", "scheduler", "expr", cfg.Scheduler.CronExpr, "err", err)
		return
	}
	c.Start()
	s.cronEngine = c
	s.cronEntryID = entryID
	s.log.Info("Cron scheduler active", "component", "scheduler", "expr", cfg.Scheduler.CronExpr)
}

func (s *AppService) GetSystemInfo() SystemInfo {
	s.cronMu.Lock()
	active := false
	nextRun := ""
	if s.cronEngine != nil && s.cronEntryID != 0 {
		entry := s.cronEngine.Entry(s.cronEntryID)
		if !entry.Next.IsZero() {
			active = true
			nextRun = entry.Next.Format("2006-01-02 15:04:05")
		}
	}
	s.cronMu.Unlock()

	return SystemInfo{
		AppName:         version.AppName,
		Version:         version.Version,
		Mode:            s.mode,
		PortableDataDir: config.GetPortableDataDir(),
		ConfigPath:      s.cfgMgr.FilePath(),
		LogsDir:         config.GetLogsDir(),
		SchedulerActive: active,
		NextCronRun:     nextRun,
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
	s.reloadScheduler()
	s.log.Info("Configuration updated", "component", "config")
	return saved, nil
}

func (s *AppService) GetRecentLogs(limit int) []logger.LogEntry {
	return s.logHub.Recent(limit)
}

func (s *AppService) ClearLogs() {
	s.logHub.ClearRing()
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
	return webdav.NewClient(cfg.WebDAV).ArchiveDirectory(
		context.Background(),
		outDir,
		cfg.Decompress.CleanupAfterArchive,
		func(msg string) {
			s.log.Info(msg, "component", "webdav")
		},
	)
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
