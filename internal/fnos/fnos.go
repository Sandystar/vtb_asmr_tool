package fnos

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"vtb-asmr-tool/internal/config"
)

const (
	defaultUA     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	fileEndpoint  = "/app-baidu-netdisk/api/v1/p/rest/2.0/xpan/file"
	shareEndpoint = "/app-baidu-netdisk/api/v1/p/apaas/1.0/share"
)

var (
	ErrAuthExpired = errors.New("FNOS authentication expired")
)

type AuthResult struct {
	Cookie   string `json:"cookie"`
	DeviceID string `json:"device_id"`
	AppID    string `json:"appid"`
}

type FileTask struct {
	TaskID     string  `json:"task_id"`
	Name       string  `json:"name"`
	TargetPath string  `json:"target_path"`
	Status     string  `json:"status"`
	RawStatus  int     `json:"raw_status"`
	Progress   float64 `json:"progress"`
	TotalSize  int64   `json:"total_size"`
	FinishSize int64   `json:"finish_size"`
	Speed      int64   `json:"speed"`
}

type Client struct {
	cfg        config.FnosConfig
	proxyURL   string
	httpClient *http.Client
}

func NewClient(cfg config.FnosConfig, proxyURL string) *Client {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: !cfg.VerifySSL},
		Proxy:           config.ResolveProxyFunc(cfg.UseSystemProxy, proxyURL),
	}
	return &Client{
		cfg:      cfg,
		proxyURL: proxyURL,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: tr,
		},
	}
}

func (c *Client) Config() config.FnosConfig {
	return c.cfg
}

