package decompress

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectFormatAndDiscover(t *testing.T) {
	sampleDir := `D:\Temp\2026-11-29 19-44-39-d92f64af`
	if _, err := os.Stat(sampleDir); err != nil {
		t.Skip("sample directory D:\\Temp not present")
	}
	items, err := Discover(sampleDir, filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatalf("Discover failed: %v", err)
	}
	if len(items) == 0 {
		t.Fatalf("expected archives in %s, got 0", sampleDir)
	}
	for _, it := range items {
		if it.Format != FormatTar {
			t.Errorf("expected tar format for %s, got %s", it.SourceFilePath, it.Format)
		}
	}
}
