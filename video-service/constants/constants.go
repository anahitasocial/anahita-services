package constants

import (
	"time"

	"anahita-libs/videos"
)

const (
	// Entity types
	NodeMediumVideoType = videos.NodeType
	NodeMediumAudioType = videos.AudioNodeType
	VideoService        = videos.Service

	// How big each part of an upload is. A store wants every part but the
	// last to be at least 5 MB; larger parts are fewer requests, smaller
	// ones lose less when a connection drops.
	PartSize = 8 * 1024 * 1024

	// How long an upload may sit unfinished before it is thrown away.
	AbandonedAfterHours = 24
	// How long an audio album's recordings made wait for the rest, with
	// nothing more being sent or made, before its post is made of what
	// there is (anahita-web row 205).
	AlbumWaitMinutes = 60
	// How long an upload a worker has may go without its progress moving
	// before its uploader is told it is taking longer than usual (row 226).
	StalledAfter = 3 * time.Minute

	// How many times a worker tries a video before giving up on it.
	MaxAttempts = 3
)

// What a browser may say it is sending. What it really is is decided by
// the worker, which reads it; this only turns away what could never be one.
// A GIF or an animated PNG is posted here too, as a clip that loops.
var UploadTypes = []string{"video/mp4", "video/quicktime", "video/webm", "image/gif", "image/png"}

// AudioTypes are what a browser may say a sound is: an audio post (roadmap
// row 137). MP3, M4A and AAC, Ogg and Opus, WAV, FLAC, and WebM sound.
var AudioTypes = []string{
	"audio/mpeg", "audio/mp3", "audio/mp4", "audio/x-m4a", "audio/aac", "audio/ogg", "audio/opus",
	"audio/wav", "audio/x-wav", "audio/wave", "audio/flac", "audio/x-flac", "audio/webm",
}

// AnimationTypes are those of UploadTypes that are moving pictures, held to
// the smaller limits of one.
var AnimationTypes = []string{"image/gif", "image/png"}

// Why a video failed, as the uploader is told.
const (
	FailedNotAVideo = "not_a_video"
	FailedTooLong   = "too_long"
	FailedTooLarge  = "too_large"
	FailedEncoding  = "encoding"
	// A GIF or a PNG that does not move: a photo, posted as one.
	FailedStill = "still"
	// A reply whose thread closed to its author, or whose post went, while
	// the video was being made.
	FailedClosed = "closed"
	// In a thread written in one go (roadmap row 143): the notes after it
	// could not be made (a picture in them was not the writer's, or is
	// gone), so neither was it.
	FailedThreadNotes = "thread_notes"
	// The upload before it in its thread failed or was given up, so the
	// thread stopped there.
	FailedThreadStopped = "thread_stopped"
	// An audio album of more recordings than one may hold here; and one
	// given up or posted already, which takes no more (anahita-web row
	// 205).
	FailedAlbumTooLarge = "album_too_large"
	FailedAlbumStopped  = "album_stopped"
)