// LoginPureGo performs the native FNOS WebSocket RSA+AES login and exchanges
// the login ticket via POST /app/ticket for an HttpOnly `ost` cookie.
// Zero browser/Chromium required.
func (c *Client) LoginPureGo(ctx context.Context) (AuthResult, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(c.cfg.BaseURL), "/")
	if baseURL == "" {
		return AuthResult{}, errors.New("FNOS base_url is empty")
	}
	if strings.TrimSpace(c.cfg.Username) == "" || strings.TrimSpace(c.cfg.Password) == "" {
		return AuthResult{}, errors.New("FNOS username or password is empty")
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return AuthResult{}, fmt.Errorf("invalid FNOS base_url: %w", err)
	}
	wsScheme := "ws"
	if u.Scheme == "https" {
		wsScheme = "wss"
	}
	wsURL := fmt.Sprintf("%s://%s/websocket?type=main", wsScheme, u.Host)

	dialer := websocket.Dialer{
		TLSClientConfig:  &tls.Config{InsecureSkipVerify: !c.cfg.VerifySSL},
		HandshakeTimeout: 15 * time.Second,
		Proxy:            config.ResolveProxyFunc(c.cfg.UseSystemProxy, c.proxyURL),
	}

	conn, _, err := dialer.DialContext(ctx, wsURL, http.Header{
		"Origin":     []string{baseURL},
		"User-Agent": []string{defaultUA},
	})
	if err != nil {
		return AuthResult{}, fmt.Errorf("connect FNOS websocket: %w", err)
	}
	defer conn.Close()

	// Step 1: Request RSA public key + session id (si)
	reqID1 := randomHex(14)
	if err := conn.WriteJSON(map[string]any{
		"reqid": reqID1,
		"req":   "util.crypto.getRSAPub",
	}); err != nil {
		return AuthResult{}, fmt.Errorf("send getRSAPub: %w", err)
	}

	var pubResp struct {
		Pub string `json:"pub"`
		SI  string `json:"si"`
	}
	if err := readWSJSON(ctx, conn, &pubResp); err != nil {
		return AuthResult{}, fmt.Errorf("read getRSAPub response: %w", err)
	}
	if pubResp.Pub == "" {
		return AuthResult{}, errors.New("FNOS returned empty RSA public key")
	}

	// Step 2: Generate 32-char ASCII AES key + 16-byte IV, RSA-encrypt key, AES-CBC encrypt user.login
	aesKeyStr := randomASCII(32)
	iv := make([]byte, 16)
	if _, err := rand.Read(iv); err != nil {
		return AuthResult{}, err
	}

	rsaEncryptedKey, err := encryptRSA(pubResp.Pub, []byte(aesKeyStr))
	if err != nil {
		return AuthResult{}, fmt.Errorf("RSA encrypt key: %w", err)
	}

	loginReq := map[string]any{
		"reqid":      randomHex(14),
		"req":        "user.login",
		"user":       c.cfg.Username,
		"password":   c.cfg.Password,
		"stay":       true,
		"deviceType": "Browser",
		"deviceName": "vtb-asmr-tool",
		"ver":        2,
	}
	if pubResp.SI != "" {
		loginReq["si"] = pubResp.SI
	}
	loginPlain, err := json.Marshal(loginReq)
	if err != nil {
		return AuthResult{}, err
	}
	aesCipher, err := encryptAESCBC(loginPlain, []byte(aesKeyStr), iv)
	if err != nil {
		return AuthResult{}, fmt.Errorf("AES encrypt login: %w", err)
	}

	if err := conn.WriteJSON(map[string]any{
		"req": "encrypted",
		"iv":  base64.StdEncoding.EncodeToString(iv),
		"rsa": base64.StdEncoding.EncodeToString(rsaEncryptedKey),
		"aes": base64.StdEncoding.EncodeToString(aesCipher),
	}); err != nil {
		return AuthResult{}, fmt.Errorf("send encrypted login: %w", err)
	}

	var loginResp map[string]any
	if err := readWSJSON(ctx, conn, &loginResp); err != nil {
		return AuthResult{}, fmt.Errorf("read login response: %w", err)
	}
	if res, _ := loginResp["result"].(string); res != "succ" {
		return AuthResult{}, fmt.Errorf("FNOS login rejected: %v", loginResp)
	}

	var cookieHeader string
	if ticket, ok := loginResp["ticket"].(string); ok && ticket != "" {
		// Step 3: Exchange ticket via POST /app/ticket -> Set-Cookie: ost=...
		ostCookie, err := c.exchangeTicket(ctx, baseURL, ticket)
		if err != nil {
			return AuthResult{}, err
		}
		cookieHeader = "language=zh-CN; ost=" + ostCookie
	} else if tok, ok := loginResp["token"].(string); ok && tok != "" {
		// Legacy FNOS fallback
		cookieHeader = "language=zh-CN; fnos-token=" + tok
	} else {
		return AuthResult{}, errors.New("FNOS login succeeded but returned neither ticket nor token")
	}

	c.cfg.Cookie = cookieHeader

	// Step 4: Fetch Baidu Netdisk deviceId & appId from /app-baidu-netdisk/api/v1/user/info
	deviceID := c.cfg.DeviceID
	appID := c.cfg.AppID
	if info, err := c.requestJSON(ctx, http.MethodGet, "/app-baidu-netdisk/api/v1/user/info", nil, nil, nil); err == nil {
		if d := findNestedString(info, "deviceId"); d != "" {
			deviceID = d
		}
		if a := findNestedString(info, "appId"); a != "" {
			appID = a
		}
	}
	c.cfg.DeviceID = deviceID
	if appID != "" {
		c.cfg.AppID = appID
	}

	// Step 5: Verify Baidu Netdisk access
	if err := c.CheckAuth(ctx); err != nil {
		return AuthResult{
			Cookie:   cookieHeader,
			DeviceID: deviceID,
			AppID:    c.cfg.AppID,
		}, fmt.Errorf("FNOS 登录成功，但百度网盘应用尚未授权或验证失败: %w", err)
	}

	return AuthResult{
		Cookie:   cookieHeader,
		DeviceID: deviceID,
		AppID:    c.cfg.AppID,
	}, nil
}

func (c *Client) exchangeTicket(ctx context.Context, baseURL, ticket string) (string, error) {
	body, _ := json.Marshal(map[string]string{"ticket": ticket})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/app/ticket", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Origin", baseURL)
	req.Header.Set("Referer", baseURL+"/login")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("POST /app/ticket failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("POST /app/ticket returned HTTP %d", resp.StatusCode)
	}
	for _, ck := range resp.Cookies() {
		if ck.Name == "ost" && ck.Value != "" {
			return ck.Value, nil
		}
	}
	return "", errors.New("POST /app/ticket did not set ost cookie")
}

