package handlers

import (
	"anahita-libs/apidoc"
	"anahita-libs/photos"
	"anahita-libs/responses"
)

// What the routes take and send, for the API reference (cmd/api/routes.go).

// Uploaded is an image stored for a post that is not made yet.
type Uploaded struct {
	// What the post names it by, in `uploads`.
	UploadID int64 `json:"upload_id"`
	// In pixels.
	Width int `json:"width"`
	// In pixels.
	Height int `json:"height"`
	// Each size made of it, as a post's pictures are sent.
	URLs map[string]responses.Image `json:"urls"`
}

// FilesRefusal says why a post's images were refused, and how many a post
// may have.
type FilesRefusal = photos.FilesRefusal

// PhotoUpload is one image for a post. The handler reads these with
// c.Param and c.FormFile; nothing binds into it.
type PhotoUpload struct {
	// The profile the post will be on.
	OwnerID int64 `param:"owner_id"`
	// The image: a JPEG, a PNG, a WebP, a HEIC or an AVIF, of at most 10 MB.
	File apidoc.File `form:"file" validate:"required"`
	// How it was taken, as the client read it from the original, for a
	// client that sends the photo drawn again and so without its EXIF:
	// JSON with any of make, model, lens, focal_length (mm),
	// focal_length_35mm (mm), f_number, exposure_time (seconds), iso, flash
	// (EXIF's number), taken (EXIF's "2026:11:28 16:42:10") and offset
	// ("-08:00"). Passed over when the file carries its own; nothing else is
	// read (docs/photos.md, "Camera details").
	Camera string `form:"camera"`
}

// PhotoDownloadRequest names an image of a post to download. The handler
// reads these with c.Param and c.QueryParam; nothing binds into it.
type PhotoDownloadRequest struct {
	// The post's id.
	ID int64 `param:"id"`
	// Which of its images, from 0. The first when left out.
	File int `query:"file"`
}
