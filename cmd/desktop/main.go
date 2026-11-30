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

	"vtb-asmr-tool/frontend"
	"vtb-asmr-tool/internal/config"
	"vtb-asmr-tool/internal/logger"
	"vtb-asmr-tool/internal/service"
	"vtb-asmr-tool/internal/version"
)

func main() {
	cfgMgr, err := config.NewManager(config.GetBaseConfigPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "init config failed: %v\n", err)
		os.Exit(1)
	}
	cfg := cfgMgr.Get()

	logHub, err := logger.NewHub(config.GetLogsDir(), cfg.LogLevel, cfg.LogRetentionDays)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init logger failed: %v\n", err)
		os.Exit(1)
	}
	defer logHub.Close()

	appSvc := service.NewAppService("desktop", cfgMgr, logHub)
	defer appSvc.Close()

	var logSubID int
	var stopLogPump chan struct{}

	err = wails.Run(&options.App{
		Title:     fmt.Sprintf("VTB ASMR Tool v%s", version.Version),
		Width:     1280,
		Height:    820,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: frontend.Assets,
		},
		BackgroundColour: &options.RGBA{R: 17, G: 17, B: 16, A: 1},
		OnStartup: func(ctx context.Context) {
			var ch <-chan logger.LogEntry
			logSubID, ch = logHub.Subscribe()
			stopLogPump = make(chan struct{})
			go func() {
				for {
					select {
					case entry, ok := <-ch:
						if !ok {
							return
						}
						runtime.EventsEmit(ctx, "log:entry", entry)
					case <-stopLogPump:
						return
					}
				}
			}()
		},
		OnShutdown: func(ctx context.Context) {
			if stopLogPump != nil {
				close(stopLogPump)
			}
			logHub.Unsubscribe(logSubID)
		},
		Bind: []any{
			appSvc,
		},
		Windows: &windows.Options{
			WebviewUserDataPath: config.GetWebView2DataDir(),
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "wails run failed: %v\n", err)
		os.Exit(1)
	}
}