// EnsureAuth verifies current cookie or automatically refreshes via pure-Go Login.
func (c *Client) EnsureAuth(ctx context.Context) (AuthResult, bool, error) {
	if strings.TrimSpace(c.cfg.Cookie) != "" {
		if err := c.CheckAuth(ctx); err == nil {
			return AuthResult{
				Cookie:   c.cfg.Cookie,
				DeviceID: c.cfg.DeviceID,
				AppID:    c.cfg.AppID,
			}, false, nil
		}
	}
	res, err := c.LoginPureGo(ctx)
	return res, true, err
}

func (c *Client) CheckAuth(ctx context.Context) error {
	_, err := c.listFiles(ctx, "/", 1, 1)
	return err
}

func (c *Client) CreateFolder(ctx context.Context, folderPath string) error {
	p := NormalizeNetdiskPath(folderPath)
	if p == "/" {
		return errors.New("cannot create root folder")
	}
	form := url.Values{}
	form.Set("path", p)
	form.Set("isdir", "1")
	form.Set("rtype", "0")
	_, err := c.checkedRequest(ctx, "创建目录", http.MethodPost, fileEndpoint, url.Values{"method": {"create"}}, form, nil)
	return err
}

func (c *Client) TransferShareAll(ctx context.Context, shareURL, toPath string) error {
	shortURL, pwd, err := ParseShareURL(shareURL)
	if err != nil {
		return err
	}
	// 1. Verify share
	vParams := url.Values{
		"short_url": {shortURL},
		"appid":     {c.cfg.AppID},
		"product":   {c.cfg.Product},
	}
	vForm := url.Values{"pwd": {pwd}}
	verifyResp, err := c.checkedRequest(ctx, "验证分享链接", http.MethodPost, shareEndpoint+"/verify", vParams, vForm, nil)
	if err != nil {
		return err
	}
	spwd := extractSpwd(verifyResp)
	if spwd == "" {
		return errors.New("验证分享链接失败: 响应缺少 spwd")
	}

	// 2. List share files
	var fsids []string
	seen := make(map[string]struct{})
	for page := 1; ; page++ {
		lForm := url.Values{
			"page_size":  {"100"},
			"t":          {strconv.FormatInt(time.Now().UnixMilli(), 10)},
			"dir":        {"/"},
			"order_by":   {"time"},
			"desc_order": {"1"},
			"spwd":       {spwd},
			"page":       {strconv.Itoa(page)},
		}
		listResp, err := c.checkedRequest(ctx, "列出分享资源", http.MethodPost, shareEndpoint+"/list", vParams, lForm, nil)
		if err != nil {
			return err
		}
		items := extractItems(listResp)
		for _, item := range items {
			id := extractFSID(item)
			if id != "" {
				if _, ok := seen[id]; !ok {
					seen[id] = struct{}{}
					fsids = append(fsids, id)
				}
			}
		}
		if len(items) < 100 {
			break
		}
	}
	if len(fsids) == 0 {
		return errors.New("分享链接中没有可转存资源")
	}

	// 3. Transfer
	fsidJSON, _ := json.Marshal(fsids)
	tParams := url.Values{
		"short_url": {shortURL},
		"device_id": {c.cfg.DeviceID},
		"appid":     {c.cfg.AppID},
		"product":   {c.cfg.Product},
	}
	tForm := url.Values{
		"fsid_list": {string(fsidJSON)},
		"to_path":   {NormalizeNetdiskPath(toPath)},
		"spwd":      {spwd},
		"async":     {"0"},
		"ondup":     {"newcopy"},
	}
	_, err = c.checkedRequest(ctx, "转存分享资源", http.MethodPost, shareEndpoint+"/transfer", tParams, tForm, nil)
	return err
}

func (c *Client) DownloadByPaths(ctx context.Context, nasTargetPath string, netdiskPaths []string) error {
	if strings.TrimSpace(nasTargetPath) == "" || len(netdiskPaths) == 0 {
		return errors.New("NAS target path and netdisk paths are required")
	}
	resolved, failed, err := c.ResolveFileIDs(ctx, netdiskPaths)
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		return fmt.Errorf("无法解析网盘路径: %s", strings.Join(failed, ", "))
	}
	ids := make([]int64, 0, len(resolved))
	for _, p := range netdiskPaths {
		if id, ok := resolved[NormalizeNetdiskPath(p)]; ok {
			ids = append(ids, id)
		}
	}
	body := map[string]any{
		"targetPath": nasTargetPath,
		"fsIds":      ids,
		"rtype":      1,
	}
	_, err = c.checkedRequest(ctx, "提交 NAS 下载", http.MethodPost, "/app-baidu-netdisk/api/v1/fileTask/downloadToNas", nil, nil, body)
	return err
}

