package gitsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"

	appcfg "vtb-asmr-tool/internal/config"
)

type RepoStatus struct {
	WorkDir       string   `json:"work_dir"`
	IsRepo        bool     `json:"is_repo"`
	Branch        string   `json:"branch"`
	RemoteURL     string   `json:"remote_url"`
	LastCommit    string   `json:"last_commit"`
	LastCommitAt  string   `json:"last_commit_at"`
	ChangedFiles  []string `json:"changed_files"`
	Clean         bool     `json:"clean"`
	ErrorMessage  string   `json:"error_message,omitempty"`
}

type SyncResult struct {
	Action       string   `json:"action"`
	ChangedCount int      `json:"changed_count"`
	CommitHash   string   `json:"commit_hash,omitempty"`
	Message      string   `json:"message"`
	Files        []string `json:"files,omitempty"`
}

func ResolveWorkDir(cfg appcfg.GitSyncConfig) string {
	wd := strings.TrimSpace(cfg.WorkDir)
	if wd == "" {
		return appcfg.GetDefaultWorkDir()
	}
	return appcfg.ResolvePath(wd)
}

func EnsureWorkLayout(workDir string) error {
	for _, sub := range []string{"archive", "logs", "save"} {
		if err := os.MkdirAll(filepath.Join(workDir, sub), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func buildAuth(cfg appcfg.GitSyncConfig) transport.AuthMethod {
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil
	}
	// GitHub PAT works over HTTPS BasicAuth with any non-empty username (x-access-token or oauth2).
	return &http.BasicAuth{
		Username: "x-access-token",
		Password: token,
	}
}

func Status(cfg appcfg.GitSyncConfig) RepoStatus {
	workDir := ResolveWorkDir(cfg)
	st := RepoStatus{
		WorkDir:      workDir,
		Branch:       cfg.Branch,
		RemoteURL:    cfg.RepoURL,
		ChangedFiles: []string{},
	}

	repo, err := git.PlainOpen(workDir)
	if err != nil {
		st.IsRepo = false
		st.Clean = true
		return st
	}
	st.IsRepo = true

	if head, err := repo.Head(); err == nil {
		if head.Name().IsBranch() {
			st.Branch = head.Name().Short()
		}
		if c, err := repo.CommitObject(head.Hash()); err == nil {
			st.LastCommit = strings.TrimSpace(c.Message)
			st.LastCommitAt = c.Author.When.Format("2006-01-02 15:04:05")
		}
	}

	if remote, err := repo.Remote("origin"); err == nil && len(remote.Config().URLs) > 0 {
		st.RemoteURL = remote.Config().URLs[0]
	}

	wt, err := repo.Worktree()
	if err != nil {
		st.ErrorMessage = err.Error()
		return st
	}
	ws, err := wt.Status()
	if err != nil {
		st.ErrorMessage = err.Error()
		return st
	}
	st.Clean = ws.IsClean()
	for file, status := range ws {
		if status.Staging != git.Unmodified || status.Worktree != git.Unmodified {
			st.ChangedFiles = append(st.ChangedFiles, file)
		}
	}
	return st
}

func buildProxyOptions(cfg appcfg.GitSyncConfig, proxyURL string) transport.ProxyOptions {
	if !cfg.UseProxy {
		return transport.ProxyOptions{}
	}
	if u := strings.TrimSpace(proxyURL); u != "" {
		return transport.ProxyOptions{URL: u}
	}
	return transport.ProxyOptions{}
}

// Pull clones the repository if workDir is empty/uninitialized, or pulls latest changes.
func Pull(ctx context.Context, cfg appcfg.GitSyncConfig, proxyURL string) (SyncResult, error) {
	workDir := ResolveWorkDir(cfg)
	if !cfg.Enabled {
		_ = EnsureWorkLayout(workDir)
		return SyncResult{Action: "pull", Message: "Git sync disabled"}, nil
	}
	if strings.TrimSpace(cfg.RepoURL) == "" {
		_ = EnsureWorkLayout(workDir)
		return SyncResult{Action: "pull", Message: "Git repo_url not configured, skipped"}, nil
	}

	auth := buildAuth(cfg)
	proxyOpts := buildProxyOptions(cfg, proxyURL)
	repo, err := git.PlainOpen(workDir)
	if err != nil {
		if !errors.Is(err, git.ErrRepositoryNotExists) {
			return SyncResult{}, fmt.Errorf("open git repo: %w", err)
		}
		if err := os.MkdirAll(workDir, 0o755); err != nil {
			return SyncResult{}, err
		}
		cloneOpts := &git.CloneOptions{
			URL:          cfg.RepoURL,
			Auth:         auth,
			ProxyOptions: proxyOpts,
		}
		if cfg.Branch != "" {
			cloneOpts.ReferenceName = plumbing.NewBranchReferenceName(cfg.Branch)
			cloneOpts.SingleBranch = true
		}
		if _, err := git.PlainCloneContext(ctx, workDir, false, cloneOpts); err != nil {
			return SyncResult{}, fmt.Errorf("git clone failed: %w", err)
		}
		_ = EnsureWorkLayout(workDir)
		return SyncResult{Action: "clone", Message: "Repository cloned successfully"}, nil
	}

	if err := ensureOriginURL(repo, cfg.RepoURL); err != nil {
		return SyncResult{}, err
	}

	wt, err := repo.Worktree()
	if err != nil {
		return SyncResult{}, err
	}

	pullOpts := &git.PullOptions{
		RemoteName:   "origin",
		Auth:         auth,
		ProxyOptions: proxyOpts,
	}
	if cfg.Branch != "" {
		pullOpts.ReferenceName = plumbing.NewBranchReferenceName(cfg.Branch)
	}
	err = wt.PullContext(ctx, pullOpts)
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return SyncResult{}, fmt.Errorf("git pull failed: %w", err)
	}
	_ = EnsureWorkLayout(workDir)
	if errors.Is(err, git.NoErrAlreadyUpToDate) {
		return SyncResult{Action: "pull", Message: "Already up to date"}, nil
	}
	return SyncResult{Action: "pull", Message: "Pulled latest changes"}, nil
}

// CommitAndPush stages all changes under workDir, commits them, and pushes to origin.
func CommitAndPush(ctx context.Context, cfg appcfg.GitSyncConfig, proxyURL string, commitMsg string) (SyncResult, error) {
	workDir := ResolveWorkDir(cfg)
	if !cfg.Enabled {
		return SyncResult{Action: "push", Message: "Git sync disabled"}, nil
	}
	if strings.TrimSpace(cfg.RepoURL) == "" {
		return SyncResult{Action: "push", Message: "Git repo_url not configured, skipped"}, nil
	}

	repo, err := git.PlainOpen(workDir)
	if err != nil {
		return SyncResult{}, fmt.Errorf("open git repo for push: %w", err)
	}
	if err := ensureOriginURL(repo, cfg.RepoURL); err != nil {
		return SyncResult{}, err
	}

	wt, err := repo.Worktree()
	if err != nil {
		return SyncResult{}, err
	}
	status, err := wt.Status()
	if err != nil {
		return SyncResult{}, err
	}
	if status.IsClean() {
		return SyncResult{Action: "push", ChangedCount: 0, Message: "No changes to commit"}, nil
	}

	var files []string
	for f, s := range status {
		if s.Staging != git.Unmodified || s.Worktree != git.Unmodified {
			files = append(files, f)
		}
	}

	if _, err := wt.Add("."); err != nil {
		return SyncResult{}, fmt.Errorf("git add failed: %w", err)
	}

	if strings.TrimSpace(commitMsg) == "" {
		commitMsg = fmt.Sprintf("chore: auto sync archive & logs (%s)", time.Now().Format("2006-01-02 15:04:05"))
	}

	hash, err := wt.Commit(commitMsg, &git.CommitOptions{
		Author: &object.Signature{
			Name:  cfg.AuthorName,
			Email: cfg.AuthorEmail,
			When:  time.Now(),
		},
	})
	if err != nil {
		return SyncResult{}, fmt.Errorf("git commit failed: %w", err)
	}

	pushOpts := &git.PushOptions{
		RemoteName:   "origin",
		Auth:         buildAuth(cfg),
		ProxyOptions: buildProxyOptions(cfg, proxyURL),
	}
	if cfg.Branch != "" {
		refSpec := config.RefSpec(fmt.Sprintf("refs/heads/%s:refs/heads/%s", cfg.Branch, cfg.Branch))
		pushOpts.RefSpecs = []config.RefSpec{refSpec}
	}
	if err := repo.PushContext(ctx, pushOpts); err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return SyncResult{
			Action:       "commit_only",
			ChangedCount: len(files),
			CommitHash:   hash.String()[:8],
			Files:        files,
			Message:      fmt.Sprintf("Committed %s but push failed: %v", hash.String()[:8], err),
		}, fmt.Errorf("git push failed: %w", err)
	}

	return SyncResult{
		Action:       "push",
		ChangedCount: len(files),
		CommitHash:   hash.String()[:8],
		Files:        files,
		Message:      fmt.Sprintf("Committed and pushed %d files (%s)", len(files), hash.String()[:8]),
	}, nil
}

func ensureOriginURL(repo *git.Repository, desiredURL string) error {
	desiredURL = strings.TrimSpace(desiredURL)
	if desiredURL == "" {
		return nil
	}
	remote, err := repo.Remote("origin")
	if err != nil {
		_, err = repo.CreateRemote(&config.RemoteConfig{
			Name: "origin",
			URLs: []string{desiredURL},
		})
		return err
	}
	if len(remote.Config().URLs) > 0 && remote.Config().URLs[0] == desiredURL {
		return nil
	}
	if err := repo.DeleteRemote("origin"); err != nil {
		return err
	}
	_, err = repo.CreateRemote(&config.RemoteConfig{
		Name: "origin",
		URLs: []string{desiredURL},
	})
	return err
}
