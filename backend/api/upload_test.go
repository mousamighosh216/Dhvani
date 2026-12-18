package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dhwani/auth"
	"dhwani/metadata"
	"dhwani/recognition"
	"dhwani/recognition/audio"
	"dhwani/recognition/matcher"
	"dhwani/youtube"
)

type failIfCalledDownloader struct {
	called bool
}

func (d *failIfCalledDownloader) Download(context.Context, string) (*youtube.DownloadResult, error) {
	d.called = true
	return nil, errors.New("YouTube should not be downloaded")
}

func TestUploadPrefersAudioOverYouTube(t *testing.T) {
	ctx := context.Background()
	store := metadata.NewMemory()
	user, err := store.CreateUser(ctx, "Uploader", "uploader@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}

	downloader := &failIfCalledDownloader{}
	secret := []byte("a-test-secret-long-enough")
	server := &Server{Store: store, Secret: secret, YouTube: downloader}
	body, contentType := uploadSongRequestBodyWithYouTube(t, uploadTestSong())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/songs", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+auth.Sign(secret, user.ID, time.Hour))
	rec := httptest.NewRecorder()
	server.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, want %d: %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if downloader.called {
		t.Fatal("YouTube downloader was called even though an audio file was submitted")
	}
}

func TestUploadRejectsSongAlreadyInCatalog(t *testing.T) {
	ctx := context.Background()
	store := metadata.NewMemory()
	samples := uploadTestSong()
	fingerprints := recognition.Fingerprint(samples)
	if _, _, err := store.AddSong(ctx, 0,
		metadata.Song{Title: "Original", Artist: "Artist", Duration: 5}, fingerprints); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddSong(ctx, 0,
		metadata.Song{Title: "Another copy", Artist: "Other Artist", Duration: 5}, fingerprints); err != nil {
		t.Fatal(err)
	}
	match, err := recognition.MatchFingerprints(ctx, store, fingerprints)
	if err != nil {
		t.Fatal(err)
	}
	if match.Matched || match.Votes < matcher.MinVotes {
		t.Fatalf("duplicate fixture should be ambiguous but have strong evidence: %+v", match)
	}
	user, err := store.CreateUser(ctx, "Uploader", "uploader@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}

	secret := []byte("a-test-secret-long-enough")
	server := &Server{Store: store, Secret: secret}
	body, contentType := uploadSongRequestBody(t, samples)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/songs", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+auth.Sign(secret, user.ID, time.Hour))
	rec := httptest.NewRecorder()
	server.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("upload status = %d, want %d: %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
	var response struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Message != "this song already exists in the catalog" {
		t.Fatalf("warning = %q", response.Message)
	}

	songs, err := store.SearchSongs(ctx, metadata.SongQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 {
		t.Fatalf("catalog contains %d songs after rejected upload, want 2", len(songs))
	}
	uploads, err := store.ListUserUploads(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(uploads) != 0 {
		t.Fatalf("user has %d uploads after rejected upload, want 0", len(uploads))
	}
}

func uploadTestSong() []float32 {
	const seconds = 5
	rng := rand.New(rand.NewSource(42))
	samples := make([]float32, seconds*audio.SampleRate)
	noteSamples := audio.SampleRate / 5
	for start := 0; start < len(samples); start += noteSamples {
		frequencies := [3]float64{
			200 + rng.Float64()*3000,
			200 + rng.Float64()*3000,
			200 + rng.Float64()*3000,
		}
		for i := 0; i < noteSamples && start+i < len(samples); i++ {
			envelope := math.Exp(-6 * float64(i) / float64(noteSamples))
			var value float64
			for _, frequency := range frequencies {
				value += math.Sin(2 * math.Pi * frequency * float64(i) / audio.SampleRate)
			}
			samples[start+i] = float32(0.3 * envelope * value)
		}
	}
	return samples
}

func uploadSongRequestBody(t *testing.T, samples []float32) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("title", "Duplicate"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("artist", "Uploader"); err != nil {
		t.Fatal(err)
	}
	file, err := writer.CreateFormFile("audio", "song.wav")
	if err != nil {
		t.Fatal(err)
	}
	writeTestWAV(t, file, samples)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}

func uploadSongRequestBodyWithYouTube(t *testing.T, samples []float32) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("title", "Audio Priority"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("artist", "Uploader"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("youtube_url", "https://www.youtube.com/watch?v=test"); err != nil {
		t.Fatal(err)
	}
	file, err := writer.CreateFormFile("audio", "song.wav")
	if err != nil {
		t.Fatal(err)
	}
	writeTestWAV(t, file, samples)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}

func writeTestWAV(t *testing.T, out io.Writer, samples []float32) {
	t.Helper()
	pcmBytes := make([]byte, len(samples)*2)
	for i, sample := range samples {
		value := int16(math.Round(float64(sample) * math.MaxInt16))
		binary.LittleEndian.PutUint16(pcmBytes[i*2:], uint16(value))
	}
	if _, err := out.Write([]byte("RIFF")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(out, binary.LittleEndian, uint32(36+len(pcmBytes))); err != nil {
		t.Fatal(err)
	}
	for _, chunk := range [][]byte{[]byte("WAVE"), []byte("fmt ")} {
		if _, err := out.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []any{uint32(16), uint16(1), uint16(1), uint32(audio.SampleRate),
		uint32(audio.SampleRate * 2), uint16(2), uint16(16)} {
		if err := binary.Write(out, binary.LittleEndian, value); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := out.Write([]byte("data")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(out, binary.LittleEndian, uint32(len(pcmBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Write(pcmBytes); err != nil {
		t.Fatal(err)
	}
}
