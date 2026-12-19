package decompress

import (
	"archive/tar"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/klauspost/compress/zstd"
	"github.com/nwaples/rardecode/v2"
	"github.com/ulikunitz/xz"
	yzip "github.com/yeka/zip"
)

var reDateDir = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

const DecompressedMarkerFile = ".vtb_decompressed"

type ArchiveFormat string

const (
	FormatNone  ArchiveFormat = ""
	Format7z    ArchiveFormat = "7z"
	FormatZip   ArchiveFormat = "zip"
	FormatRar   ArchiveFormat = "rar"
	FormatTar   ArchiveFormat = "tar"
	FormatGzip  ArchiveFormat = "gzip"
	FormatBzip2 ArchiveFormat = "bzip2"
	FormatXZ    ArchiveFormat = "xz"
	FormatZstd  ArchiveFormat = "zstd"
)

type DiscoveredArchive struct {
	TagName        string        `json:"tag_name"`
	ContentID      string        `json:"content_id"`
	PublishedDate  string        `json:"published_date"`
	SourceFilePath string        `json:"source_file_path"`
	Format         ArchiveFormat `json:"format"`
	SizeBytes      int64         `json:"size_bytes"`
	FinalOutputDir string        `json:"final_output_dir"`
}

type ItemResult struct {
	Archive      DiscoveredArchive `json:"archive"`
	Success      bool              `json:"success"`
	ExtractedNum int               `json:"extracted_count"`
	SkippedNum   int               `json:"skipped_count"`
	ErrorMessage string            `json:"error_message,omitempty"`
}

type RunResult struct {
	ProcessedCount int          `json:"processed_count"`
	SuccessCount   int          `json:"success_count"`
	FailedCount    int          `json:"failed_count"`
	Items          []ItemResult `json:"items"`
	Summary        string       `json:"summary"`
}

type Options struct {
	Passwords            []string
	MaxDepth             int
	SkipExistingSameSize bool
	OnProgress           func(msg string)
}

// DetectFormat inspects file magic bytes (ignoring file extension) to detect archive type.
func DetectFormat(filePath string) ArchiveFormat {
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() || info.Size() < 4 {
		return FormatNone
	}
	f, err := os.Open(filePath)
	if err != nil {
		return FormatNone
	}
	defer f.Close()

	header := make([]byte, 512)
	n, _ := io.ReadFull(f, header)
	header = header[:n]

	// Skip obvious media files immediately
	if len(header) >= 8 && string(header[4:8]) == "ftyp" {
		return FormatNone
	}
	for _, mediaSig := range [][]byte{
		[]byte("RIFF"),
		[]byte("ID3"),
		{0x89, 'P', 'N', 'G'},
		{0xFF, 0xD8, 0xFF},
		[]byte("OggS"),
		[]byte("fLaC"),
	} {
		if bytes.HasPrefix(header, mediaSig) {
			return FormatNone
		}
	}

	switch {
	case bytes.HasPrefix(header, []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}):
		return Format7z
	case bytes.HasPrefix(header, []byte{'P', 'K', 0x03, 0x04}) || bytes.HasPrefix(header, []byte{'P', 'K', 0x05, 0x06}):
		return FormatZip
	case bytes.HasPrefix(header, []byte{'R', 'a', 'r', '!', 0x1A, 0x07}):
		return FormatRar
	case bytes.HasPrefix(header, []byte{0x1F, 0x8B}):
		return FormatGzip
	case bytes.HasPrefix(header, []byte{'B', 'Z', 'h'}):
		return FormatBzip2
	case bytes.HasPrefix(header, []byte{0xFD, '7', 'z', 'X', 'Z', 0x00}):
		return FormatXZ
	case bytes.HasPrefix(header, []byte{0x28, 0xB5, 0x2F, 0xFD}):
		return FormatZstd
	}

	// POSIX ustar tar signature at offset 257
	if len(header) >= 262 && string(header[257:262]) == "ustar" {
		return FormatTar
	}
	// Legacy V7 / GNU tar without ustar magic: validate header checksum
	if len(header) == 512 && isValidTarHeader(header) {
		return FormatTar
	}
	return FormatNone
}

