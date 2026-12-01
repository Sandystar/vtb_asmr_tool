package scraper

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"vtb-asmr-tool/internal/config"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var (
	ErrAuthRequired = errors.New("site authentication required")
	reDate          = regexp.MustCompile(`(20\d{2})[-/.](\d{1,2})[-/.](\d{1,2})`)
	reURL           = regexp.MustCompile(`https?://[^\s"'<>]+`)
)

type DownloadLinkItem struct {
	LinkType string `json:"link_type"`
	LinkURL  string `json:"link_url"`
	LinkText string `json:"link_text"`
}

type CoverItem struct {
	PostID        string   `json:"post_id"`
	Title         string   `json:"title"`
	DetailURL     string   `json:"detail_url"`
	CoverImageURL string   `json:"cover_image_url"`
	Excerpt       string   `json:"excerpt"`
	PublishedAt   string   `json:"published_at"`
	PriceLabel    string   `json:"price_label"`
	Tags          []string `json:"tags"`
}

type PaginationItem struct {
	PageNumber int    `json:"page_number"`
	PageURL    string `json:"page_url"`
	IsActive   bool   `json:"is_active"`
}

type TagPageResult struct {
	PageURL         string           `json:"page_url"`
	TagName         string           `json:"tag_name"`
	CoverItems      []CoverItem      `json:"cover_items"`
	PaginationItems []PaginationItem `json:"pagination_items"`
}

type DetailPageResult struct {
	PageURL           string             `json:"page_url"`
	Title             string             `json:"title"`
	PublishedAt       string             `json:"published_at"`
	Excerpt           string             `json:"excerpt"`
	Tags              []string           `json:"tags"`
	AccessStatus      string             `json:"access_status"`
	AccessMessage     string             `json:"access_message"`
	HiddenContentHTML string             `json:"hidden_content_html"`
	HiddenContentText string             `json:"hidden_content_text"`
	DownloadLinks     []DownloadLinkItem `json:"download_links"`
	ExtractionCode    string             `json:"extraction_code"`
	ArchivePassword   string             `json:"archive_password"`
}

type SavedDetailRecord struct {
	PostID           string           `json:"post_id"`
	SaveTimestamp    int64            `json:"save_timestamp"`
	CoverItem        CoverItem        `json:"cover_item"`
	DetailPageResult DetailPageResult `json:"detail_page_result"`
}

type LogRecord struct {
	TagName             string             `json:"tag_name"`
	PublishedAt         string             `json:"published_at"`
	SavedDetailFilePath string             `json:"saved_detail_file_path"`
	DownloadLinks       []DownloadLinkItem `json:"download_links"`
	ArchivePassword     string             `json:"archive_password,omitempty"`
}

type TargetCrawlSummary struct {
	TagName            string `json:"tag_name"`
	CrawlMode          string `json:"crawl_mode"`
	PageOrder          string `json:"page_order"`
	ProcessedPageCount int    `json:"processed_page_count"`
	ProcessedCovers    int    `json:"processed_cover_count"`
	SavedDetailCount   int    `json:"saved_detail_count"`
	SkippedArchived    int    `json:"skipped_archived_count"`
	ArchiveAddedCount  int    `json:"archive_added_count"`
	StoppedReason      string `json:"stopped_reason"`
	ErrorMessage       string `json:"error_message,omitempty"`
}

type BatchCrawlResult struct {
	Summaries     []TargetCrawlSummary `json:"crawl_summaries"`
	FailedTags    []string             `json:"failed_tag_names"`
	LogFilePath   string               `json:"log_file_path"`
	Records       []LogRecord          `json:"records"`
	StoppedReason string               `json:"stopped_reason"`
	TotalSaved    int                  `json:"total_saved"`
}

type ProgressFunc func(tagName, message string)

type Client struct {
	cfg        config.SiteConfig
	httpClient *http.Client
	jar        *cookiejar.Jar
}

