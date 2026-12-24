package services

import (
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// A video's captions, kept by the worker as WebVTT, are stored and sent
// back as what they are (roadmap row 231 of anahita-web).
func TestAWorkersCaptionsAreWebVTT(t *testing.T) {
	if !slices.Contains(WorkerTypes, "text/vtt") {
		t.Errorf("a worker may not store text/vtt: %v", WorkerTypes)
	}
	input := &s3.GetObjectInput{}
	if err := readerRules(WorkerPrefix+"9/upload/captions-1.vtt", input); err != nil {
		t.Fatal(err)
	}
	if input.ResponseContentType == nil || *input.ResponseContentType != "text/vtt; charset=utf-8" || input.ResponseContentDisposition != nil {
		t.Errorf("sent as %v, %v", input.ResponseContentType, input.ResponseContentDisposition)
	}
}
