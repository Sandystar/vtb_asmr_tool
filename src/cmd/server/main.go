//go:build server

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	assets "vtb_asmr_tool"
	"vtb_asmr_tool/internal/config"
	"vtb_asmr_tool/internal/logger"
	"vtb_asmr_tool/internal/pipeline"
	"vtb_asmr_tool/internal/service"
	"vtb_asmr_tool/internal/version"
)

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

	svc := service.NewAppService("server", cfgMgr, logHub)
	defer svc.Close()

	mux := http.NewServeMux()
	registerAPI(mux, svc)
	registerFrontend(mux)

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 15 * time.Second,
	}

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logHub.Logger().Info("starting web server",
			"app", version.AppName,
			"version", version.Version,
			"addr", addr,
			"data_dir", config.GetPortableDataDir(),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logHub.Logger().Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	<-stopCh
	logHub.Logger().Info("shutting down web server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func registerAPI(mux *http.ServeMux, svc *service.AppService) {
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": version.Version})
	})

	// Server-Sent Events stream for unified real-time events
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")

		subID, ch := svc.Subscribe()
		defer svc.Unsubscribe(subID)

		_, _ = fmt.Fprint(w, ": connected\n\n")
		flusher.Flush()

		heartbeat := time.NewTicker(25 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case <-heartbeat.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			case payload, open := <-ch:
				if !open {
					return
				}
				data, err := json.Marshal(payload)
				if err != nil {
					continue
				}
				_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
				flusher.Flush()
			}
		}
	})

	// Unified JSON RPC endpoints matching DesktopBridge method names
	mux.HandleFunc("/api/GetSystemInfo", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetSystemInfo())
	})
	mux.HandleFunc("/api/GetStatus", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetStatus())
	})
	mux.HandleFunc("/api/GetConfig", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetConfig())
	})
	mux.HandleFunc("/api/UpdateConfig", func(w http.ResponseWriter, r *http.Request) {
		var next config.AppConfig
		if err := decodeJSON(r, &next); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		saved, err := svc.UpdateConfig(next)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, saved)
	})
	mux.HandleFunc("/api/GetRecentLogs", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Limit int `json:"limit"`
		}
		_ = decodeOptionalJSON(r, &body)
		writeJSON(w, http.StatusOK, svc.GetRecentLogs(body.Limit))
	})
	mux.HandleFunc("/api/ClearLogs", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.ClearLogs())
	})
	mux.HandleFunc("/api/GetPipelineState", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetPipelineState())
	})
	mux.HandleFunc("/api/GetRunReports", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Limit int `json:"limit"`
		}
		_ = decodeOptionalJSON(r, &body)
		writeJSON(w, http.StatusOK, svc.GetRunReports(body.Limit))
	})
	mux.HandleFunc("/api/StartPipeline", func(w http.ResponseWriter, r *http.Request) {
		var req pipeline.RunRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		st, err := svc.StartPipeline(req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("/api/CancelPipeline", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.CancelPipeline())
	})
	mux.HandleFunc("/api/GetSchedulerStatus", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetSchedulerStatus())
	})
	mux.HandleFunc("/api/ValidateCron", func(w http.ResponseWriter, r *http.Request) {
		var sched config.SchedulerConfig
		if err := decodeJSON(r, &sched); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.ValidateCron(sched))
	})
	mux.HandleFunc("/api/TriggerScheduledNow", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.TriggerScheduledNow())
	})
	mux.HandleFunc("/api/GetTaskHistory", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetTaskHistory())
	})
	mux.HandleFunc("/api/DeleteTaskHistory", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.DeleteTaskHistory(body.ID))
	})
	mux.HandleFunc("/api/ClearTaskHistory", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.ClearTaskHistory())
	})
	mux.HandleFunc("/api/GetTargetsWithStats", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetTargetsWithStats())
	})
	mux.HandleFunc("/api/TestSiteLogin", func(w http.ResponseWriter, _ *http.Request) {
		msg, err := svc.TestSiteLogin()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, msg)
	})
	mux.HandleFunc("/api/RunCrawl", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			TagNames []string `json:"tag_names"`
		}
		_ = decodeOptionalJSON(r, &body)
		res, err := svc.RunCrawl(body.TagNames)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/GetFnosStatus", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetFnosStatus())
	})
	mux.HandleFunc("/api/RefreshFnosAuth", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.RefreshFnosAuth()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/ListDownloadTasks", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.ListDownloadTasks()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/ListCrawlLogs", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.ListCrawlLogs()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/ParseCrawlLog", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			LogPath string `json:"log_path"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		res, err := svc.ParseCrawlLog(body.LogPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/TransferFromLog", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			LogPath string `json:"log_path"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		res, err := svc.TransferFromLog(body.LogPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/PreviewDecompress", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SourceDir string `json:"source_dir"`
			OutputDir string `json:"output_dir"`
		}
		_ = decodeOptionalJSON(r, &body)
		res, err := svc.PreviewDecompress(body.SourceDir, body.OutputDir)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/RunDecompress", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SourceDir     string `json:"source_dir"`
			OutputDir     string `json:"output_dir"`
			ExtraPassword string `json:"extra_password"`
		}
		_ = decodeOptionalJSON(r, &body)
		res, err := svc.RunDecompress(body.SourceDir, body.OutputDir, body.ExtraPassword)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/ProbeWebDAV", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.ProbeWebDAV())
	})
	mux.HandleFunc("/api/ScanPendingWebDAV", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.ScanPendingWebDAV()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/RunWebDAVArchive", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.RunWebDAVArchive()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/GetGitStatus", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetGitStatus())
	})
	mux.HandleFunc("/api/RunGitPull", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.RunGitPull()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/RunGitPush", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Message string `json:"message"`
		}
		_ = decodeOptionalJSON(r, &body)
		res, err := svc.RunGitPush(body.Message)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
}

func registerFrontend(mux *http.ServeMux) {
	distFS, err := fs.Sub(assets.FrontendDist, "frontend/dist")
	if err != nil {
		panic(fmt.Errorf("embed frontend/dist failed: %w", err))
	}
	fileServer := http.FileServer(http.FS(distFS))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		cleanPath := strings.TrimPrefix(r.URL.Path, "/")
		if cleanPath != "" {
			if f, err := distFS.Open(cleanPath); err == nil {
				_ = f.Close()
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		indexBytes, err := fs.ReadFile(distFS, "index.html")
		if err != nil {
			http.Error(w, "frontend assets not built", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexBytes)
	})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

func decodeOptionalJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	err := json.NewDecoder(r.Body).Decode(dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