func NewClient(cfg config.SiteConfig, proxyURL string) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	timeout := time.Duration(cfg.RequestTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: false},
		Proxy:           config.ResolveProxyFunc(cfg.UseSystemProxy, proxyURL),
	}
	c := &Client{
		cfg: cfg,
		jar: jar,
		httpClient: &http.Client{
			Jar:       jar,
			Timeout:   timeout,
			Transport: tr,
		},
	}
	if strings.TrimSpace(cfg.CookieHeader) != "" {
		c.loadCookieHeader(cfg.BaseURL, cfg.CookieHeader)
	}
	return c, nil
}

func (c *Client) loadCookieHeader(baseURL, header string) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return
	}
	var cookies []*http.Cookie
	for _, part := range strings.Split(header, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && strings.TrimSpace(k) != "" {
			cookies = append(cookies, &http.Cookie{
				Name:   strings.TrimSpace(k),
				Value:  strings.TrimSpace(v),
				Domain: u.Hostname(),
				Path:   "/",
			})
		}
	}
	c.jar.SetCookies(u, cookies)
}

func (c *Client) CookieHeader() string {
	u, err := url.Parse(c.cfg.BaseURL)
	if err != nil {
		return ""
	}
	cookies := c.jar.Cookies(u)
	parts := make([]string, 0, len(cookies))
	for _, ck := range cookies {
		if ck.Name != "" {
			parts = append(parts, ck.Name+"="+ck.Value)
		}
	}
	return strings.Join(parts, "; ")
}

func (c *Client) HasLoggedInCookie() bool {
	u, err := url.Parse(c.cfg.BaseURL)
	if err != nil {
		return false
	}
	for _, ck := range c.jar.Cookies(u) {
		if strings.HasPrefix(ck.Name, "wordpress_logged_in_") && ck.Value != "" {
			return true
		}
	}
	return false
}

// Login authenticates against WordPress login form via pure HTTP POST.
func (c *Client) Login(ctx context.Context) (string, error) {
	if strings.TrimSpace(c.cfg.Username) == "" || strings.TrimSpace(c.cfg.Password) == "" {
		return "", errors.New("site username or password is empty")
	}
	baseURL := strings.TrimRight(c.cfg.BaseURL, "/")
	loginURL := strings.TrimSpace(c.cfg.LoginURL)
	if loginURL == "" {
		loginURL = baseURL + "/login"
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	c.jar.SetCookies(u, []*http.Cookie{
		{Name: "wordpress_test_cookie", Value: "WP%20Cookie%20check", Path: "/", Domain: u.Hostname()},
	})

	form := url.Values{}
	form.Set("log", c.cfg.Username)
	form.Set("pwd", c.cfg.Password)
	form.Set("rememberme", "forever")
	form.Set("wp-submit", "登录")
	form.Set("redirect_to", baseURL+"/")
	form.Set("testcookie", "1")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Origin", baseURL)
	req.Header.Set("Referer", loginURL)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("site login request failed: %w", err)
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))

	if !c.HasLoggedInCookie() {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(bodyBytes)))
		if err == nil {
			if errMsg := strings.TrimSpace(doc.Find("#login_error").Text()); errMsg != "" {
				return "", fmt.Errorf("site login failed: %s", errMsg)
			}
		}
		return "", fmt.Errorf("site login failed: no wordpress_logged_in cookie returned (status=%d)", resp.StatusCode)
	}
	return c.CookieHeader(), nil
}

// EnsureAuthenticated checks current cookies and performs HTTP login if needed.
func (c *Client) EnsureAuthenticated(ctx context.Context) (string, error) {
	if c.HasLoggedInCookie() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.cfg.BaseURL, "/")+"/", nil)
		if err == nil {
			req.Header.Set("User-Agent", defaultUserAgent)
			resp, err := c.httpClient.Do(req)
			if err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK && !strings.Contains(resp.Request.URL.Path, "/login") {
					return c.CookieHeader(), nil
				}
			}
		}
	}
	return c.Login(ctx)
}

func (c *Client) fetchHTML(ctx context.Context, pageURL string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", "", fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, pageURL)
	}
	finalURL := resp.Request.URL.String()
	if strings.Contains(resp.Request.URL.Path, "/login") {
		return "", finalURL, ErrAuthRequired
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", finalURL, err
	}
	return string(body), finalURL, nil
}

