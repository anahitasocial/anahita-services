package bsky

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeVideoService is an account's server and Bluesky's video service in
// one, answering as social-app's upload code expects them to (video.go).
type fakeVideoService struct {
	mu        sync.Mutex
	t         *testing.T
	server    *httptest.Server
	asked     []string
	audiences map[string]string
	parts     map[int]string
	partSize  int64
	canUpload bool
	// How the job ends, and how often it is asked after first.
	ends    string
	waiting int
	aborted bool
}

func newFakeVideoService(t *testing.T) *fakeVideoService {
	f := &fakeVideoService{t: t, audiences: map[string]string{}, parts: map[int]string{}, partSize: 4,
		canUpload: true, ends: "JOB_STATE_COMPLETED", waiting: 2}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeVideoService) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	method := strings.TrimPrefix(r.URL.Path, "/xrpc/")
	f.asked = append(f.asked, method)
	query := r.URL.Query()
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }

	switch method {
	case "com.atproto.server.getServiceAuth":
		if r.Header.Get("Authorization") != "Bearer access" {
			w.WriteHeader(http.StatusBadRequest)
			answer(map[string]string{"error": "ExpiredToken"})
			return
		}
		token := "token-" + query.Get("lxm")
		f.audiences[query.Get("lxm")] = query.Get("aud")
		answer(map[string]string{"token": token})
	case "app.bsky.video.getUploadLimits":
		answer(map[string]any{"canUpload": f.canUpload, "message": "enough for today"})
	case "app.bsky.video.startUpload":
		var body struct {
			SizeBytes int64  `json:"sizeBytes"`
			MimeType  string `json:"mimeType"`
			Name      string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("Authorization") != "Bearer token-com.atproto.repo.uploadBlob" || body.MimeType != "video/mp4" ||
			!strings.HasSuffix(body.Name, ".mp4") {
			f.t.Errorf("began with %q %+v", r.Header.Get("Authorization"), body)
		}
		answer(map[string]any{"jobId": "upload-1", "partSizeBytes": f.partSize,
			"partCount": (body.SizeBytes + f.partSize - 1) / f.partSize, "expiresAt": "later"})
	case "app.bsky.video.uploadPart":
		content, _ := io.ReadAll(r.Body)
		if r.Header.Get("Content-Type") != "application/octet-stream" || query.Get("jobId") != "upload-1" {
			f.t.Errorf("a part sent as %q for %q", r.Header.Get("Content-Type"), query.Get("jobId"))
		}
		var number int
		fmt.Sscan(query.Get("partNumber"), &number)
		f.parts[number] = string(content)
		answer(map[string]any{"partNumber": number, "sizeBytes": len(content)})
	case "app.bsky.video.finishUpload":
		answer(map[string]any{"completedJobId": "job-1",
			"jobStatus": map[string]any{"jobId": "job-1", "did": "did:plc:ana", "state": "JOB_STATE_ENCODING"}})
	case "app.bsky.video.getJobStatus":
		if r.Header.Get("Authorization") != "" || query.Get("jobId") != "job-1" {
			f.t.Errorf("asked after %q with %q", query.Get("jobId"), r.Header.Get("Authorization"))
		}
		status := map[string]any{"jobId": "job-1", "did": "did:plc:ana", "state": "JOB_STATE_ENCODING", "progress": 50}
		if f.waiting--; f.waiting < 0 {
			status["state"] = f.ends
			if f.ends == "JOB_STATE_COMPLETED" {
				status["blob"] = map[string]any{"$type": "blob", "ref": map[string]string{"$link": "bafyvideo"},
					"mimeType": "video/mp4", "size": 10}
			} else {
				status["error"], status["failureCode"] = "video_too_long", "validation_failure"
			}
		}
		answer(map[string]any{"jobStatus": status})
	case "app.bsky.video.abortUpload":
		f.aborted = true
		answer(map[string]any{"state": "aborted"})
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeVideoService) client() *Client {
	return &Client{http: f.server.Client(), slow: f.server.Client(), userAgent: "test",
		videoService: f.server.URL, poll: time.Millisecond,
		clock: func() time.Time { return time.Unix(1_800_000_000, 0) }}
}

func reading(content string) VideoPart {
	return func(_ context.Context, offset, length int64) ([]byte, error) {
		return []byte(content[offset : offset+length]), nil
	}
}

// THE RULE THIS GUARDS: a video goes to Bluesky's video service as its app
// sends one: a token from the account's server for its own uploads, the
// video in parts, the first numbered 1, and the job asked after with no
// token until the video is ready, its file named.
func TestAVideoGoesToBlueskyInParts(t *testing.T) {
	f := newFakeVideoService(t)
	blob, err := f.client().UploadVideo(context.Background(), f.server.URL, "access", 10, reading("0123456789"))
	if err != nil {
		t.Fatal(err)
	}
	if blob.Ref.Link != "bafyvideo" || blob.MimeType != "video/mp4" {
		t.Errorf("the file: %+v", blob)
	}
	if f.parts[1] != "0123" || f.parts[2] != "4567" || f.parts[3] != "89" || len(f.parts) != 3 {
		t.Errorf("the parts: %v", f.parts)
	}
	host := strings.TrimPrefix(f.server.URL, "http://")
	if got := f.audiences["com.atproto.repo.uploadBlob"]; got != "did:web:"+strings.ReplaceAll(host, ":", "%3A") {
		t.Errorf("the uploads' token is for %q", got)
	}
	if got := f.audiences["app.bsky.video.getUploadLimits"]; got != VideoServiceDID {
		t.Errorf("the limits' token is for %q", got)
	}
	if f.aborted {
		t.Error("let go, though it was sent")
	}
}

func TestAVideoBlueskyWillNotTakeIsRefused(t *testing.T) {
	t.Run("over the day's limit", func(t *testing.T) {
		f := newFakeVideoService(t)
		f.canUpload = false
		_, err := f.client().UploadVideo(context.Background(), f.server.URL, "access", 10, reading("0123456789"))
		if !errors.Is(err, ErrVideoRefused) || len(f.parts) != 0 {
			t.Errorf("answered %v, sent %v", err, f.parts)
		}
	})
	t.Run("not made ready", func(t *testing.T) {
		f := newFakeVideoService(t)
		f.ends = "JOB_STATE_FAILED"
		_, err := f.client().UploadVideo(context.Background(), f.server.URL, "access", 10, reading("0123456789"))
		if !errors.Is(err, ErrVideoRefused) || !strings.Contains(err.Error(), "video_too_long") {
			t.Errorf("answered %v", err)
		}
	})
	t.Run("too heavy", func(t *testing.T) {
		f := newFakeVideoService(t)
		_, err := f.client().UploadVideo(context.Background(), f.server.URL, "access", VideoMax+1, reading(""))
		if !errors.Is(err, ErrVideoRefused) || len(f.asked) != 0 {
			t.Errorf("answered %v, asked %v", err, f.asked)
		}
	})
}

// The account's token run out is said so, for another to be got; nothing
// is sent with it.
func TestAVideoWithAnExpiredTokenIsSaidSo(t *testing.T) {
	f := newFakeVideoService(t)
	_, err := f.client().UploadVideo(context.Background(), f.server.URL, "old", 10, reading("0123456789"))
	if !errors.Is(err, ErrExpired) || len(f.parts) != 0 {
		t.Errorf("answered %v, sent %v", err, f.parts)
	}
}

// A part that cannot be read stops the upload, and it is let go there.
func TestAnUploadThatStopsIsLetGo(t *testing.T) {
	f := newFakeVideoService(t)
	broken := func(_ context.Context, offset, length int64) ([]byte, error) {
		if offset > 0 {
			return nil, errors.New("storage is away")
		}
		return []byte("0123"), nil
	}
	_, err := f.client().UploadVideo(context.Background(), f.server.URL, "access", 10, broken)
	if err == nil || !f.aborted {
		t.Errorf("answered %v, let go %v", err, f.aborted)
	}
}

// A job not ready in the time given is given up, and said so.
func TestAVideoNotReadyInTimeIsGivenUp(t *testing.T) {
	f := newFakeVideoService(t)
	f.waiting = 1 << 30
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := f.client().UploadVideo(ctx, f.server.URL, "access", 10, reading("0123456789"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("answered %v", err)
	}
}
