package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type CrawlMode string

const (
	CrawlModeUntilArchived CrawlMode = "until_archived"
	CrawlModeSkipArchived  CrawlMode = "skip_archived"
	CrawlModeAll           CrawlMode = "all"
)

type PageOrder string

const (
	PageOrderAscending  PageOrder = "ascending"
	PageOrderDescending PageOrder = "descending"
)

type SiteConfig struct {
	BaseURL             string   `json:"base_url"`
	LoginURL            string   `json:"login_url"`
	Username            string   `json:"username"`
	Password            string   `json:"password"`
	CookieHeader        string   `json:"cookie_header"`
	ResourceLinkMarkers []string `json:"resource_link_markers"`
	RequestTimeoutSec   int      `json:"request_timeout_sec"`
	UseSystemProxy      bool     `json:"use_system_proxy"`
}

type VtbTarget struct {
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Enabled   bool      `json:"enabled"`
	CrawlMode CrawlMode `json:"crawl_mode"`
	PageOrder PageOrder `json:"page_order"`
}

type FnosConfig struct {
	BaseURL                string `json:"base_url"`
	Username               string `json:"username"`
	Password               string `json:"password"`
	Cookie                 string `json:"cookie"`
	DeviceID               string `json:"device_id"`
	AppID                  string `json:"appid"`
	Product                string `json:"product"`
	VerifySSL              bool   `json:"verify_ssl"`
	UseSystemProxy         bool   `json:"use_system_proxy"`
	TransferRootDir        string `json:"transfer_root_dir"`
	NasDownloadDir         string `json:"nas_download_dir"`
	LocalDownloadDir       string `json:"local_download_dir"`
	PollIntervalSec        int    `json:"poll_interval_sec"`
	DownloadTimeoutMinutes int    `json:"download_timeout_minutes"`
}

type DecompressConfig struct {
	OutputDir            string   `json:"output_dir"`
	DefaultPasswords     []string `json:"default_passwords"`
	MaxDepth             int      `json:"max_depth"`
	SkipExistingSameSize bool     `json:"skip_existing_same_size"`
	CleanupAfterArchive  bool     `json:"cleanup_after_archive"`
}

type WebDAVConfig struct {
	Enabled              bool   `json:"enabled"`
	URL                  string `json:"url"`
	TargetPath           string `json:"target_path"`
	Username             string `json:"username"`
	Password             string `json:"password"`
	VerifySSL            bool   `json:"verify_ssl"`
	ConnectTimeoutSec    int    `json:"connect_timeout_sec"`
	SkipExistingSameSize bool   `json:"skip_existing_same_size"`
}

type GitSyncConfig struct {
	Enabled     bool   `json:"enabled"`
	UseProxy    bool   `json:"use_proxy"`
	WorkDir     string `json:"work_dir"`
	RepoURL     string `json:"repo_url"`
	Branch      string `json:"branch"`
	Token       string `json:"token"`
	AuthorName  string `json:"author_name"`
	AuthorEmail string `json:"author_email"`
}

type SchedulerConfig struct {
	Enabled          bool   `json:"enabled"`
	Mode             string `json:"mode"` // "interval" | "daily" | "cron"
	IntervalMinutes  int    `json:"interval_minutes"`
	DailyTime        string `json:"daily_time"`
	CronExpression   string `json:"cron_expression"`
	RunGitPull       bool   `json:"run_git_pull"`
	RunCrawl         bool   `json:"run_crawl"`
	RunTransfer      bool   `json:"run_transfer"`
	RunWaitDownload  bool   `json:"run_wait_download"`
	RunDecompress    bool   `json:"run_decompress"`
	RunWebDAVArchive bool   `json:"run_webdav_archive"`
	RunGitPush       bool   `json:"run_git_push"`
}

type AppConfig struct {
	Language         string           `json:"language"`
	Theme            string           `json:"theme"`
	LogLevel         string           `json:"log_level"`
	LogRetentionDays int              `json:"log_retention_days"`
	TaskHistoryLimit int              `json:"task_history_limit"`
	ProxyURL         string           `json:"proxy_url"`
	Site             SiteConfig       `json:"site"`
	VtbTargets       []VtbTarget      `json:"vtb_targets"`
	Fnos             FnosConfig       `json:"fnos"`
	Decompress       DecompressConfig `json:"decompress"`
	WebDAV           WebDAVConfig     `json:"webdav"`
	GitSync          GitSyncConfig    `json:"git_sync"`
	Scheduler        SchedulerConfig  `json:"scheduler"`
}