func isValidTarHeader(h []byte) bool {
	if len(h) < 512 || h[0] == 0 {
		return false
	}
	// Checksum field is bytes 148..155 (octal ASCII)
	chkStr := strings.TrimSpace(strings.TrimRight(string(h[148:156]), "\x00 "))
	if chkStr == "" {
		return false
	}
	var expected int64
	if _, err := fmt.Sscanf(chkStr, "%o", &expected); err != nil {
		return false
	}
	var unsignedSum int64
	for i := 0; i < 512; i++ {
		if i >= 148 && i < 156 {
			unsignedSum += ' '
		} else {
			unsignedSum += int64(h[i])
		}
	}
	return unsignedSum == expected
}

// Discover scans sourceRoot for seed archives under <tag>/<content_id>/<YYYY-MM-DD>/.
func Discover(sourceRoot, outputRoot string) ([]DiscoveredArchive, error) {
	srcAbs, err := filepath.Abs(sourceRoot)
	if err != nil {
		return nil, err
	}
	outAbs, err := filepath.Abs(outputRoot)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(srcAbs)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("source directory does not exist: %s", srcAbs)
	}

	discovered := make([]DiscoveredArchive, 0)
	err = filepath.WalkDir(srcAbs, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if strings.EqualFold(d.Name(), "temp") {
				return filepath.SkipDir
			}
			return nil
		}
		format := DetectFormat(p)
		if format == FormatNone {
			return nil
		}
		item, ok := describeArchive(srcAbs, outAbs, p, format)
		if !ok {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			item.SizeBytes = fi.Size()
		}
		discovered = append(discovered, item)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(discovered, func(i, j int) bool {
		return discovered[i].SourceFilePath < discovered[j].SourceFilePath
	})
	return discovered, nil
}

