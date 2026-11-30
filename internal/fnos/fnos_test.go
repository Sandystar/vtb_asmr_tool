package fnos

import (
	"context"
	"os"
	"testing"
	"time"

	"vtb-asmr-tool/internal/config"
)

func TestParseShareURL(t *testing.T) {
	short, pwd, err := ParseShareURL("https://pan.baidu.com/s/1r1iRKKjr3LN3W_buJivHYw?pwd=jpst")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if short != "r1iRKKjr3LN3W_buJivHYw" {
		t.Fatalf("unexpected short_url: %s", short)
	}
	if pwd != "jpst" {
		t.Fatalf("unexpected pwd: %s", pwd)
	}
}

func TestNormalizeNetdiskPath(t *testing.T) {
	if got := NormalizeNetdiskPath(`00-vtbasmr.net\test//dir\`); got != "/00-vtbasmr.net/test/dir" {
		t.Fatalf("unexpected path: %s", got)
	}
}

func TestLivePureGoFnosLogin(t *testing.T) {
	if os.Getenv("VTB_LIVE_TEST") != "1" {
		t.Skip("set VTB_LIVE_TEST=1 to run live FNOS login test")
	}
	cfgMgr, err := config.NewManager(config.GetBaseConfigPath())
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	client := NewClient(cfgMgr.Get().Fnos, cfgMgr.Get().ProxyURL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := client.LoginPureGo(ctx)
	if err != nil {
		t.Fatalf("LoginPureGo failed: %v", err)
	}
	if res.Cookie == "" || res.DeviceID == "" {
		t.Fatalf("expected cookie and device_id, got %+v", res)
	}
	t.Logf("Pure-Go FNOS login succeeded! device_id=%s cookie_len=%d", res.DeviceID, len(res.Cookie))
	tasks, err := client.ListDownloadTasks(ctx)
	if err != nil {
		t.Fatalf("ListDownloadTasks failed: %v", err)
	}
	t.Logf("ListDownloadTasks returned %d tasks", len(tasks))
	for i, tk := range tasks {
		if i < 5 {
			t.Logf("  task[%d]: id=%s name=%s status=%s(raw=%d) progress=%.1f%%", i, tk.TaskID, tk.Name, tk.Status, tk.RawStatus, tk.Progress)
		}
	}
}