func (c *Client) ResolveFileIDs(ctx context.Context, pathList []string) (map[string]int64, []string, error) {
	pending := make(map[string]map[string][]string)
	var failed []string
	for _, raw := range pathList {
		p := NormalizeNetdiskPath(raw)
		name := path.Base(p)
		parent := path.Dir(p)
		if p == "/" || name == "" || name == "." || name == "/" {
			failed = append(failed, raw)
			continue
		}
		if pending[parent] == nil {
			pending[parent] = make(map[string][]string)
		}
		pending[parent][name] = append(pending[parent][name], p)
	}

	resolved := make(map[string]int64)
	for parent, targets := range pending {
		unresolved := make(map[string]bool, len(targets))
		for name := range targets {
			unresolved[name] = true
		}
		for page := 1; len(unresolved) > 0; page++ {
			payload, err := c.listFiles(ctx, parent, page, 1000)
			if err != nil {
				return resolved, failed, err
			}
			items := extractItems(payload)
			if len(items) == 0 {
				break
			}
			for _, item := range items {
				name, _ := item["server_filename"].(string)
				if !unresolved[name] {
					continue
				}
				idStr := extractFSID(item)
				id, err := strconv.ParseInt(idStr, 10, 64)
				if err != nil {
					continue
				}
				for _, orig := range targets[name] {
					resolved[orig] = id
				}
				delete(unresolved, name)
			}
			if len(items) < 1000 {
				break
			}
		}
		for name := range unresolved {
			failed = append(failed, targets[name]...)
		}
	}
	return resolved, failed, nil
}

// ListDownloadTasks queries FNOS Baidu Netdisk fileTask/list (running + completed).
func (c *Client) ListDownloadTasks(ctx context.Context) ([]FileTask, error) {
	running, err := c.listFileTasksByType(ctx, 2, 1)
	if err != nil {
		return nil, err
	}
	completed, _ := c.listFileTasksByType(ctx, 2, 2)
	return append(running, completed...), nil
}

// ListRunningDownloadTasks queries only active/running download tasks (transferType=2, listType=1).
func (c *Client) ListRunningDownloadTasks(ctx context.Context) ([]FileTask, error) {
	return c.listFileTasksByType(ctx, 2, 1)
}

