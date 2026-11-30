//go:build server

package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"vtb-asmr-tool/frontend"
	"vtb-asmr-tool/internal/config"
	"vtb-asmr-tool/internal/logger"
	"vtb-asmr-tool/internal/pipeline"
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

	svc := service.NewAppService("server", cfgMgr, logHub)
	defer svc.Close()

	mux := http.NewServeMux()

	// Real-time log SSE stream
	mux.HandleFunc("/api/events/logs", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		subID, ch := logHub.Subscribe()
		defer logHub.Unsubscribe(subID)

		for {
			select {
			case <-r.Context().Done():
				return
			case entry, ok := <-ch:
				if !ok {
					return
				}
				b, _ := json.Marshal(entry)
				_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
				flusher.Flush()
			}
		}
	})

	// Unified RPC endpoint matching frontend callBackend(method, ...args)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		method := strings.TrimPrefix(r.URL.Path, "/api/")
		var args []json.RawMessage
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&args)
		}
		res, err := dispatchRPC(svc, method, args)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": res})
	})

	// Embedded SPA static files
	distFS, err := fs.Sub(frontend.Assets, "dist")
	if err != nil {
		fmt.Fprintf(os.Stderr, "embed dist fs failed: %v\n", err)
		os.Exit(1)
	}
	fileServer := http.FileServer(http.FS(distFS))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(distFS, p); err != nil {
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})

	handler := withOptionalAuth(cfgMgr, mux)

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	addr := ":" + port
	logHub.Logger().Info("Web server listening", "component", "server", "addr", addr, "version", version.Version)
	if err := http.ListenAndServe(addr, handler); err != nil {
		fmt.Fprintf(os.Stderr, "http server failed: %v\n", err)
		os.Exit(1)
	}
}

func withOptionalAuth(cfgMgr *config.Manager, next http.Handler) http.Handler {
	envPass := strings.TrimSpace(os.Getenv("VTB_WEB_PASSWORD"))
	envUser := strings.TrimSpace(os.Getenv("VTB_WEB_USERNAME"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authCfg := cfgMgr.Get().WebAuth
		enabled := authCfg.Enabled || envPass != ""
		if !enabled {
			next.ServeHTTP(w, r)
			return
		}
		expectedUser := authCfg.Username
		if envUser != "" {
			expectedUser = envUser
		}
		if expectedUser == "" {
			expectedUser = "admin"
		}
		expectedPass := authCfg.Password
		if envPass != "" {
			expectedPass = envPass
		}
		if expectedPass == "" {
			next.ServeHTTP(w, r)
			return
		}
		u, p, ok := r.BasicAuth()
		if !ok ||
			subtle.ConstantTimeCompare([]byte(u), []byte(expectedUser)) != 1 ||
			subtle.ConstantTimeCompare([]byte(p), []byte(expectedPass)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="vtb_asmr_tool"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func unmarshalArg[T any](args []json.RawMessage, idx int) (T, error) {
	var v T
	if idx >= len(args) || len(args[idx]) == 0 {
		return v, nil
	}
	err := json.Unmarshal(args[idx], &v)
	return v, err
}

func dispatchRPC(svc *service.AppService, method string, args []json.RawMessage) (any, error) {
	switch method {
	case "GetSystemInfo":
		return svc.GetSystemInfo(), nil
	case "GetConfig":
		return svc.GetConfig(), nil
	case "UpdateConfig":
		cfg, err := unmarshalArg[config.AppConfig](args, 0)
		if err != nil {
			return nil, err
		}
		return svc.UpdateConfig(cfg)
	case "GetRecentLogs":
		limit, _ := unmarshalArg[int](args, 0)
		return svc.GetRecentLogs(limit), nil
	case "ClearLogs":
		svc.ClearLogs()
		return true, nil
	case "GetPipelineState":
		return svc.GetPipelineState(), nil
	case "GetRunReports":
		limit, _ := unmarshalArg[int](args, 0)
		return svc.GetRunReports(limit), nil
	case "StartPipeline":
		req, err := unmarshalArg[pipeline.RunRequest](args, 0)
		if err != nil {
			return nil, err
		}
		return svc.StartPipeline(req)
	case "CancelPipeline":
		return svc.CancelPipeline(), nil
	case "GetTargetsWithStats":
		return svc.GetTargetsWithStats(), nil
	case "TestSiteLogin":
		return svc.TestSiteLogin()
	case "RunCrawl":
		tags, _ := unmarshalArg[[]string](args, 0)
		return svc.RunCrawl(tags)
	case "GetFnosStatus":
		return svc.GetFnosStatus(), nil
	case "RefreshFnosAuth":
		return svc.RefreshFnosAuth()
	case "ListDownloadTasks":
		return svc.ListDownloadTasks()
	case "ListCrawlLogs":
		return svc.ListCrawlLogs()
	case "ParseCrawlLog":
		p, _ := unmarshalArg[string](args, 0)
		return svc.ParseCrawlLog(p)
	case "TransferFromLog":
		p, _ := unmarshalArg[string](args, 0)
		return svc.TransferFromLog(p)
	case "PreviewDecompress":
		src, _ := unmarshalArg[string](args, 0)
		out, _ := unmarshalArg[string](args, 1)
		return svc.PreviewDecompress(src, out)
	case "RunDecompress":
		src, _ := unmarshalArg[string](args, 0)
		out, _ := unmarshalArg[string](args, 1)
		pwd, _ := unmarshalArg[string](args, 2)
		return svc.RunDecompress(src, out, pwd)
	case "ProbeWebDAV":
		return svc.ProbeWebDAV(), nil
	case "ScanPendingWebDAV":
		return svc.ScanPendingWebDAV()
	case "RunWebDAVArchive":
		return svc.RunWebDAVArchive()
	case "GetGitStatus":
		return svc.GetGitStatus(), nil
	case "RunGitPull":
		return svc.RunGitPull()
	case "RunGitPush":
		msg, _ := unmarshalArg[string](args, 0)
		return svc.RunGitPush(msg)
	default:
		return nil, fmt.Errorf("unknown RPC method: %s", method)
	}
}
