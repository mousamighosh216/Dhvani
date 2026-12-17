package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Downloader interface {
	Download(ctx context.Context, rawURL string) (*DownloadResult, error)
}

type DownloadResult struct {
	ID         string
	Title      string
	Uploader   string
	Duration   float64
	Thumbnail  string
	WebpageURL string
	AudioPath  string

	// Cleanup removes the temporary download directory.
	Cleanup func() error
}

type DownloaderExec struct {
	Binary string
}

type videoInfo struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Uploader   string  `json:"uploader"`
	Duration   float64 `json:"duration"`
	Thumbnail  string  `json:"thumbnail"`
	WebpageURL string  `json:"webpage_url"`
}

func NewDownloader() *DownloaderExec {
	return &DownloaderExec{Binary: "yt-dlp"}
}

func (d *DownloaderExec) Download(
	ctx context.Context,
	rawURL string,
) (*DownloadResult, error) {
	if err := ValidateURL(rawURL); err != nil {
		return nil, err
	}

	binary := d.Binary
	if binary == "" {
		binary = "yt-dlp"
	}

	// First retrieve metadata. This also gives us the video ID used
	// to identify the downloaded file.
	metaCmd := exec.CommandContext(
		ctx,
		binary,
		"--no-playlist",
		"--no-warnings",
		"--no-download",
		"--dump-single-json",
		"--js-runtimes", "deno",
		"--js-runtimes", "deno",
		"--remote-components", "ejs:github",
		rawURL,
	)

	var metaOut, metaErr strings.Builder
	metaCmd.Stdout = &metaOut
	metaCmd.Stderr = &metaErr

	if err := metaCmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf(
			"yt-dlp metadata extraction failed: %s",
			strings.TrimSpace(metaErr.String()),
		)
	}

	var info videoInfo
	if err := json.Unmarshal([]byte(metaOut.String()), &info); err != nil {
		return nil, fmt.Errorf("could not parse yt-dlp metadata: %w", err)
	}
	if info.ID == "" || info.Title == "" {
		return nil, fmt.Errorf("yt-dlp returned incomplete video metadata")
	}

	tempDir, err := os.MkdirTemp("", "dhvani-youtube-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary download directory: %w", err)
	}

	cleanup := func() error {
		return os.RemoveAll(tempDir)
	}

	outputTemplate := filepath.Join(tempDir, "%(id)s.%(ext)s")

	downloadCmd := exec.CommandContext(
		ctx,
		binary,
		"--no-playlist",
		"--no-warnings",
		"--no-progress",
		"--format", "bestaudio/best",
		"--output", outputTemplate,
		"--print", "after_move:filepath",
		"--js-runtimes", "deno",
		"--js-runtimes", "deno",
		"--remote-components", "ejs:github",
		rawURL,
	)

	var downloadOut, downloadErr strings.Builder
	downloadCmd.Stdout = &downloadOut
	downloadCmd.Stderr = &downloadErr

	if err := downloadCmd.Run(); err != nil {
		_ = cleanup()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf(
			"yt-dlp audio download failed: %s",
			strings.TrimSpace(downloadErr.String()),
		)
	}

	// --print after_move:filepath prints the final path after any
	// post-processing or format conversion.
	lines := strings.Split(strings.TrimSpace(downloadOut.String()), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[len(lines)-1]) == "" {
		_ = cleanup()
		return nil, fmt.Errorf("yt-dlp did not report the downloaded audio path")
	}

	audioPath := strings.TrimSpace(lines[len(lines)-1])

	// Ensure the reported path is inside the temporary directory.
	rel, err := filepath.Rel(tempDir, audioPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		_ = cleanup()
		return nil, fmt.Errorf("yt-dlp returned an unexpected audio path")
	}

	if info, err := os.Stat(audioPath); err != nil || !info.Mode().IsRegular() {
		_ = cleanup()
		return nil, fmt.Errorf("downloaded audio file is missing or invalid")
	}

	return &DownloadResult{
		ID:         info.ID,
		Title:      info.Title,
		Uploader:   info.Uploader,
		Duration:   info.Duration,
		Thumbnail:  info.Thumbnail,
		WebpageURL: info.WebpageURL,
		AudioPath:  audioPath,
		Cleanup:    cleanup,
	}, nil
}

func ValidateURL(rawURL string) error {
	u, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return fmt.Errorf("invalid YouTube URL")
	}

	if u.Scheme != "https" || u.User != nil {
		return fmt.Errorf("YouTube URL must use HTTPS")
	}

	host := strings.ToLower(u.Hostname())
	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com",
		"music.youtube.com", "youtu.be", "www.youtu.be":
		return nil
	default:
		return fmt.Errorf("URL must belong to YouTube")
	}
}
