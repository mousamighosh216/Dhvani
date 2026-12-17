package youtube

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeDownloader(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "yt-dlp")
	script := `#!/bin/sh
is_metadata=false
template=
previous=
for arg in "$@"; do
	if [ "$previous" = "--output" ]; then
		template="$arg"
	fi
	if [ "$arg" = "--dump-single-json" ]; then
		is_metadata=true
	fi
	previous="$arg"
done

if [ "$is_metadata" = true ]; then
	case "${DHVANI_TEST_MODE:-success}" in
		meta-error)
			echo "metadata exploded" >&2
			exit 7
			;;
		malformed-meta)
			echo "{not-json"
			exit 0
			;;
		incomplete-meta)
			echo '{"id":"","title":"","uploader":"Artist"}'
			exit 0
			;;
	esac
	echo '{"id":"test-id","title":"Test Song","uploader":"Test Artist","duration":123.5,"thumbnail":"https://example.com/thumb.jpg","webpage_url":"https://youtube.com/watch?v=test-id"}'
	exit 0
fi

case "${DHVANI_TEST_MODE:-success}" in
	download-error)
		echo "download exploded" >&2
		exit 9
		;;
	no-path)
		echo ""
		exit 0
		;;
	outside-path)
		echo "/tmp/outside-test-audio.webm"
		exit 0
		;;
	missing-file)
		directory=$(dirname "$template")
		mkdir -p "$directory"
		echo "$directory/missing-test-audio.webm"
		exit 0
		;;
esac

directory=$(dirname "$template")
mkdir -p "$directory"
audio="$directory/test-id.webm"
: > "$audio"
printf '%s\n' "$audio"
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewDownloader(t *testing.T) {
	d := NewDownloader()
	if d.Binary != "yt-dlp" {
		t.Fatalf("Binary = %q, want yt-dlp", d.Binary)
	}
}

func TestValidateURL(t *testing.T) {
	valid := []string{
		"https://youtube.com/watch?v=test",
		"https://www.youtube.com/watch?v=test",
		"https://m.youtube.com/watch?v=test",
		"https://music.youtube.com/watch?v=test",
		"https://youtu.be/test",
		"https://www.youtu.be/test",
	}
	for _, rawURL := range valid {
		t.Run("valid_"+strings.ReplaceAll(rawURL, "/", "_"), func(t *testing.T) {
			if err := ValidateURL(rawURL); err != nil {
				t.Fatalf("ValidateURL(%q): %v", rawURL, err)
			}
		})
	}

	invalid := []struct {
		rawURL string
		want   string
	}{
		{"not a URL", "invalid YouTube URL"},
		{"http://youtube.com/watch?v=test", "YouTube URL must use HTTPS"},
		{"https://user@youtube.com/watch?v=test", "YouTube URL must use HTTPS"},
		{"https://example.com/watch?v=test", "URL must belong to YouTube"},
		{"https://notyoutube.com/watch?v=test", "URL must belong to YouTube"},
	}
	for _, tt := range invalid {
		t.Run(tt.rawURL, func(t *testing.T) {
			err := ValidateURL(tt.rawURL)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("ValidateURL(%q) error = %v, want %q", tt.rawURL, err, tt.want)
			}
		})
	}
}

func TestDownloadSuccessAndCleanup(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)
	t.Setenv("DHVANI_TEST_MODE", "success")

	d := &DownloaderExec{Binary: writeFakeDownloader(t)}
	result, err := d.Download(context.Background(), "https://youtube.com/watch?v=test-id")
	if err != nil {
		t.Fatal(err)
	}

	if result.ID != "test-id" ||
		result.Title != "Test Song" ||
		result.Uploader != "Test Artist" ||
		result.Duration != 123.5 ||
		result.Thumbnail != "https://example.com/thumb.jpg" ||
		result.WebpageURL != "https://youtube.com/watch?v=test-id" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.AudioPath == "" {
		t.Fatal("AudioPath is empty")
	}
	if !strings.HasPrefix(result.AudioPath, tempRoot+string(os.PathSeparator)) {
		t.Fatalf("AudioPath %q is outside test temp root %q", result.AudioPath, tempRoot)
	}

	audioDir := filepath.Dir(result.AudioPath)
	if err := result.Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(audioDir); !os.IsNotExist(err) {
		t.Fatalf("download directory still exists after cleanup: %v", err)
	}
}

func TestDownloadFailures(t *testing.T) {
	tests := []struct {
		name string
		mode string
		want string
	}{
		{"metadata command failure", "meta-error", "yt-dlp metadata extraction failed: metadata exploded"},
		{"malformed metadata", "malformed-meta", "could not parse yt-dlp metadata"},
		{"incomplete metadata", "incomplete-meta", "yt-dlp returned incomplete video metadata"},
		{"download command failure", "download-error", "yt-dlp audio download failed: download exploded"},
		{"missing reported path", "no-path", "yt-dlp did not report the downloaded audio path"},
		{"outside reported path", "outside-path", "yt-dlp returned an unexpected audio path"},
		{"missing audio file", "missing-file", "downloaded audio file is missing or invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DHVANI_TEST_MODE", tt.mode)
			d := &DownloaderExec{Binary: writeFakeDownloader(t)}
			result, err := d.Download(context.Background(), "https://youtube.com/watch?v=test-id")
			if result != nil {
				t.Fatalf("result = %+v, want nil", result)
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestDownloadRejectsInvalidURLBeforeExecuting(t *testing.T) {
	d := &DownloaderExec{Binary: filepath.Join(t.TempDir(), "does-not-exist")}
	result, err := d.Download(context.Background(), "https://example.com/video")
	if result != nil {
		t.Fatalf("result = %+v, want nil", result)
	}
	if err == nil || err.Error() != "URL must belong to YouTube" {
		t.Fatalf("error = %v", err)
	}
}

func TestDownloadReturnsCanceledContext(t *testing.T) {
	t.Setenv("DHVANI_TEST_MODE", "success")
	d := &DownloaderExec{Binary: writeFakeDownloader(t)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := d.Download(ctx, "https://youtube.com/watch?v=test-id")
	if result != nil {
		t.Fatalf("result = %+v, want nil", result)
	}
	if err != context.Canceled {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