// ResolveProxyFunc returns an http.Transport Proxy function using the explicit proxyURL
// when provided, or falling back to http.ProxyFromEnvironment when useProxy is true.
func ResolveProxyFunc(useProxy bool, proxyURL string) func(*http.Request) (*url.URL, error) {
	if !useProxy {
		return nil
	}
	raw := strings.TrimSpace(proxyURL)
	if raw != "" {
		if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			return http.ProxyURL(parsed)
		}
	}
	return http.ProxyFromEnvironment
}

func DefaultConfig() AppConfig {
	return AppConfig{
		Language:         "zh-CN",
		Theme:            "system",
		LogLevel:         "info",
		LogRetentionDays: 7,
		TaskHistoryLimit: 200,
		ProxyURL:         "http://127.0.0.1:7890",
		Site: SiteConfig{
			BaseURL:             "https://vtbasmr.cc",
			LoginURL:            "https://vtbasmr.cc/login?redirect_to=https://vtbasmr.cc/",
			ResourceLinkMarkers: []string{"https://pan.baidu.com/s"},
			RequestTimeoutSec:   30,
			UseSystemProxy:      true,
		},
		VtbTargets: []VtbTarget{},
		Fnos: FnosConfig{
			BaseURL:                "http://192.168.0.101:5666",
			AppID:                  "116623829",
			Product:                "netdisk",
			VerifySSL:              false,
			UseSystemProxy:         false,
			TransferRootDir:        "/00-vtbasmr.net",
			NasDownloadDir:         "/vol2/1000/UserData/Download/BaiduNetdisk/asmrdh.net",
			LocalDownloadDir:       "/downloads",
			PollIntervalSec:        10,
			DownloadTimeoutMinutes: 240,
		},
		Decompress: DecompressConfig{
			OutputDir:            "/decompress",
			DefaultPasswords:     []string{"asmrdh.net"},
			MaxDepth:             3,
			SkipExistingSameSize: true,
			CleanupAfterArchive:  true,
		},
		WebDAV: WebDAVConfig{
			Enabled:              true,
			URL:                  "http://192.168.0.102:5005",
			TargetPath:           "/Share/Media/02-福利姬",
			VerifySSL:            false,
			ConnectTimeoutSec:    5,
			SkipExistingSameSize: true,
		},
		GitSync: GitSyncConfig{
			Enabled:     true,
			UseProxy:    true,
			WorkDir:     "./data/work",
			Branch:      "main",
			AuthorName:  "vtb-asmr-bot",
			AuthorEmail: "bot@local",
		},
		Scheduler: SchedulerConfig{
			Enabled:          false,
			Mode:             "cron",
			IntervalMinutes:  360,
			DailyTime:        "03:00",
			CronExpression:   "0 3 * * 0",
			RunGitPull:       true,
			RunCrawl:         true,
			RunTransfer:      true,
			RunWaitDownload:  true,
			RunDecompress:    true,
			RunWebDAVArchive: true,
			RunGitPush:       true,
		},
	}
}

