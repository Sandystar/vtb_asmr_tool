package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// GetPortableDataDir resolves the portable ./data directory next to the executable.
// Never writes to OS user cache or AppData directories.
func GetPortableDataDir() string {
	if envDir := strings.TrimSpace(os.Getenv("VTB_ASMR_DATA_DIR")); envDir != "" {
		abs, err := filepath.Abs(envDir)
		if err == nil {
			return abs
		}
		return envDir
	}

	exePath, err := os.Executable()
	if err != nil {
		return fallbackWorkDataDir()
	}
	realExe, err := filepath.EvalSymlinks(exePath)
	if err == nil {
		exePath = realExe
	}
	exeDir := filepath.Dir(exePath)
	normalized := filepath.ToSlash(strings.ToLower(exeDir))

	// In `go run` / `wails dev` temporary build directories, fall back to repo root ./data.
	if strings.Contains(normalized, "/go-build") ||
		strings.Contains(normalized, "/tmp/") ||
		strings.Contains(normalized, "/temp/") ||
		strings.HasSuffix(normalized, "/build/bin") ||
		strings.Contains(normalized, "/build/bin/") {
		return fallbackWorkDataDir()
	}

	// macOS .app bundle: locate parent directory of Foo.app.
	if runtime.GOOS == "darwin" {
		if idx := strings.Index(exeDir, ".app/"); idx != -1 {
			appBundle := exeDir[:idx+4]
			return filepath.Join(filepath.Dir(appBundle), "data")
		}
	}

	return filepath.Join(exeDir, "data")
}

func fallbackWorkDataDir() string {
	wd, err := os.Getwd()
	if err != nil {
		return "data"
	}
	cur := wd
	for i := 0; i < 5; i++ {
		if _, err := os.Stat(filepath.Join(cur, "go.mod")); err == nil {
			if filepath.Base(cur) == "src" {
				return filepath.Join(filepath.Dir(cur), "data")
			}
			return filepath.Join(cur, "data")
		}
		if _, err := os.Stat(filepath.Join(cur, "data.sample")); err == nil {
			return filepath.Join(cur, "data")
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return filepath.Join(wd, "data")
}

func GetConfigsDir() string {
	return filepath.Join(GetPortableDataDir(), "configs")
}

func GetBaseConfigPath() string {
	return filepath.Join(GetConfigsDir(), "base.json")
}

func GetLogsDir() string {
	return filepath.Join(GetPortableDataDir(), "logs")
}

func GetReportsDir() string {
	return filepath.Join(GetPortableDataDir(), "reports")
}

func GetTaskHistoryPath() string {
	return filepath.Join(GetPortableDataDir(), "task_history.json")
}

func GetWebView2Dir() string {
	return filepath.Join(GetPortableDataDir(), "webview2")
}

func GetDefaultWorkDir() string {
	return filepath.Join(GetPortableDataDir(), "work")
}

// ResolvePath resolves a relative path against the portable data parent directory
// (or returns absolute paths unchanged).
func ResolvePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	baseRoot := filepath.Dir(GetPortableDataDir())
	return filepath.Clean(filepath.Join(baseRoot, p))
}
