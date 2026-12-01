package webdav

import (
	"context"
	"crypto/tls"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"vtb-asmr-tool/internal/config"
)

type PendingFile struct {
	LocalPath  string `json:"local_path"`
	RelPath    string `json:"rel_path"`
	SizeBytes  int64  `json:"size_bytes"`
}

type ProbeResult struct {
	Reachable bool   `json:"reachable"`
	Status    int    `json:"status"`
	Message   string `json:"message"`
}

type ArchiveResult struct {
	Skipped       bool     `json:"skipped"`
	SkipReason    string   `json:"skip_reason,omitempty"`
	TotalFiles    int      `json:"total_files"`
	UploadedFiles int      `json:"uploaded_files"`
	SkippedSame   int      `json:"skipped_same_size"`
	FailedFiles   int      `json:"failed_files"`
	UploadedBytes int64    `json:"uploaded_bytes"`
	Errors        []string `json:"errors,omitempty"`
	Summary       string   `json:"summary"`
}

type Client struct {
	cfg        config.WebDAVConfig
	httpClient *http.Client
	probeHTTP  *http.Client
}

func NewClient(cfg config.WebDAVConfig) *Client {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: !cfg.VerifySSL},
	}
	probeTimeout := time.Duration(cfg.ConnectTimeoutSec) * time.Second
	if probeTimeout <= 0 {
		probeTimeout = 5 * time.Second
	}
	return &Client{
		cfg: cfg,
		// No overall timeout on upload client because 6GB files can take minutes;
		// cancellation is controlled via context.
		httpClient: &http.Client{Transport: tr},
		probeHTTP:  &http.Client{Timeout: probeTimeout, Transport: tr},
	}
}

func (c *Client) Probe(ctx context.Context) ProbeResult {
	if !c.cfg.Enabled {
		return ProbeResult{Reachable: false, Message: "WebDAV 归档未启用"}
	}
	if strings.TrimSpace(c.cfg.URL) == "" {
		return ProbeResult{Reachable: false, Message: "WebDAV URL 未配置"}
	}
	targetURL := c.buildURL("")
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", targetURL, nil)
	if err != nil {
		return ProbeResult{Reachable: false, Message: err.Error()}
	}
	req.Header.Set("Depth", "0")
	c.setAuth(req)

	resp, err := c.probeHTTP.Do(req)
	if err != nil {
		return ProbeResult{Reachable: false, Message: fmt.Sprintf("无法连接目标 WebDAV（冷备机可能关机）: %v", err)}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ProbeResult{Reachable: false, Status: resp.StatusCode, Message: fmt.Sprintf("WebDAV 认证失败 (HTTP %d)", resp.StatusCode)}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return ProbeResult{Reachable: true, Status: resp.StatusCode, Message: "WebDAV 目标连通正常"}
	}
	if resp.StatusCode == http.StatusNotFound {
		return ProbeResult{Reachable: true, Status: resp.StatusCode, Message: "WebDAV 连通正常（目标目录将在上传时自动创建）"}
	}
	return ProbeResult{Reachable: false, Status: resp.StatusCode, Message: fmt.Sprintf("WebDAV 异常响应 (HTTP %d)", resp.StatusCode)}
}

// ScanPending lists all local files waiting to be archived to WebDAV.
func ScanPending(localRoot string) ([]PendingFile, int64, error) {
	info, err := os.Stat(localRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []PendingFile{}, 0, nil
		}
		return nil, 0, err
	}
	if !info.IsDir() {
		return nil, 0, fmt.Errorf("not a directory: %s", localRoot)
	}
	files := make([]PendingFile, 0)
	var totalBytes int64
	err = filepath.WalkDir(localRoot, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(localRoot, p)
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, PendingFile{
			LocalPath: p,
			RelPath:   filepath.ToSlash(rel),
			SizeBytes: fi.Size(),
		})
		totalBytes += fi.Size()
		return nil
	})
	return files, totalBytes, err
}