func describeArchive(srcRoot, outRoot, filePath string, format ArchiveFormat) (DiscoveredArchive, bool) {
	rel, err := filepath.Rel(srcRoot, filePath)
	if err != nil {
		return DiscoveredArchive{}, false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	// Find YYYY-MM-DD segment with at least <tag>/<id>/<YYYY-MM-DD>
	for i := len(parts) - 2; i >= 2; i-- {
		if reDateDir.MatchString(parts[i]) {
			dateStr := parts[i]
			contentID := parts[i-1]
			tagName := parts[i-2]
			segs := strings.Split(dateStr, "-")
			year, month, day := segs[0], segs[1], segs[2]
			finalDir := filepath.Join(outRoot, tagName, year, month, fmt.Sprintf("%s.%s.%s", year, month, day))
			return DiscoveredArchive{
				TagName:        tagName,
				ContentID:      contentID,
				PublishedDate:  dateStr,
				SourceFilePath: filePath,
				Format:         format,
				FinalOutputDir: finalDir,
			}, true
		}
	}
	return DiscoveredArchive{}, false
}

// Run extracts all discovered archives in sourceRoot into outputRoot with multi-level recursion.
func Run(ctx context.Context, sourceRoot, outputRoot string, opts Options) (RunResult, error) {
	if opts.MaxDepth <= 0 {
		opts.MaxDepth = 3
	}
	archives, err := Discover(sourceRoot, outputRoot)
	if err != nil {
		return RunResult{}, err
	}

	res := RunResult{
		ProcessedCount: len(archives),
		Items:          make([]ItemResult, 0, len(archives)),
	}

	dirSuccess := make(map[string]int)
	dirFailed := make(map[string]int)

	for _, item := range archives {
		if ctx.Err() != nil {
			break
		}
		if opts.OnProgress != nil {
			opts.OnProgress(fmt.Sprintf("正在解压 [%s/%s] %s (%s)", item.TagName, item.PublishedDate, filepath.Base(item.SourceFilePath), item.Format))
		}
		extracted, skipped, err := extractRecursive(ctx, item.SourceFilePath, item.FinalOutputDir, opts, 1)
		ir := ItemResult{
			Archive:      item,
			Success:      err == nil,
			ExtractedNum: extracted,
			SkippedNum:   skipped,
		}
		itemDir := filepath.Dir(item.SourceFilePath)
		if err != nil {
			ir.ErrorMessage = err.Error()
			res.FailedCount++
			dirFailed[itemDir]++
		} else {
			res.SuccessCount++
			dirSuccess[itemDir]++
		}
		res.Items = append(res.Items, ir)
	}

	for itemDir, okCount := range dirSuccess {
		if okCount > 0 && dirFailed[itemDir] == 0 {
			_ = os.WriteFile(filepath.Join(itemDir, DecompressedMarkerFile), []byte("ok\n"), 0o644)
		}
	}

	res.Summary = fmt.Sprintf("解压完成：共 %d 个包，成功 %d，失败 %d", res.ProcessedCount, res.SuccessCount, res.FailedCount)
	return res, nil
}

// CleanupDecompressed removes item directories under downloadRoot that were marked
// as successfully decompressed, then prunes empty parent batch directories.
func CleanupDecompressed(downloadRoot string) (int, error) {
	if strings.TrimSpace(downloadRoot) == "" {
		return 0, nil
	}
	rootAbs, err := filepath.Abs(downloadRoot)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(rootAbs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	if !info.IsDir() {
		return 0, nil
	}

	var markedDirs []string
	err = filepath.WalkDir(rootAbs, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if !d.IsDir() && d.Name() == DecompressedMarkerFile {
			dir := filepath.Dir(p)
			if dir != rootAbs {
				markedDirs = append(markedDirs, dir)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	removed := 0
	var firstErr error
	for _, dir := range markedDirs {
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			if firstErr == nil {
				firstErr = rmErr
			}
			continue
		}
		removed++
	}

	pruneEmptyDirs(rootAbs)
	return removed, firstErr
}

func pruneEmptyDirs(rootAbs string) {
	var dirs []string
	_ = filepath.WalkDir(rootAbs, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != rootAbs {
			dirs = append(dirs, p)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool {
		return len(dirs[i]) > len(dirs[j])
	})
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err == nil && len(entries) == 0 {
			_ = os.Remove(d)
		}
	}
}

func extractRecursive(ctx context.Context, archivePath, finalDir string, opts Options, depth int) (int, int, error) {
	if ctx.Err() != nil {
		return 0, 0, ctx.Err()
	}
	format := DetectFormat(archivePath)
	if format == FormatNone {
		return 0, 0, fmt.Errorf("unsupported archive format: %s", archivePath)
	}

	tmpDir, err := os.MkdirTemp("", "vtb-extract-*")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(tmpDir)

	if err := extractSingle(ctx, archivePath, tmpDir, format, opts.Passwords); err != nil {
		return 0, 0, err
	}

	// Walk extracted files: recurse on nested archives up to MaxDepth, move final files to finalDir
	extractedCount := 0
	skippedCount := 0

	var files []string
	err = filepath.WalkDir(tmpDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		return 0, 0, err
	}

	for _, fpath := range files {
		if ctx.Err() != nil {
			return extractedCount, skippedCount, ctx.Err()
		}
		nestedFmt := DetectFormat(fpath)
		if nestedFmt != FormatNone && depth < opts.MaxDepth {
			if opts.OnProgress != nil {
				opts.OnProgress(fmt.Sprintf("发现第 %d 层嵌套包 (%s): %s", depth+1, nestedFmt, filepath.Base(fpath)))
			}
			ex, sk, err := extractRecursive(ctx, fpath, finalDir, opts, depth+1)
			if err != nil {
				return extractedCount, skippedCount, err
			}
			extractedCount += ex
			skippedCount += sk
			continue
		}

		rel, err := filepath.Rel(tmpDir, fpath)
		if err != nil {
			return extractedCount, skippedCount, err
		}
		destPath, err := safeJoin(finalDir, rel)
		if err != nil {
			return extractedCount, skippedCount, err
		}
		srcInfo, err := os.Stat(fpath)
		if err != nil {
			return extractedCount, skippedCount, err
		}
		if opts.SkipExistingSameSize {
			if dstInfo, err := os.Stat(destPath); err == nil && !dstInfo.IsDir() && dstInfo.Size() == srcInfo.Size() {
				skippedCount++
				continue
			}
		}
		if err := moveOrCopyFile(fpath, destPath); err != nil {
			return extractedCount, skippedCount, err
		}
		extractedCount++
	}

	return extractedCount, skippedCount, nil
}

func extractSingle(ctx context.Context, archivePath, destDir string, format ArchiveFormat, passwords []string) error {
	// Try empty password first if no passwords provided, or try each password in priority order + empty fallback.
	pwds := make([]string, 0, len(passwords)+1)
	seen := make(map[string]bool)
	for _, p := range passwords {
		p = strings.TrimSpace(p)
		if !seen[p] {
			seen[p] = true
			pwds = append(pwds, p)
		}
	}
	if !seen[""] {
		pwds = append(pwds, "")
	}

	switch format {
	case FormatTar:
		return extractTar(ctx, archivePath, destDir)
	case Format7z:
		var lastErr error
		for _, pwd := range pwds {
			if err := extract7z(ctx, archivePath, destDir, pwd); err == nil {
				return nil
			} else {
				lastErr = err
				_ = cleanDirContents(destDir)
			}
		}
		return fmt.Errorf("7z extract failed: %w", lastErr)
	case FormatZip:
		var lastErr error
		for _, pwd := range pwds {
			if err := extractZip(ctx, archivePath, destDir, pwd); err == nil {
				return nil
			} else {
				lastErr = err
				_ = cleanDirContents(destDir)
			}
		}
		return fmt.Errorf("zip extract failed: %w", lastErr)
	case FormatRar:
		var lastErr error
		for _, pwd := range pwds {
			if err := extractRar(ctx, archivePath, destDir, pwd); err == nil {
				return nil
			} else {
				lastErr = err
				_ = cleanDirContents(destDir)
			}
		}
		return fmt.Errorf("rar extract failed: %w", lastErr)
	case FormatGzip, FormatBzip2, FormatXZ, FormatZstd:
		return extractSingleStream(ctx, archivePath, destDir, format)
	default:
		return fmt.Errorf("unsupported format: %s", format)
	}
}

func extractTar(ctx context.Context, archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	tr := tar.NewReader(f)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		outPath, err := safeJoin(destDir, hdr.Name)
		if err != nil {
			return err
		}
		if err := writeStreamToFile(outPath, tr); err != nil {
			return err
		}
	}
}

func extract7z(ctx context.Context, archivePath, destDir, password string) error {
	var (
		r   *sevenzip.ReadCloser
		err error
	)
	if password != "" {
		r, err = sevenzip.OpenReaderWithPassword(archivePath, password)
	} else {
		r, err = sevenzip.OpenReader(archivePath)
	}
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		outPath, err := safeJoin(destDir, f.Name)
		if err != nil {
			_ = rc.Close()
			return err
		}
		err = writeStreamToFile(outPath, rc)
		_ = rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func extractZip(ctx context.Context, archivePath, destDir, password string) error {
	r, err := yzip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if f.IsEncrypted() && password != "" {
			f.SetPassword(password)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		outPath, err := safeJoin(destDir, f.Name)
		if err != nil {
			_ = rc.Close()
			return err
		}
		err = writeStreamToFile(outPath, rc)
		_ = rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func extractRar(ctx context.Context, archivePath, destDir, password string) error {
	var opts []rardecode.Option
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	r, err := rardecode.OpenReader(archivePath, opts...)
	if err != nil {
		return err
	}
	defer r.Close()

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		hdr, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if hdr.IsDir {
			continue
		}
		outPath, err := safeJoin(destDir, hdr.Name)
		if err != nil {
			return err
		}
		if err := writeStreamToFile(outPath, r); err != nil {
			return err
		}
	}
}

func extractSingleStream(ctx context.Context, archivePath, destDir string, format ArchiveFormat) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var reader io.Reader
	switch format {
	case FormatGzip:
		gr, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gr.Close()
		reader = gr
	case FormatBzip2:
		reader = bzip2.NewReader(f)
	case FormatXZ:
		xr, err := xz.NewReader(f)
		if err != nil {
			return err
		}
		reader = xr
	case FormatZstd:
		zr, err := zstd.NewReader(f)
		if err != nil {
			return err
		}
		defer zr.Close()
		reader = zr
	default:
		return fmt.Errorf("unsupported stream format: %s", format)
	}

	base := filepath.Base(archivePath)
	ext := filepath.Ext(base)
	outName := strings.TrimSuffix(base, ext)
	if outName == "" {
		outName = base + ".out"
	}
	outPath, err := safeJoin(destDir, outName)
	if err != nil {
		return err
	}
	return writeStreamToFile(outPath, reader)
}

func safeJoin(baseDir, relPath string) (string, error) {
	cleaned := filepath.Clean(strings.ReplaceAll(relPath, "\\", "/"))
	cleaned = strings.TrimLeft(cleaned, `/\`)
	if cleaned == "" || cleaned == "." || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("unsafe archive path: %s", relPath)
	}
	target := filepath.Join(baseDir, cleaned)
	baseAbs, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(targetAbs, baseAbs+string(os.PathSeparator)) && targetAbs != baseAbs {
		return "", fmt.Errorf("path escapes destination directory: %s", relPath)
	}
	return targetAbs, nil
}

func writeStreamToFile(destPath string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, r)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return copyErr
	}
	return closeErr
}

func moveOrCopyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeStreamToFile(dst, in)
}

func cleanDirContents(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
	return nil
}
