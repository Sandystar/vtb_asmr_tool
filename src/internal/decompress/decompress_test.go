package decompress

import (
	"archive/tar"
	"context"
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

func writeTestTar(t *testing.T, tarPath, fileName, content string) {
	t.Helper()
	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatalf("create tar: %v", err)
	}
	defer f.Close()

	tw := tar.NewWriter(f)
	hdr := &tar.Header{
		Name: fileName,
		Mode: 0o644,
		Size: int64(len(content)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("write tar header: %v", err)
	}
	if _, err := tw.Write([]byte(content)); err != nil {
		t.Fatalf("write tar body: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
}

func TestRunMarksAndCleanupDecompressed(t *testing.T) {
	downloadRoot := filepath.Join(t.TempDir(), "downloads")
	outputRoot := filepath.Join(t.TempDir(), "decompress")

	doneBatchDir := filepath.Join(downloadRoot, "2026-12-13 03-00-28-030000")
	doneItemDir := filepath.Join(doneBatchDir, "vtbA", "6219", "2026-12-08")
	if err := os.MkdirAll(doneItemDir, 0o755); err != nil {
		t.Fatalf("mkdir doneItemDir: %v", err)
	}
	writeTestTar(t, filepath.Join(doneItemDir, "sample.tar"), "audio.mp3", "hello-asmr")

	pendingBatchDir := filepath.Join(downloadRoot, "2026-12-20 03-00-00-000000")
	pendingItemDir := filepath.Join(pendingBatchDir, "vtbB", "7001", "2026-12-19")
	if err := os.MkdirAll(pendingItemDir, 0o755); err != nil {
		t.Fatalf("mkdir pendingItemDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pendingItemDir, "downloading.part"), []byte("partial"), 0o644); err != nil {
		t.Fatalf("write pending file: %v", err)
	}

	res, err := Run(context.Background(), doneBatchDir, outputRoot, Options{MaxDepth: 2})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.SuccessCount != 1 || res.FailedCount != 0 {
		t.Fatalf("unexpected Run result: %+v", res)
	}

	markerPath := filepath.Join(doneItemDir, DecompressedMarkerFile)
	if _, err := os.Stat(markerPath); err != nil {
		t.Fatalf("expected marker file %s to exist: %v", markerPath, err)
	}

	removed, err := CleanupDecompressed(downloadRoot)
	if err != nil {
		t.Fatalf("CleanupDecompressed failed: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed dir, got %d", removed)
	}

	if _, err := os.Stat(doneBatchDir); !os.IsNotExist(err) {
		t.Fatalf("expected empty batch dir %s to be pruned", doneBatchDir)
	}
	if _, err := os.Stat(filepath.Join(pendingItemDir, "downloading.part")); err != nil {
		t.Fatalf("expected unmarked pending download to remain intact: %v", err)
	}
	if _, err := os.Stat(downloadRoot); err != nil {
		t.Fatalf("expected downloadRoot itself to remain: %v", err)
	}
}
