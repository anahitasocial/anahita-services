package handlers

import (
	"anahita-libs/proto/filepb"
	"context"
	"log"
)

type fileHandler struct {
	filepb.FileServiceServer
	env *Env
}

func NewFileHandler(env *Env) *fileHandler {
	return &fileHandler{env: env}
}

// Read reads a file
func (h *fileHandler) Read(ctx context.Context, req *filepb.ReadRequest) (*filepb.ReadResponse, error) {
	log.Printf("Received Read request: %v", req.Path)

	file, err := h.env.Services.Storage.Read(req.Path)
	if err != nil {
		return nil, err
	}

	return &filepb.ReadResponse{
		File: file,
	}, nil
}

// Edit edits a file
func (h *fileHandler) Edit(ctx context.Context, req *filepb.EditRequest) (*filepb.EditResponse, error) {
	log.Printf("Received Edit request: %v", req.File.Path)

	err := h.env.Services.Storage.Edit(req.File)
	if err != nil {
		return nil, err
	}

	return &filepb.EditResponse{}, nil
}

// Add adds a file
func (h *fileHandler) Add(ctx context.Context, req *filepb.AddRequest) (*filepb.AddResponse, error) {
	log.Printf("Received Add request: %v", req.File.Path)

	err := h.env.Services.Storage.Add(req.File)
	if err != nil {
		return nil, err
	}

	return &filepb.AddResponse{}, nil
}

// Delete deletes a file
func (h *fileHandler) Delete(ctx context.Context, req *filepb.DeleteRequest) (*filepb.DeleteResponse, error) {
	log.Printf("Received Delete request: %v", req.Path)

	err := h.env.Services.Storage.Delete(req.Path)
	if err != nil {
		return nil, err
	}

	return &filepb.DeleteResponse{}, nil
}

// Browse lists a page of what is stored under a folder of assets/v1/,
// for the file sweep.
func (h *fileHandler) Browse(ctx context.Context, req *filepb.BrowseRequest) (*filepb.BrowseResponse, error) {
	files, more, err := h.env.Services.Storage.Browse(req.Prefix, req.After, int(req.Limit))
	if err != nil {
		return nil, err
	}
	return &filepb.BrowseResponse{Files: files, More: more}, nil
}

// Exists checks if a file exists
func (h *fileHandler) Exists(ctx context.Context, req *filepb.ExistsRequest) (*filepb.ExistsResponse, error) {
	log.Printf("Received Exists request: %v", req.Path)

	exists, err := h.env.Services.Storage.Exists(req.Path)
	if err != nil {
		return nil, err
	}

	return &filepb.ExistsResponse{
		Exists: exists,
	}, nil
}

// Presign generates a presigned URL
func (h *fileHandler) Presign(ctx context.Context, req *filepb.PresignRequest) (*filepb.PresignResponse, error) {
	log.Printf("Received Presign request: %v", req.Path)

	var (
		url string
		err error
	)
	switch {
	case req.DownloadName != "":
		url, err = h.env.Services.Storage.PresignDownload(req.Path, req.DownloadName)
	case req.Public:
		url, err = h.env.Services.Storage.PresignPublic(req.Path)
	default:
		url, err = h.env.Services.Storage.Presign(req.Path)
	}
	if err != nil {
		return nil, err
	}

	return &filepb.PresignResponse{
		Url: url,
	}, nil
}

// BatchPresign generates presigned URLs for multiple files
func (h *fileHandler) BatchPresign(ctx context.Context, req *filepb.BatchPresignRequest) (*filepb.BatchPresignResponse, error) {
	log.Printf("Received BatchPresign request: %v", req.Paths)

	var (
		urls []string
		err  error
	)
	if req.Public {
		urls, err = h.env.Services.Storage.BatchPresignPublic(req.Paths)
	} else {
		urls, err = h.env.Services.Storage.BatchPresign(req.Paths)
	}
	if err != nil {
		return nil, err
	}

	return &filepb.BatchPresignResponse{
		Urls: urls,
	}, nil
}

// Ping checks if the service is up
func (h *fileHandler) Ping(ctx context.Context, req *filepb.PingRequest) (*filepb.PingResponse, error) {
	log.Printf("Received Ping request: %v", req)

	return &filepb.PingResponse{
		Message: "pong",
	}, nil
}

// UploadStart begins a large file a browser sends in parts.
func (h *fileHandler) UploadStart(ctx context.Context, req *filepb.UploadStartRequest) (*filepb.UploadStartResponse, error) {
	log.Printf("Received UploadStart request: %v", req.Path)

	id, err := h.env.Services.Storage.UploadStart(req.Path)
	if err != nil {
		return nil, err
	}

	return &filepb.UploadStartResponse{UploadId: id}, nil
}

// UploadParts signs the addresses its parts are written to.
func (h *fileHandler) UploadParts(ctx context.Context, req *filepb.UploadPartsRequest) (*filepb.UploadPartsResponse, error) {
	urls, err := h.env.Services.Storage.UploadParts(req.Path, req.UploadId, req.PartNumbers)
	if err != nil {
		return nil, err
	}

	return &filepb.UploadPartsResponse{Urls: urls}, nil
}

// UploadComplete makes one file of the parts.
func (h *fileHandler) UploadComplete(ctx context.Context, req *filepb.UploadCompleteRequest) (*filepb.UploadCompleteResponse, error) {
	log.Printf("Received UploadComplete request: %v", req.Path)

	size, err := h.env.Services.Storage.UploadComplete(req.Path, req.UploadId, req.MaxSize)
	if err != nil {
		return nil, err
	}

	return &filepb.UploadCompleteResponse{Size: size}, nil
}

// UploadAbort throws an upload away.
func (h *fileHandler) UploadAbort(ctx context.Context, req *filepb.UploadAbortRequest) (*filepb.UploadAbortResponse, error) {
	log.Printf("Received UploadAbort request: %v", req.Path)

	if err := h.env.Services.Storage.UploadAbort(req.Path, req.UploadId); err != nil {
		return nil, err
	}

	return &filepb.UploadAbortResponse{}, nil
}

// Stat says whether a file is there and how big it is.
func (h *fileHandler) Stat(ctx context.Context, req *filepb.StatRequest) (*filepb.StatResponse, error) {
	exists, size, contentType, err := h.env.Services.Storage.Stat(req.Path)
	if err != nil {
		return nil, err
	}

	return &filepb.StatResponse{Exists: exists, Size: size, ContentType: contentType}, nil
}

// DownloadURL is an address another service reads a large file at.
func (h *fileHandler) DownloadURL(ctx context.Context, req *filepb.TransferRequest) (*filepb.TransferResponse, error) {
	url, err := h.env.Services.Storage.DownloadURL(req.Path)
	if err != nil {
		return nil, err
	}

	return &filepb.TransferResponse{Url: url}, nil
}

// UploadURL is an address a worker writes one of its files to.
func (h *fileHandler) UploadURL(ctx context.Context, req *filepb.TransferRequest) (*filepb.TransferResponse, error) {
	log.Printf("Received StoreURL request: %v", req.Path)

	url, err := h.env.Services.Storage.UploadURL(req.Path, req.ContentType)
	if err != nil {
		return nil, err
	}

	return &filepb.TransferResponse{Url: url}, nil
}