func (c *Client) ScrapeTagPage(ctx context.Context, pageURL string) (TagPageResult, error) {
	htmlStr, finalURL, err := c.fetchHTML(ctx, pageURL)
	if err != nil {
		return TagPageResult{}, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlStr))
	if err != nil {
		return TagPageResult{}, err
	}
	if doc.Find(".archive-title").Length() == 0 {
		return TagPageResult{}, fmt.Errorf("unexpected tag page structure at %s", finalURL)
	}

	tagName := strings.TrimSpace(doc.Find(".archive-title").First().Text())
	var covers []CoverItem
	doc.Find("#posts .post.grid").Each(func(_ int, s *goquery.Selection) {
		postID, _ := s.Attr("data-id")
		titleAnchor := s.Find("h3 a").First()
		detailURL, _ := titleAnchor.Attr("href")
		coverImg, _ := s.Find(".img img").First().Attr("src")
		var tags []string
		s.Find(".tag a").Each(func(_ int, ts *goquery.Selection) {
			if t := strings.TrimSpace(ts.Text()); t != "" {
				tags = append(tags, t)
			}
		})
		covers = append(covers, CoverItem{
			PostID:        strings.TrimSpace(postID),
			Title:         strings.TrimSpace(titleAnchor.Text()),
			DetailURL:     strings.TrimSpace(detailURL),
			CoverImageURL: strings.TrimSpace(coverImg),
			Excerpt:       strings.TrimSpace(s.Find(".excerpt").First().Text()),
			PublishedAt:   normalizeWhitespace(s.Find(".grid-meta .time").First().Text()),
			PriceLabel:    normalizeWhitespace(s.Find(".grid-meta .price").First().Text()),
			Tags:          tags,
		})
	})

	pagination := extractPagination(doc, finalURL)
	return TagPageResult{
		PageURL:         finalURL,
		TagName:         tagName,
		CoverItems:      covers,
		PaginationItems: pagination,
	}, nil
}

func (c *Client) ScrapeDetailPage(ctx context.Context, pageURL string) (DetailPageResult, error) {
	htmlStr, finalURL, err := c.fetchHTML(ctx, pageURL)
	if err != nil {
		return DetailPageResult{}, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlStr))
	if err != nil {
		return DetailPageResult{}, err
	}
	if doc.Find(".article-title").Length() == 0 {
		return DetailPageResult{}, fmt.Errorf("unexpected detail page structure at %s", finalURL)
	}

	accessStatus, accessMsg, hiddenHTML, hiddenText := c.revealHiddenContent(ctx, doc, finalURL)
	if accessStatus == "available" && hiddenHTML == "" {
		// Re-fetch after epd_see AJAX unlock
		htmlStr, finalURL, err = c.fetchHTML(ctx, pageURL)
		if err == nil {
			if doc2, err2 := goquery.NewDocumentFromReader(strings.NewReader(htmlStr)); err2 == nil {
				doc = doc2
				if view := doc.Find(".erphpdown-content-view").First(); view.Length() > 0 {
					hiddenHTML, _ = view.Html()
					hiddenText = strings.TrimSpace(view.Text())
				}
			}
		}
	}

	links := c.extractDownloadLinks(doc, hiddenText)
	return DetailPageResult{
		PageURL:           finalURL,
		Title:             normalizeWhitespace(doc.Find(".article-title").First().Text()),
		PublishedAt:       extractPublishedAt(doc),
		Excerpt:           extractExcerpt(doc),
		Tags:              extractArticleTags(doc),
		AccessStatus:      accessStatus,
		AccessMessage:     accessMsg,
		HiddenContentHTML: hiddenHTML,
		HiddenContentText: hiddenText,
		DownloadLinks:     links,
		ExtractionCode:    extractLabeledValue(hiddenText, "提取码："),
		ArchivePassword:   extractLabeledValue(hiddenText, "解压密码："),
	}, nil
}

