//go:build !server

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	assets "vtb_asmr_tool"
	"vtb_asmr_tool/internal/config"
	"vtb_asmr_tool/internal/decompress"
	"vtb_asmr_tool/internal/fnos"
	"vtb_asmr_tool/internal/gitsync"
	"vtb_asmr_tool/internal/history"
	"vtb_asmr_tool/internal/logger"
	"vtb_asmr_tool/internal/pipeline"
	"vtb_asmr_tool/internal/scraper"
	"vtb_asmr_tool/internal/service"
	"vtb_asmr_tool/internal/version"
	"vtb_asmr_tool/internal/webdav"
)

// DesktopBridge exposes AppService methods cleanly to the Wails JS runtime.
type DesktopBridge struct {
	ctx      context.Context
	svc      *service.AppService
	subID    int
	stopDone chan struct{}
}

func NewDesktopBridge(svc *service.AppService) *DesktopBridge {
	return &DesktopBridge{svc: svc}
}

func (b *DesktopBridge) startup(ctx context.Context) {
	b.ctx = ctx
	subID, ch := b.svc.Subscribe()
	b.subID = subID
	b.stopDone = make(chan struct{})
	go func() {
		defer close(b.stopDone)
		for payload := range ch {
			runtime.EventsEmit(b.ctx, "app:event", payload)
		}
	}()
}

func (b *DesktopBridge) shutdown(_ context.Context) {
	b.svc.Unsubscribe(b.subID)
	if b.stopDone != nil {
		<-b.stopDone
	}
	b.svc.Close()
}

// Bound RPC methods (invoked via window.go.main.DesktopBridge.<Method>)

func (b *DesktopBridge) GetSystemInfo() service.SystemInfo {
	return b.svc.GetSystemInfo()
}

func (b *DesktopBridge) GetStatus() service.StatusResponse {
	return b.svc.GetStatus()
}

func (b *DesktopBridge) GetConfig() config.AppConfig {
	return b.svc.GetConfig()
}

func (b *DesktopBridge) UpdateConfig(next config.AppConfig) (config.AppConfig, error) {
	return b.svc.UpdateConfig(next)
}

func (b *DesktopBridge) GetRecentLogs(limit int) []logger.LogEntry {
	return b.svc.GetRecentLogs(limit)
}

func (b *DesktopBridge) ClearLogs() service.ActionResult {
	return b.svc.ClearLogs()
}

func (b *DesktopBridge) GetPipelineState() pipeline.RunState {
	return b.svc.GetPipelineState()
}

func (b *DesktopBridge) GetRunReports(limit int) []pipeline.RunState {
	return b.svc.GetRunReports(limit)
}

func (b *DesktopBridge) StartPipeline(req pipeline.RunRequest) (pipeline.RunState, error) {
	return b.svc.StartPipeline(req)
}

func (b *DesktopBridge) CancelPipeline() bool {
	return b.svc.CancelPipeline()
}

func (b *DesktopBridge) GetSchedulerStatus() service.SchedulerStatus {
	return b.svc.GetSchedulerStatus()
}

func (b *DesktopBridge) ValidateCron(cfg config.SchedulerConfig) service.CronValidationResult {
	return b.svc.ValidateCron(cfg)
}

func (b *DesktopBridge) TriggerScheduledNow() service.ActionResult {
	return b.svc.TriggerScheduledNow()
}

func (b *DesktopBridge) GetTaskHistory() history.TaskHistoryResponse {
	return b.svc.GetTaskHistory()
}

func (b *DesktopBridge) DeleteTaskHistory(id string) service.ActionResult {
	return b.svc.DeleteTaskHistory(id)
}

func (b *DesktopBridge) ClearTaskHistory() service.ActionResult {
	return b.svc.ClearTaskHistory()
}

func (b *DesktopBridge) GetTargetsWithStats() []service.TargetWithStats {
	return b.svc.GetTargetsWithStats()
}

func (b *DesktopBridge) TestSiteLogin() (string, error) {
	return b.svc.TestSiteLogin()
}

func (b *DesktopBridge) RunCrawl(tagNames []string) (scraper.BatchCrawlResult, error) {
	return b.svc.RunCrawl(tagNames)
}

func (b *DesktopBridge) GetFnosStatus() service.FnosStatus {
	return b.svc.GetFnosStatus()
}

func (b *DesktopBridge) RefreshFnosAuth() (fnos.AuthResult, error) {
	return b.svc.RefreshFnosAuth()
}

func (b *DesktopBridge) ListDownloadTasks() ([]fnos.FileTask, error) {
	return b.svc.ListDownloadTasks()
}

func (b *DesktopBridge) ListCrawlLogs() ([]string, error) {
	return b.svc.ListCrawlLogs()
}

func (b *DesktopBridge) ParseCrawlLog(logPath string) ([]scraper.LogRecord, error) {
	return b.svc.ParseCrawlLog(logPath)
}

func (b *DesktopBridge) TransferFromLog(logPath string) (service.TransferResult, error) {
	return b.svc.TransferFromLog(logPath)
}

func (b *DesktopBridge) PreviewDecompress(sourceDir, outputDir string) ([]decompress.DiscoveredArchive, error) {
	return b.svc.PreviewDecompress(sourceDir, outputDir)
}

func (b *DesktopBridge) RunDecompress(sourceDir, outputDir, extraPassword string) (decompress.RunResult, error) {
	return b.svc.RunDecompress(sourceDir, outputDir, extraPassword)
}

func (b *DesktopBridge) ProbeWebDAV() webdav.ProbeResult {
	return b.svc.ProbeWebDAV()
}

func (b *DesktopBridge) ScanPendingWebDAV() (service.PendingWebDAVSummary, error) {
	return b.svc.ScanPendingWebDAV()
}

func (b *DesktopBridge) RunWebDAVArchive() (webdav.ArchiveResult, error) {
	return b.svc.RunWebDAVArchive()
}

func (b *DesktopBridge) GetGitStatus() gitsync.RepoStatus {
	return b.svc.GetGitStatus()
}

func (b *DesktopBridge) RunGitPull() (gitsync.SyncResult, error) {
	return b.svc.RunGitPull()
}

func (b *DesktopBridge) RunGitPush(message string) (gitsync.SyncResult, error) {
	return b.svc.RunGitPush(message)
}

func main() {
	cfgMgr, err := config.NewManager(config.GetBaseConfigPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	cfg := cfgMgr.Get()

	logHub, err := logger.NewHub(config.GetLogsDir(), cfg.LogLevel, cfg.LogRetentionDays)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logHub.Close()

	logHub.Logger().Info("starting desktop app",
		"app", version.AppName,
		"version", version.Version,
		"data_dir", config.GetPortableDataDir(),
	)

	svc := service.NewAppService("desktop", cfgMgr, logHub)
	bridge := NewDesktopBridge(svc)

	webviewDataDir := config.GetWebView2Dir()
	_ = os.MkdirAll(webviewDataDir, 0o755)

	err = wails.Run(&options.App{
		Title:            fmt.Sprintf("%s v%s", version.DisplayName, version.Version),
		Width:            1400,
		Height:           880,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 17, G: 25, B: 54, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets.FrontendDist,
		},
		OnStartup:  bridge.startup,
		OnShutdown: bridge.shutdown,
		Bind: []any{
			bridge,
		},
		Windows: &windows.Options{
			WebviewUserDataPath: webviewDataDir,
			Theme:               windows.SystemDefault,
		},
	})
	if err != nil {
		logHub.Logger().Error("wails runtime exited with error", "err", err)
		os.Exit(1)
	}
}