func (c *Client) listFileTasksByType(ctx context.Context, transferType, listType int) ([]FileTask, error) {
	payload, err := c.checkedRequest(ctx, "查询下载任务列表", http.MethodPost, "/app-baidu-netdisk/api/v1/fileTask/list", nil, nil, map[string]any{
		"transferType": transferType,
		"listType":     listType,
		"page":         1,
		"pageSize":     100,
		"sortBy":       "name",
		"order":        "desc",
	})
	if err != nil {
		return nil, err
	}
	items := extractTaskItems(payload)
	tasks := make([]FileTask, 0, len(items))
	for _, it := range items {
		t := FileTask{
			TaskID:     firstNonEmptyStr(it, "id", "fileTaskId", "taskId"),
			Name:       firstNonEmptyStr(it, "name", "fileName", "server_filename"),
			TargetPath: firstNonEmptyStr(it, "targetPath", "localPath", "path"),
			RawStatus:  int(firstInt64(it, "status", "state")),
			TotalSize:  firstInt64(it, "totalSize", "size", "fileSize"),
			FinishSize: firstInt64(it, "finishSize", "completedSize", "downloadSize", "transferredSize"),
			Speed:      firstInt64(it, "speed", "downloadSpeed"),
		}
		if t.TotalSize > 0 {
			t.Progress = float64(t.FinishSize) / float64(t.TotalSize) * 100
			if t.Progress > 100 {
				t.Progress = 100
			}
		} else if listType == 2 {
			t.Progress = 100
		}
		t.Status = mapTaskStatus(t.RawStatus, firstNonEmptyStr(it, "statusText"))
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func (c *Client) listFiles(ctx context.Context, dir string, page, pageSize int) (map[string]any, error) {
	params := url.Values{
		"method": {"list"},
		"web":    {"1"},
		"num":    {strconv.Itoa(pageSize)},
		"dir":    {dir},
		"order":  {"name"},
		"desc":   {"0"},
		"page":   {strconv.Itoa(page)},
	}
	return c.checkedRequest(ctx, "列出网盘目录", http.MethodGet, fileEndpoint, params, nil, nil)
}

func (c *Client) checkedRequest(
	ctx context.Context,
	action, method, endpoint string,
	params url.Values,
	form url.Values,
	jsonBody any,
) (map[string]any, error) {
	payload, err := c.requestJSON(ctx, method, endpoint, params, form, jsonBody)
	if err != nil {
		return nil, err
	}
	code, ok := extractCode(payload)
	if !ok {
		return nil, fmt.Errorf("%s失败: 响应缺少状态码", action)
	}
	if code != 0 {
		if code == 401 || code == 403 || code == -6 || code == 110 || code == 111 {
			return nil, fmt.Errorf("%s失败: %w (code=%d)", action, ErrAuthExpired, code)
		}
		return nil, fmt.Errorf("%s失败: code=%d msg=%v", action, code, payload["msg"])
	}
	return payload, nil
}

func (c *Client) requestJSON(
	ctx context.Context,
	method, endpoint string,
	params url.Values,
	form url.Values,
	jsonBody any,
) (map[string]any, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(c.cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, errors.New("FNOS base_url is empty")
	}
	fullURL := baseURL + "/" + strings.TrimLeft(endpoint, "/")
	if len(params) > 0 {
		fullURL += "?" + params.Encode()
	}

	var bodyReader io.Reader
	contentType := ""
	if form != nil {
		bodyReader = strings.NewReader(form.Encode())
		contentType = "application/x-www-form-urlencoded;charset=UTF-8"
	} else if jsonBody != nil {
		b, err := json.Marshal(jsonBody)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
		contentType = "application/json"
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", defaultUA)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	cookie := strings.TrimSpace(c.cfg.Cookie)
	if cookie != "" {
		if strings.Contains(cookie, "=") {
			req.Header.Set("Cookie", cookie)
			if tok := cookieValue(cookie, "fnos-token"); tok != "" {
				req.Header.Set("Authorization", "trim "+tok)
			}
		} else {
			req.Header.Set("Cookie", "fnos-token="+cookie)
			req.Header.Set("Authorization", "trim "+cookie)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("FNOS 网络请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrAuthExpired
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("FNOS HTTP %d", resp.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("FNOS 返回了无效 JSON: %w", err)
	}
	return payload, nil
}

// ParseShareURL extracts short_url (without leading '1') and pwd from a Baidu Netdisk share URL.
func ParseShareURL(raw string) (string, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", fmt.Errorf("无效的分享链接: %s", raw)
	}
	pwd := strings.TrimSpace(u.Query().Get("pwd"))
	var shortURL string
	if strings.Contains(u.Path, "/s/") {
		parts := strings.SplitN(u.Path, "/s/", 2)
		seg := strings.Trim(parts[1], "/")
		if slash := strings.Index(seg, "/"); slash != -1 {
			seg = seg[:slash]
		}
		shortURL = strings.TrimPrefix(seg, "1")
	} else if surl := u.Query().Get("surl"); surl != "" {
		shortURL = strings.TrimPrefix(strings.TrimSpace(surl), "1")
	}
	if shortURL == "" {
		return "", "", fmt.Errorf("无法从分享链接提取 short_url: %s", raw)
	}
	return shortURL, pwd, nil
}

func NormalizeNetdiskPath(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" {
		return "/"
	}
	cleaned := path.Clean("/" + p)
	return cleaned
}

func SafeSegment(s string) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_").Replace(s)
	if s == "" || s == "." || s == ".." {
		return "unknown"
	}
	return s
}

func readWSJSON(ctx context.Context, conn *websocket.Conn, out any) error {
	deadline := time.Now().Add(15 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	_, msg, err := conn.ReadMessage()
	if err != nil {
		return err
	}
	// Strip optional HMAC signature prefix before '{'
	if idx := bytes.IndexByte(msg, '{'); idx > 0 {
		msg = msg[idx:]
	}
	return json.Unmarshal(msg, out)
}

func encryptRSA(pubPEM string, plain []byte) ([]byte, error) {
	block, _ := pem.Decode([]byte(pubPEM))
	if block == nil {
		return nil, errors.New("invalid PEM public key")
	}
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	pub, ok := pubAny.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("public key is not RSA")
	}
	return rsa.EncryptPKCS1v15(rand.Reader, pub, plain)
}

func encryptAESCBC(plain, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	bs := block.BlockSize()
	padLen := bs - (len(plain) % bs)
	padded := make([]byte, len(plain)+padLen)
	copy(padded, plain)
	for i := len(plain); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return out, nil
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randomASCII(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func cookieValue(header, name string) string {
	for _, part := range strings.Split(header, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && strings.TrimSpace(k) == name {
			v = strings.TrimSpace(v)
			if v != "" && !strings.EqualFold(v, "undefined") && !strings.EqualFold(v, "null") {
				return v
			}
		}
	}
	return ""
}

func extractCode(payload map[string]any) (int, bool) {
	for _, k := range []string{"errno", "code"} {
		if raw, ok := payload[k]; ok && raw != nil {
			switch v := raw.(type) {
			case float64:
				return int(v), true
			case int:
				return v, true
			case string:
				if n, err := strconv.Atoi(v); err == nil {
					return n, true
				}
			}
		}
	}
	return 0, false
}

func extractItems(payload map[string]any) []map[string]any {
	var rawList any
	if data, ok := payload["data"].(map[string]any); ok {
		rawList = data["list"]
	}
	if rawList == nil {
		rawList = payload["list"]
	}
	arr, ok := rawList.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, el := range arr {
		if m, ok := el.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func extractTaskItems(payload map[string]any) []map[string]any {
	if items := extractItems(payload); len(items) > 0 {
		return items
	}
	if data, ok := payload["data"].([]any); ok {
		out := make([]map[string]any, 0, len(data))
		for _, el := range data {
			if m, ok := el.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	if data, ok := payload["data"].(map[string]any); ok {
		for _, k := range []string{"tasks", "records", "items", "rows"} {
			if arr, ok := data[k].([]any); ok {
				out := make([]map[string]any, 0, len(arr))
				for _, el := range arr {
					if m, ok := el.(map[string]any); ok {
						out = append(out, m)
					}
				}
				return out
			}
		}
	}
	return nil
}

func extractFSID(item map[string]any) string {
	for _, k := range []string{"fsid", "fs_id"} {
		if raw, ok := item[k]; ok && raw != nil {
			switch v := raw.(type) {
			case float64:
				return strconv.FormatInt(int64(v), 10)
			case int64:
				return strconv.FormatInt(v, 10)
			case string:
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

func extractSpwd(payload map[string]any) string {
	for _, k := range []string{"spwd", "randsk"} {
		if s, ok := payload[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if data, ok := payload["data"].(map[string]any); ok {
		for _, k := range []string{"spwd", "randsk"} {
			if s, ok := data[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func findNestedString(v any, key string) string {
	switch cur := v.(type) {
	case map[string]any:
		if raw, ok := cur[key]; ok && raw != nil {
			if s := strings.TrimSpace(fmt.Sprint(raw)); s != "" {
				return s
			}
		}
		for _, val := range cur {
			if s := findNestedString(val, key); s != "" {
				return s
			}
		}
	case []any:
		for _, val := range cur {
			if s := findNestedString(val, key); s != "" {
				return s
			}
		}
	}
	return ""
}

func firstNonEmptyStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if raw, ok := m[k]; ok && raw != nil {
			if s := strings.TrimSpace(fmt.Sprint(raw)); s != "" && s != "<nil>" {
				return s
			}
		}
	}
	return ""
}

func firstInt64(m map[string]any, keys ...string) int64 {
	for _, k := range keys {
		if raw, ok := m[k]; ok && raw != nil {
			switch v := raw.(type) {
			case float64:
				return int64(v)
			case int64:
				return v
			case int:
				return int64(v)
			case string:
				if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
					return n
				}
			}
		}
	}
	return 0
}

func mapTaskStatus(code int, text string) string {
	if text != "" {
		return text
	}
	// FNOS Baidu Netdisk Wt enum: 0=PENDING, 1=WAITING, 3=RUNNING, 4=PAUSED, 5=COMPLETED, 6=FAILED
	switch code {
	case 0:
		return "pending"
	case 1:
		return "waiting"
	case 3:
		return "downloading"
	case 4:
		return "paused"
	case 5:
		return "completed"
	case 6:
		return "failed"
	default:
		return fmt.Sprintf("status_%d", code)
	}
}
