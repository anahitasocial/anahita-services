package bsky

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Videos go to Bluesky through its video service, which takes them in
// parts, makes them ready to play, and gives them to the account's own
// server itself (anahita-web roadmap row 188). Read from Bluesky's own
// app, 2026-11-30: social-app's src/lib/media/video, its multipart upload
// and the composer's polling of the job.
//
//  1. The account's server gives a token for its own uploads
//     (com.atproto.server.getServiceAuth, aud its did:web, lxm
//     com.atproto.repo.uploadBlob), and the video service is asked whether
//     the account may upload one more today (getUploadLimits, with a token
//     for the video service itself).
//  2. startUpload says how large it is, and is told how many parts to send
//     and how large each; each part is sent with uploadPart, 1 first.
//  3. finishUpload is answered with the job that makes it ready, which is
//     asked after, getJobStatus, until it is done, with the file, or failed.
const (
	VideoService    = "https://video.bsky.app"
	VideoServiceDID = "did:web:video.bsky.app"
)

// VideoMax and VideoSecondsMax are the heaviest and longest video Bluesky
// takes: 300 MB, as its app counts them, and ten minutes, since August
// 2026. One heavier or longer goes as a card that leads to it.
const (
	VideoMax        = 300 * 1000 * 1000
	VideoSecondsMax = 600
)

const (
	// How long the token for the uploads lasts, as Bluesky's app asks.
	videoTokenSeconds = 30 * 60
	// How often a job is asked after, and how often one part is tried.
	videoPollEvery = 2 * time.Second
	videoPartTries = 3
)

// ErrVideoRefused is the video service not taking a video: the account has
// reached its daily limit, or the video could not be made ready. It goes as
// a card instead; trying again would not help soon.
var ErrVideoRefused = errors.New("Bluesky's video service did not take it")

// VideoPart reads `length` bytes of the video from `offset`.
type VideoPart func(ctx context.Context, offset, length int64) ([]byte, error)

// UploadVideo gives a video of `size` bytes to Bluesky's video service for
// the account at `pds`, a part at a time, and waits for it to be ready: the
// file to name in the post. ErrExpired or ErrDenied for the account's token;
// ErrVideoRefused for a video it would not take.
func (c *Client) UploadVideo(ctx context.Context, pds, accessJWT string, size int64, read VideoPart) (*OutBlob, error) {
	if size <= 0 || size > VideoMax {
		return nil, fmt.Errorf("%w: %d bytes", ErrVideoRefused, size)
	}
	service := c.videoService
	if service == "" {
		service = VideoService
	}

	// Whether the account may upload one more today. Not knowing is no
	// reason not to try.
	if limits, err := c.serviceAuth(ctx, pds, accessJWT, VideoServiceDID, "app.bsky.video.getUploadLimits"); err == nil {
		var answer struct {
			CanUpload bool   `json:"canUpload"`
			Message   string `json:"message"`
		}
		err := c.call(ctx, http.MethodGet, service+"/xrpc/app.bsky.video.getUploadLimits", limits, nil, &answer)
		if err == nil && !answer.CanUpload {
			return nil, fmt.Errorf("%w: %s", ErrVideoRefused, answer.Message)
		}
	} else if errors.Is(err, ErrExpired) || errors.Is(err, ErrDenied) {
		return nil, err
	}

	audience, err := didWebOf(pds)
	if err != nil {
		return nil, err
	}
	token, err := c.serviceAuth(ctx, pds, accessJWT, audience, "com.atproto.repo.uploadBlob")
	if err != nil {
		return nil, err
	}

	var started struct {
		JobID         string `json:"jobId"`
		PartSizeBytes int64  `json:"partSizeBytes"`
		PartCount     int    `json:"partCount"`
	}
	start := map[string]any{"sizeBytes": size, "mimeType": "video/mp4", "name": videoName()}
	if err := c.call(ctx, http.MethodPost, service+"/xrpc/app.bsky.video.startUpload", token, start, &started); err != nil {
		return nil, err
	}
	if started.JobID == "" || started.PartSizeBytes <= 0 || started.PartCount <= 0 ||
		int64(started.PartCount) < (size+started.PartSizeBytes-1)/started.PartSizeBytes {
		return nil, fmt.Errorf("%w: began as %+v", ErrUnreadable, started)
	}

	done := false
	defer func() {
		if !done {
			// Let it go there, rather than wait for it to expire.
			abort, cancel := context.WithTimeout(context.Background(), Timeout)
			defer cancel()
			_ = c.call(abort, http.MethodPost, service+"/xrpc/app.bsky.video.abortUpload", token,
				map[string]string{"jobId": started.JobID}, nil)
		}
	}()

	for number := 1; number <= started.PartCount; number++ {
		offset := int64(number-1) * started.PartSizeBytes
		if offset >= size {
			break
		}
		length := min(started.PartSizeBytes, size-offset)
		if err := c.uploadPart(ctx, service, token, started.JobID, number, offset, length, read); err != nil {
			return nil, err
		}
	}

	var finished struct {
		CompletedJobID string     `json:"completedJobId"`
		JobStatus      *jobStatus `json:"jobStatus"`
	}
	if err := c.call(ctx, http.MethodPost, service+"/xrpc/app.bsky.video.finishUpload", token,
		map[string]string{"jobId": started.JobID}, &finished); err != nil {
		return nil, err
	}
	done = true
	if finished.JobStatus == nil || finished.JobStatus.JobID == "" {
		return nil, fmt.Errorf("%w: finished with no job", ErrUnreadable)
	}
	return c.waitForVideo(ctx, service, finished.JobStatus)
}