func (c *AppConfig) Normalize() {
	if c.Language == "" {
		c.Language = "zh-CN"
	}
	if c.Theme == "" {
		c.Theme = "system"
	}
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}
	if c.LogRetentionDays <= 0 {
		c.LogRetentionDays = 7
	}
	if c.TaskHistoryLimit <= 0 {
		c.TaskHistoryLimit = 200
	}
	if c.Site.BaseURL == "" {
		c.Site.BaseURL = "https://vtbasmr.cc"
	}
	if c.Site.LoginURL == "" {
		c.Site.LoginURL = strings.TrimRight(c.Site.BaseURL, "/") + "/login?redirect_to=" + strings.TrimRight(c.Site.BaseURL, "/") + "/"
	}
	if len(c.Site.ResourceLinkMarkers) == 0 {
		c.Site.ResourceLinkMarkers = []string{"https://pan.baidu.com/s"}
	}
	if c.Site.RequestTimeoutSec <= 0 {
		c.Site.RequestTimeoutSec = 30
	}
	if c.Fnos.AppID == "" {
		c.Fnos.AppID = "116623829"
	}
	if c.Fnos.Product == "" {
		c.Fnos.Product = "netdisk"
	}
	if c.Fnos.PollIntervalSec <= 0 {
		c.Fnos.PollIntervalSec = 10
	}
	if c.Fnos.DownloadTimeoutMinutes <= 0 {
		c.Fnos.DownloadTimeoutMinutes = 240
	}
	if c.Decompress.MaxDepth <= 0 {
		c.Decompress.MaxDepth = 3
	}
	if len(c.Decompress.DefaultPasswords) == 0 {
		c.Decompress.DefaultPasswords = []string{"asmrdh.net"}
	}
	if c.WebDAV.ConnectTimeoutSec <= 0 {
		c.WebDAV.ConnectTimeoutSec = 5
	}
	if c.GitSync.WorkDir == "" {
		c.GitSync.WorkDir = "./data/work"
	}
	if c.GitSync.Branch == "" {
		c.GitSync.Branch = "main"
	}
	if c.GitSync.AuthorName == "" {
		c.GitSync.AuthorName = "vtb-asmr-bot"
	}
	if c.GitSync.AuthorEmail == "" {
		c.GitSync.AuthorEmail = "bot@local"
	}
	switch c.Scheduler.Mode {
	case "interval", "daily", "cron":
	default:
		c.Scheduler.Mode = "cron"
	}
	if c.Scheduler.IntervalMinutes <= 0 {
		c.Scheduler.IntervalMinutes = 360
	}
	if strings.TrimSpace(c.Scheduler.DailyTime) == "" {
		c.Scheduler.DailyTime = "03:00"
	}
	if strings.TrimSpace(c.Scheduler.CronExpression) == "" {
		c.Scheduler.CronExpression = "0 3 * * 0"
	}
	if c.VtbTargets == nil {
		c.VtbTargets = []VtbTarget{}
	}
	for i := range c.VtbTargets {
		if c.VtbTargets[i].CrawlMode == "" {
			c.VtbTargets[i].CrawlMode = CrawlModeUntilArchived
		}
		if c.VtbTargets[i].PageOrder == "" {
			c.VtbTargets[i].PageOrder = PageOrderAscending
		}
	}
}

type Manager struct {
	mu       sync.RWMutex
	filePath string
	cfg      AppConfig
}

func NewManager(filePath string) (*Manager, error) {
	if filePath == "" {
		filePath = GetBaseConfigPath()
	}
	m := &Manager{
		filePath: filePath,
		cfg:      DefaultConfig(),
	}
	if err := m.LoadOrInit(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) FilePath() string {
	return m.filePath
}

func (m *Manager) LoadOrInit() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(m.filePath), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	raw, err := os.ReadFile(m.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg := DefaultConfig()
			cfg.Normalize()
			m.cfg = cfg
			return writeJSONAtomic(m.filePath, cfg)
		}
		return fmt.Errorf("read config: %w", err)
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("parse config json: %w", err)
	}
	cfg.Normalize()
	m.cfg = cfg
	return nil
}

func (m *Manager) Get() AppConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()

	cp := m.cfg
	cp.Site.ResourceLinkMarkers = append([]string(nil), m.cfg.Site.ResourceLinkMarkers...)
	cp.VtbTargets = append([]VtbTarget(nil), m.cfg.VtbTargets...)
	cp.Decompress.DefaultPasswords = append([]string(nil), m.cfg.Decompress.DefaultPasswords...)
	return cp
}

func (m *Manager) Update(next AppConfig) (AppConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	next.Normalize()
	if err := writeJSONAtomic(m.filePath, next); err != nil {
		return AppConfig{}, err
	}
	m.cfg = next
	return m.cfg, nil
}

// Mutate applies an atomic in-memory + on-disk update function.
func (m *Manager) Mutate(fn func(*AppConfig)) (AppConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	next := m.cfg
	next.Site.ResourceLinkMarkers = append([]string(nil), m.cfg.Site.ResourceLinkMarkers...)
	next.VtbTargets = append([]VtbTarget(nil), m.cfg.VtbTargets...)
	next.Decompress.DefaultPasswords = append([]string(nil), m.cfg.Decompress.DefaultPasswords...)
	fn(&next)
	next.Normalize()
	if err := writeJSONAtomic(m.filePath, next); err != nil {
		return AppConfig{}, err
	}
	m.cfg = next
	return m.cfg, nil
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