func (c *Client) revealHiddenContent(ctx context.Context, doc *goquery.Document, pageURL string) (string, string, string, string) {
	if view := doc.Find(".erphpdown-content-view").First(); view.Length() > 0 {
		h, _ := view.Html()
		return "available", "Hidden content already visible.", h, strings.TrimSpace(view.Text())
	}

	btn := doc.Find(".erphpdown-see-btn").First()
	if btn.Length() == 0 {
		return "not_required", "No hidden content gate was detected.", "", ""
	}

	postID, _ := btn.Attr("data-post")
	token, _ := btn.Attr("data-token")
	vip, _ := btn.Attr("data-vip")
	if postID == "" {
		return "unavailable", "Missing data-post on see button", "", ""
	}

	ajaxURL := strings.TrimRight(c.cfg.BaseURL, "/") + "/wp-admin/admin-ajax.php"
	form := url.Values{}
	form.Set("action", "epd_see")
	form.Set("post_id", postID)
	form.Set("vip", vip)
	form.Set("token", token)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ajaxURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "interaction_failed", err.Error(), "", ""
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Referer", pageURL)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "interaction_failed", err.Error(), "", ""
	}
	defer resp.Body.Close()

	var payload struct {
		Status int    `json:"status"`
		Msg    string `json:"msg"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "unavailable", fmt.Sprintf("invalid epd_see response: %s", string(raw)), "", ""
	}

	switch payload.Status {
	case 200:
		return "available", "Hidden content revealed successfully.", "", ""
	case 202:
		return "membership_required", "抱歉，权限不足！", "", ""
	default:
		msg := payload.Msg
		if msg == "" {
			msg = "查看失败，请检查今天的查看次数是否已用光！"
		}
		return "daily_limit_reached", msg, "", ""
	}
}

func (c *Client) extractDownloadLinks(doc *goquery.Document, hiddenText string) []DownloadLinkItem {
	var links []DownloadLinkItem
	seen := make(map[string]struct{})
	doc.Find(".erphpdown-content-view a").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		href = strings.TrimSpace(href)
		if href == "" || !c.matchesMarker(href) {
			return
		}
		if _, dup := seen[href]; dup {
			return
		}
		seen[href] = struct{}{}
		text := strings.TrimSpace(s.Text())
		if text == "" {
			text = href
		}
		links = append(links, DownloadLinkItem{
			LinkType: "resource",
			LinkURL:  href,
			LinkText: text,
		})
	})
	if len(links) > 0 {
		return links
	}
	for _, candidate := range reURL.FindAllString(hiddenText, -1) {
		u := strings.TrimRight(candidate, ".,;)")
		if !c.matchesMarker(u) {
			continue
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		links = append(links, DownloadLinkItem{
			LinkType: "resource",
			LinkURL:  u,
			LinkText: u,
		})
	}
	return links
}

func (c *Client) matchesMarker(linkURL string) bool {
	for _, m := range c.cfg.ResourceLinkMarkers {
		if m != "" && strings.Contains(linkURL, m) {
			return true
		}
	}
	return false
}

// CrawlTargets crawls a list of VTB targets respecting each target's own CrawlMode & PageOrder.
// Stops remaining targets immediately on daily_limit_reached while preserving all crawled records.
func (c *Client) CrawlTargets(
	ctx context.Context,
	targets []config.VtbTarget,
	workDir string,
	onProgress ProgressFunc,
) (BatchCrawlResult, error) {
	if _, err := c.EnsureAuthenticated(ctx); err != nil {
		return BatchCrawlResult{}, err
	}

	logFileName := time.Now().Format("2006-01-02 15-04-05") + "-" + fmt.Sprintf("%06d", time.Now().Nanosecond()/1000) + ".json"
	logFilePath := filepath.Join(workDir, "logs", logFileName)
	var allRecords []LogRecord

	result := BatchCrawlResult{
		Summaries:     make([]TargetCrawlSummary, 0, len(targets)),
		FailedTags:    []string{},
		LogFilePath:   logFilePath,
		StoppedReason: "completed",
	}

	for _, target := range targets {
		if ctx.Err() != nil {
			result.StoppedReason = "cancelled"
			break
		}
		if !target.Enabled {
			continue
		}
		if onProgress != nil {
			onProgress(target.Name, fmt.Sprintf("开始抓取 (mode=%s, order=%s)", target.CrawlMode, target.PageOrder))
		}

		summary, records, err := c.crawlSingleTarget(ctx, target, workDir, logFilePath, &allRecords, onProgress)
		if err != nil {
			if errors.Is(err, ErrAuthRequired) {
				// Retry once with fresh login
				if _, loginErr := c.Login(ctx); loginErr == nil {
					summary, records, err = c.crawlSingleTarget(ctx, target, workDir, logFilePath, &allRecords, onProgress)
				}
			}
		}
		if err != nil {
			summary.TagName = target.Name
			summary.CrawlMode = string(target.CrawlMode)
			summary.PageOrder = string(target.PageOrder)
			summary.StoppedReason = "error"
			summary.ErrorMessage = err.Error()
			result.FailedTags = append(result.FailedTags, target.Name)
			result.Summaries = append(result.Summaries, summary)
			if onProgress != nil {
				onProgress(target.Name, fmt.Sprintf("抓取失败: %v", err))
			}
			continue
		}

		result.Summaries = append(result.Summaries, summary)
		result.TotalSaved += len(records)

		if summary.StoppedReason == "daily_limit_reached" {
			result.StoppedReason = "daily_limit_reached"
			if onProgress != nil {
				onProgress(target.Name, "触发站点每日查看次数上限，停止抓取剩余主播")
			}
			break
		}
	}

	result.Records = allRecords
	if len(allRecords) > 0 {
		if err := writeJSONFile(logFilePath, allRecords); err != nil {
			return result, fmt.Errorf("write crawl log: %w", err)
		}
	} else {
		result.LogFilePath = ""
	}
	return result, nil
}

func (c *Client) crawlSingleTarget(
	ctx context.Context,
	target config.VtbTarget,
	workDir string,
	logFilePath string,
	allRecords *[]LogRecord,
	onProgress ProgressFunc,
) (TargetCrawlSummary, []LogRecord, error) {
	summary := TargetCrawlSummary{
		TagName:       target.Name,
		CrawlMode:     string(target.CrawlMode),
		PageOrder:     string(target.PageOrder),
		StoppedReason: "completed",
	}

	archivePath := filepath.Join(workDir, "archive", target.Name+".txt")
	archivedIDs, err := loadArchiveIDs(archivePath)
	if err != nil {
		return summary, nil, err
	}

	firstPage, err := c.ScrapeTagPage(ctx, target.URL)
	if err != nil {
		return summary, nil, err
	}

	pageURLs := make([]string, 0, len(firstPage.PaginationItems))
	for _, p := range firstPage.PaginationItems {
		pageURLs = append(pageURLs, p.PageURL)
	}
	if len(pageURLs) == 0 {
		pageURLs = []string{firstPage.PageURL}
	}
	if target.PageOrder == config.PageOrderDescending {
		for i, j := 0, len(pageURLs)-1; i < j; i, j = i+1, j-1 {
			pageURLs[i], pageURLs[j] = pageURLs[j], pageURLs[i]
		}
	}

	var targetRecords []LogRecord
	shouldStop := false

	for idx, pageURL := range pageURLs {
		if ctx.Err() != nil {
			summary.StoppedReason = "cancelled"
			break
		}
		var pageRes TagPageResult
		if pageURL == firstPage.PageURL {
			pageRes = firstPage
		} else {
			pageRes, err = c.ScrapeTagPage(ctx, pageURL)
			if err != nil {
				return summary, targetRecords, err
			}
		}
		summary.ProcessedPageCount++
		if onProgress != nil {
			onProgress(target.Name, fmt.Sprintf("第 %d/%d 页，发现 %d 条封面", idx+1, len(pageURLs), len(pageRes.CoverItems)))
		}

		for _, cover := range pageRes.CoverItems {
			if ctx.Err() != nil {
				summary.StoppedReason = "cancelled"
				shouldStop = true
				break
			}
			summary.ProcessedCovers++
			itemID := cover.PostID
			matchVal := extractIDFromURL(cover.DetailURL)
			if itemID == "" {
				itemID = matchVal
			}
			isArchived := isIDArchived(archivedIDs, itemID, matchVal)

			if target.CrawlMode == config.CrawlModeSkipArchived && isArchived {
				summary.SkippedArchived++
				continue
			}
			if target.CrawlMode == config.CrawlModeUntilArchived && isArchived {
				summary.SkippedArchived++
				summary.StoppedReason = "stopped_on_archived"
				shouldStop = true
				break
			}

			detail, err := c.ScrapeDetailPage(ctx, cover.DetailURL)
			if err != nil {
				return summary, targetRecords, err
			}

			publishedAt := detail.PublishedAt
			if publishedAt == "" {
				publishedAt = normalizePublishedAt(cover.PublishedAt)
			}
			savedPath, err := saveDetailJSON(workDir, target.Name, itemID, publishedAt, cover, detail)
			if err != nil {
				return summary, targetRecords, err
			}
			summary.SavedDetailCount++

			rec := LogRecord{
				TagName:             target.Name,
				PublishedAt:         publishedAt,
				SavedDetailFilePath: savedPath,
				DownloadLinks:       detail.DownloadLinks,
				ArchivePassword:     detail.ArchivePassword,
			}
			targetRecords = append(targetRecords, rec)
			*allRecords = append(*allRecords, rec)
			_ = writeJSONFile(logFilePath, *allRecords)

			if detail.AccessStatus == "available" || detail.AccessStatus == "not_required" {
				if itemID != "" && !archivedIDs[itemID] {
					if err := appendArchiveID(archivePath, itemID); err == nil {
						archivedIDs[itemID] = true
						summary.ArchiveAddedCount++
					}
				}
			}

			if detail.AccessStatus == "daily_limit_reached" {
				summary.StoppedReason = "daily_limit_reached"
				shouldStop = true
				break
			}
		}

		if shouldStop {
			break
		}
	}

	return summary, targetRecords, nil
}

// CountArchived returns the number of archived IDs for a given VTB tag name.
func CountArchived(workDir, tagName string) int {
	ids, err := loadArchiveIDs(filepath.Join(workDir, "archive", tagName+".txt"))
	if err != nil {
		return 0
	}
	return len(ids)
}

func loadArchiveIDs(filePath string) (map[string]bool, error) {
	ids := make(map[string]bool)
	f, err := os.Open(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ids, nil
		}
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			ids[line] = true
		}
	}
	return ids, sc.Err()
}

func appendArchiveID(filePath, id string) error {
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(id + "\n")
	return err
}

func isIDArchived(archived map[string]bool, id, matchVal string) bool {
	candidates := make([]string, 0, 2)
	if id != "" {
		candidates = append(candidates, id)
	}
	if matchVal != "" && matchVal != id {
		candidates = append(candidates, matchVal)
	}
	for _, cand := range candidates {
		if archived[cand] {
			return true
		}
	}
	for existing := range archived {
		for _, cand := range candidates {
			if archiveIDsMatch(existing, cand) {
				return true
			}
		}
	}
	return false
}

func archiveIDsMatch(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if !isDigits(a) || !isDigits(b) {
		return false
	}
	if len(a) > len(b) {
		return strings.HasSuffix(a, b)
	}
	if len(b) > len(a) {
		return strings.HasSuffix(b, a)
	}
	return false
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func saveDetailJSON(workDir, tagName, postID, publishedAt string, cover CoverItem, detail DetailPageResult) (string, error) {
	year, month := "unknown", "00"
	if m := reDate.FindStringSubmatch(publishedAt); len(m) == 4 {
		year = m[1]
		month = fmt.Sprintf("%02s", m[2])
	}
	if postID == "" {
		postID = fmt.Sprintf("%d", time.Now().Unix())
	}
	outPath := filepath.Join(workDir, "save", tagName, year, month, postID+".json")
	rec := SavedDetailRecord{
		PostID:           postID,
		SaveTimestamp:    time.Now().Unix(),
		CoverItem:        cover,
		DetailPageResult: detail,
	}
	if err := writeJSONFile(outPath, rec); err != nil {
		return "", err
	}
	return outPath, nil
}

func writeJSONFile(p string, v any) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func extractPagination(doc *goquery.Document, currentURL string) []PaginationItem {
	numSet := make(map[int]struct{})
	var prefix string
	doc.Find(".pagination li").Each(func(_ int, s *goquery.Selection) {
		txt := normalizeWhitespace(s.Text())
		if n, err := strconv.Atoi(txt); err == nil && n > 0 {
			numSet[n] = struct{}{}
		}
		if a := s.Find("a").First(); a.Length() > 0 {
			if href, ok := a.Attr("href"); ok {
				if n, ok2 := extractPageNum(href); ok2 {
					numSet[n] = struct{}{}
					if prefix == "" {
						prefix = strings.Split(href, fmt.Sprintf("/page/%d", n))[0]
					}
				}
			}
		}
	})
	maxPage := 1
	for n := range numSet {
		if n > maxPage {
			maxPage = n
		}
	}
	if prefix == "" {
		if n, ok := extractPageNum(currentURL); ok {
			prefix = strings.Split(currentURL, fmt.Sprintf("/page/%d", n))[0]
		} else {
			prefix = strings.TrimRight(currentURL, "/")
		}
	}
	prefix = strings.TrimRight(prefix, "/")
	curPage := 1
	if activeTxt := strings.TrimSpace(doc.Find(".pagination li.active").First().Text()); activeTxt != "" {
		if n, err := strconv.Atoi(activeTxt); err == nil && n > 0 {
			curPage = n
		}
	} else if n, ok := extractPageNum(currentURL); ok {
		curPage = n
	}

	items := make([]PaginationItem, 0, maxPage)
	for i := 1; i <= maxPage; i++ {
		u := prefix
		if i > 1 {
			u = fmt.Sprintf("%s/page/%d", prefix, i)
		}
		items = append(items, PaginationItem{
			PageNumber: i,
			PageURL:    u,
			IsActive:   i == curPage,
		})
	}
	return items
}

func extractPageNum(rawURL string) (int, bool) {
	idx := strings.LastIndex(rawURL, "/page/")
	if idx == -1 {
		return 0, false
	}
	tail := strings.Trim(rawURL[idx+len("/page/"):], "/")
	if q := strings.IndexAny(tail, "?#"); q != -1 {
		tail = tail[:q]
	}
	n, err := strconv.Atoi(tail)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func extractIDFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	base := path.Base(strings.TrimRight(u.Path, "/"))
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext)
}

func extractPublishedAt(doc *goquery.Document) string {
	selectors := []string{
		".article-meta .item time",
		".article-meta time",
		".article-meta .meta-time",
		".article-meta .item",
		".article-meta",
	}
	for _, sel := range selectors {
		var found string
		doc.Find(sel).EachWithBreak(func(_ int, s *goquery.Selection) bool {
			if d := normalizePublishedAt(s.Text()); d != "" {
				found = d
				return false
			}
			return true
		})
		if found != "" {
			return found
		}
	}
	return ""
}

func normalizePublishedAt(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.NewReplacer("年", "-", "月", "-", "日", "").Replace(s)
	m := reDate.FindStringSubmatch(s)
	if len(m) != 4 {
		return ""
	}
	mon, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	return fmt.Sprintf("%s-%02d-%02d", m[1], mon, day)
}

func extractExcerpt(doc *goquery.Document) string {
	var found string
	doc.Find(".article-content > p").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		t := strings.TrimSpace(s.Text())
		if t != "" && !strings.Contains(t, "百度网盘下载") {
			found = t
			return false
		}
		return true
	})
	return found
}

func extractArticleTags(doc *goquery.Document) []string {
	var tags []string
	doc.Find(".article-tags a").Each(func(_ int, s *goquery.Selection) {
		if t := strings.TrimSpace(s.Text()); t != "" {
			tags = append(tags, t)
		}
	})
	return tags
}

func extractLabeledValue(text, label string) string {
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, label) {
			return strings.TrimSpace(strings.TrimPrefix(l, label))
		}
	}
	return ""
}

func normalizeWhitespace(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
}

// ListLogFiles returns recent crawl log files in workDir/logs sorted newest first.
func ListLogFiles(workDir string) ([]string, error) {
	dir := filepath.Join(workDir, "logs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, nil
		}
		return nil, err
	}
	files := make([]string, 0)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	return files, nil
}

// ParseLogFile reads a crawl log JSON file into LogRecords.
func ParseLogFile(logPath string) ([]LogRecord, error) {
	b, err := os.ReadFile(logPath)
	if err != nil {
		return nil, err
	}
	var records []LogRecord
	if err := json.Unmarshal(b, &records); err != nil {
		return nil, err
	}
	return records, nil
}
