package encode

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// How far ffmpeg has got with a long piece of work, told as it goes
// (anahita-web roadmap row 226): the seconds of the file it has made so
// far, from its own report (`-progress`). The worker turns them into how
// much of the whole upload is done, so that the person waiting sees it move.

type progressKey struct{}

// WithProgress gives ffmpeg's work under ctx somebody to tell how many
// seconds of the file it has made.
func WithProgress(ctx context.Context, report func(seconds float64)) context.Context {
	return context.WithValue(ctx, progressKey{}, report)
}

// ProgressOf is who is told how far ffmpeg has got under ctx, or nil.
func ProgressOf(ctx context.Context) func(seconds float64) {
	report, _ := ctx.Value(progressKey{}).(func(seconds float64))
	return report
}

// ffmpeg runs ffmpeg, telling ctx's reporter how far it has got when there
// is one. Only for work whose output goes to a file: its report is on its
// standard output.
func ffmpeg(ctx context.Context, args ...string) error {
	report := ProgressOf(ctx)
	if report == nil {
		_, err := run(ctx, "ffmpeg", args...)
		return err
	}
	return runReporting(ctx, report, append([]string{"-progress", "pipe:1", "-nostats"}, args...)...)
}

// runReporting is run, with ffmpeg's report read line by line as it comes.
func runReporting(ctx context.Context, report func(seconds float64), args ...string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	ReadProgress(out, report)
	if err := cmd.Wait(); err != nil {
		tail := stderr.String()
		if len(tail) > 600 {
			tail = tail[len(tail)-600:]
		}
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(tail))
	}
	return nil
}

// ReadProgress reads ffmpeg's report (`key=value` lines, a block at a
// time) and tells `report` the seconds made, from `out_time_us`, or
// `out_time_ms`, which ffmpeg also gives in microseconds.
func ReadProgress(in io.Reader, report func(seconds float64)) {
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		key, value, ok := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
		if !ok || (key != "out_time_us" && key != "out_time_ms") {
			continue
		}
		micro, err := strconv.ParseInt(value, 10, 64)
		if err != nil || micro < 0 {
			continue
		}
		report(float64(micro) / 1e6)
	}
}