// jobStatus is how the job that makes a video ready stands
// (app.bsky.video.defs#jobStatus).
type jobStatus struct {
	JobID       string   `json:"jobId"`
	State       string   `json:"state"`
	Blob        *OutBlob `json:"blob"`
	Error       string   `json:"error"`
	FailureCode string   `json:"failureCode"`
	Message     string   `json:"message"`
}

// waitForVideo asks after a job until its video is ready, or it failed, or
// the time given ran out.
func (c *Client) waitForVideo(ctx context.Context, service string, status *jobStatus) (*OutBlob, error) {
	jobID := status.JobID
	for {
		switch status.State {
		case "JOB_STATE_COMPLETED":
			if status.Blob == nil || status.Blob.Ref.Link == "" {
				return nil, fmt.Errorf("%w: ready, with no file", ErrUnreadable)
			}
			return status.Blob, nil
		case "JOB_STATE_FAILED":
			return nil, fmt.Errorf("%w: %s %s %s", ErrVideoRefused, status.FailureCode, status.Error, status.Message)
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("the video was not ready in time (%s): %w", status.State, ctx.Err())
		case <-time.After(c.pollEvery()):
		}

		var answer struct {
			JobStatus *jobStatus `json:"jobStatus"`
		}
		address := service + "/xrpc/app.bsky.video.getJobStatus?" + url.Values{"jobId": {jobID}}.Encode()
		if err := c.call(ctx, http.MethodGet, address, "", nil, &answer); err != nil {
			// Asked again: the job goes on without us.
			log.Printf("Bluesky's video job %s: %v", jobID, err)
			continue
		}
		if answer.JobStatus != nil {
			status = answer.JobStatus
		}
	}
}

// uploadPart sends one part, tried a few times: one part lost on the way is
// no reason to send the whole video again.
func (c *Client) uploadPart(ctx context.Context, service, token, jobID string, number int, offset, length int64, read VideoPart) error {
	content, err := read(ctx, offset, length)
	if err != nil {
		return err
	}
	if int64(len(content)) != length {
		return fmt.Errorf("part %d: read %d bytes of %d", number, len(content), length)
	}
	address := service + "/xrpc/app.bsky.video.uploadPart?" +
		url.Values{"jobId": {jobID}, "partNumber": {fmt.Sprint(number)}}.Encode()
	client := c.slow
	if client == nil {
		client = c.http
	}
	for try := 1; ; try++ {
		err = c.send(ctx, client, http.MethodPost, address, token, "application/octet-stream", content, nil)
		if err == nil || try == videoPartTries || errors.Is(err, ErrExpired) || errors.Is(err, ErrDenied) || ctx.Err() != nil {
			return err
		}
	}
}

// serviceAuth asks the account's server for a token that lets `audience`
// act for the account in `method` alone, for a while.
func (c *Client) serviceAuth(ctx context.Context, pds, accessJWT, audience, method string) (string, error) {
	var answer struct {
		Token string `json:"token"`
	}
	address := pds + "/xrpc/com.atproto.server.getServiceAuth?" + url.Values{
		"aud": {audience},
		"lxm": {method},
		"exp": {fmt.Sprint(c.now().Unix() + videoTokenSeconds)},
	}.Encode()
	if err := c.call(ctx, http.MethodGet, address, accessJWT, nil, &answer); err != nil {
		return "", err
	}
	if answer.Token == "" {
		return "", fmt.Errorf("%w: no token", ErrUnreadable)
	}
	return answer.Token, nil
}

// didWebOf is the name of an account's server as the video service is told
// it, from its address: did:web: and its host.
func didWebOf(pds string) (string, error) {
	address, err := url.Parse(pds)
	if err != nil || address.Host == "" {
		return "", fmt.Errorf("%w: the account's server %q", ErrUnreadable, pds)
	}
	return "did:web:" + strings.ReplaceAll(address.Host, ":", "%3A"), nil
}

// videoName is the name a video is sent under: nothing of ours, as
// Bluesky's app names its own.
func videoName() string {
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	return hex.EncodeToString(random) + ".mp4"
}

func (c *Client) now() time.Time {
	if c.clock != nil {
		return c.clock()
	}
	return time.Now()
}

func (c *Client) pollEvery() time.Duration {
	if c.poll > 0 {
		return c.poll
	}
	return videoPollEvery
}