// ArchiveDirectory probes WebDAV reachability first; if offline, skips cleanly without error.
// Otherwise streams all files under localRoot to remote TargetPath (skipping identical-size files).
func (c *Client) ArchiveDirectory(
	ctx context.Context,
	localRoot string,
	cleanupAfterUpload bool,
	onProgress func(msg string),
) (ArchiveResult, error) {
	if !c.cfg.Enabled {
		return ArchiveResult{Skipped: true, SkipReason: "WebDAV 归档已禁用", Summary: "已跳过 WebDAV 归档（未启用）"}, nil
	}

	probe := c.Probe(ctx)
	if !probe.Reachable {
		return ArchiveResult{
			Skipped:    true,
			SkipReason: probe.Message,
			Summary:    "目标 WebDAV 不可达，已跳过归档并保留本地文件：" + probe.Message,
		}, nil
	}

	pending, _, err := ScanPending(localRoot)
	if err != nil {
		return ArchiveResult{}, err
	}
	res := ArchiveResult{
		TotalFiles: len(pending),
	}
	if len(pending) == 0 {
		res.Summary = "本地解压目录没有待归档文件"
		return res, nil
	}

	createdDirs := make(map[string]bool)
	for idx, pf := range pending {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}

		// Ensure parent directories exist on WebDAV
		relDir := path.Dir(pf.RelPath)
		if err := c.ensureRemoteDir(ctx, relDir, createdDirs); err != nil {
			res.FailedFiles++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: mkdir failed: %v", pf.RelPath, err))
			continue
		}

		// Idempotency: skip if remote exists with exact same size
		if c.cfg.SkipExistingSameSize {
			if remoteSize, exists := c.remoteFileSize(ctx, pf.RelPath); exists && remoteSize == pf.SizeBytes {
				res.SkippedSame++
				if onProgress != nil {
					onProgress(fmt.Sprintf("[%d/%d] 远端已存在同大小文件，跳过: %s", idx+1, len(pending), pf.RelPath))
				}
				if cleanupAfterUpload {
					_ = os.Remove(pf.LocalPath)
				}
				continue
			}
		}

		if onProgress != nil {
			onProgress(fmt.Sprintf("[%d/%d] 正在流式上传 (%.1f MB): %s", idx+1, len(pending), float64(pf.SizeBytes)/1024/1024, pf.RelPath))
		}

		if err := c.uploadFileStream(ctx, pf.LocalPath, pf.RelPath, pf.SizeBytes); err != nil {
			res.FailedFiles++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: upload failed: %v", pf.RelPath, err))
			continue
		}

		res.UploadedFiles++
		res.UploadedBytes += pf.SizeBytes
		if cleanupAfterUpload {
			_ = os.Remove(pf.LocalPath)
		}
	}

	if cleanupAfterUpload && res.FailedFiles == 0 {
		removeEmptyDirs(localRoot)
	}

	res.Summary = fmt.Sprintf("WebDAV 归档完成：总计 %d，上传 %d，跳过 %d，失败 %d",
		res.TotalFiles, res.UploadedFiles, res.SkippedSame, res.FailedFiles)
	return res, nil
}

func (c *Client) ensureRemoteDir(ctx context.Context, relDir string, cache map[string]bool) error {
	relDir = strings.Trim(relDir, "/.")
	if relDir == "" {
		return c.mkcol(ctx, "", cache)
	}
	if err := c.mkcol(ctx, "", cache); err != nil {
		return err
	}
	parts := strings.Split(relDir, "/")
	cur := ""
	for _, seg := range parts {
		if seg == "" {
			continue
		}
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}
		if err := c.mkcol(ctx, cur, cache); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) mkcol(ctx context.Context, relDir string, cache map[string]bool) error {
	if cache[relDir] {
		return nil
	}
	u := c.buildURL(relDir)
	if !strings.HasSuffix(u, "/") {
		u += "/"
	}
	req, err := http.NewRequestWithContext(ctx, "MKCOL", u, nil)
	if err != nil {
		return err
	}
	c.setAuth(req)
	resp, err := c.probeHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	// 201 Created, 405 Method Not Allowed (already exists), 301/200 are all fine
	if resp.StatusCode == http.StatusCreated ||
		resp.StatusCode == http.StatusMethodNotAllowed ||
		resp.StatusCode == http.StatusOK ||
		resp.StatusCode == http.StatusMovedPermanently {
		cache[relDir] = true
		return nil
	}
	return fmt.Errorf("MKCOL %s failed: HTTP %d", relDir, resp.StatusCode)
}

func (c *Client) remoteFileSize(ctx context.Context, relPath string) (int64, bool) {
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", c.buildURL(relPath), nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("Depth", "0")
	c.setAuth(req)
	resp, err := c.probeHTTP.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, false
	}
	var ms struct {
		Responses []struct {
			Propstat []struct {
				Prop struct {
					ContentLength int64 `xml:"getcontentlength"`
				} `xml:"prop"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	if err := xml.NewDecoder(resp.Body).Decode(&ms); err != nil {
		return 0, false
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if ps.Prop.ContentLength > 0 {
				return ps.Prop.ContentLength, true
			}
		}
	}
	return 0, false
}

func (c *Client) uploadFileStream(ctx context.Context, localPath, relPath string, size int64) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.buildURL(relPath), f)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	c.setAuth(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("PUT HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) buildURL(relPath string) string {
	base := strings.TrimRight(strings.TrimSpace(c.cfg.URL), "/")
	target := strings.Trim(strings.ReplaceAll(c.cfg.TargetPath, "\\", "/"), "/")
	rel := strings.Trim(strings.ReplaceAll(relPath, "\\", "/"), "/")

	var segs []string
	if target != "" {
		segs = append(segs, strings.Split(target, "/")...)
	}
	if rel != "" {
		segs = append(segs, strings.Split(rel, "/")...)
	}
	encoded := make([]string, 0, len(segs))
	for _, s := range segs {
		if s != "" {
			encoded = append(encoded, url.PathEscape(s))
		}
	}
	if len(encoded) == 0 {
		return base + "/"
	}
	return base + "/" + strings.Join(encoded, "/")
}

func (c *Client) setAuth(req *http.Request) {
	if c.cfg.Username != "" || c.cfg.Password != "" {
		req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	}
}

func removeEmptyDirs(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != root {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		entries, err := os.ReadDir(dirs[i])
		if err == nil && len(entries) == 0 {
			_ = os.Remove(dirs[i])
		}
	}
}
