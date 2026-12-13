package services

import (
	"anahita-libs/data/entities"
	"anahita-libs/proto/filepb"
	"context"
	"time"
)

type FileGRPCConfigInterface interface {
	GetFileServiceAddr() string
}

// FilesGRPCInterface is the interface for file service
type FilesGRPCInterface interface {
	// Read returns the file content
	Read(req *FileReadRequest) (*entities.File, error)

	// Edit updates a file
	Edit(req *FileEditRequest) (*entities.File, error)

	// Add creates a new file
	Add(req *FileAddRequest) (*entities.File, error)

	// Delete removes a file
	Delete(req *FileDeleteRequest) error

	// Exists checks if a file exists
	Exists(req *FileExistsRequest) (bool, error)

	// Presign returns a presigned url for the file
	Presign(req *FilePresignRequest) (string, error)

	// BatchPresign returns presigned urls for multiple files
	BatchPresign(paths []string) ([]string, error)
}

// NewFilesGRPC creates a new file service
func NewFilesGRPC(config FileGRPCConfigInterface) FilesGRPCInterface {
	return &FilesGRPC{
		config: config,
	}
}

// FilesGRPC is the file service
type FilesGRPC struct {
	config FileGRPCConfigInterface
}

// getClient returns the client, on the one connection to the service this
// process keeps (sharedConnection).
func (srv *FilesGRPC) getClient() (filepb.FileServiceClient, error) {
	conn, err := sharedConnection(srv.config.GetFileServiceAddr())
	if err != nil {
		return nil, err
	}
	return filepb.NewFileServiceClient(conn), nil
}

// Read returns the file content
func (srv *FilesGRPC) Read(req *FileReadRequest) (*entities.File, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}

	res, err := client.Read(context.Background(), &filepb.ReadRequest{
		Path: req.Path,
	})
	if err != nil {
		return nil, err
	}

	return &entities.File{
		Content:  res.File.Content,
		Path:     res.File.Path,
		Mimetype: res.File.Mimetype,
		Size:     res.File.Size,
	}, nil
}

// Edit updates a file
func (srv *FilesGRPC) Edit(req *FileEditRequest) (*entities.File, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}

	res, err := client.Edit(context.Background(), &filepb.EditRequest{
		File: &filepb.File{
			Content:  req.Content,
			Path:     req.Path,
			Mimetype: req.Mimetype,
			Size:     req.Size,
		},
	})
	if err != nil {
		return nil, err
	}

	return &entities.File{
		Content:  res.File.Content,
		Path:     res.File.Path,
		Mimetype: res.File.Mimetype,
		Size:     res.File.Size,
	}, nil
}

// Add creates a new file
func (srv *FilesGRPC) Add(req *FileAddRequest) (*entities.File, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}

	_, err = client.Add(context.Background(), &filepb.AddRequest{
		File: &filepb.File{
			Content:  req.Content,
			Path:     req.Path,
			Mimetype: req.Mimetype,
			Size:     req.Size,
		},
	})
	if err != nil {
		return nil, err
	}

	return &entities.File{
		Content:  req.Content,
		Path:     req.Path,
		Mimetype: req.Mimetype,
		Size:     req.Size,
	}, nil
}

// Delete removes a file
func (srv *FilesGRPC) Delete(req *FileDeleteRequest) error {
	client, err := srv.getClient()
	if err != nil {
		return err
	}

	_, err = client.Delete(context.Background(), &filepb.DeleteRequest{
		Path: req.Path,
	})
	if err != nil {
		return err
	}

	return nil
}

// BrowsedFile is one file Browse lists: where it is, how big, and when the
// store last wrote it.
type BrowsedFile struct {
	Path       string
	Size       int64
	ModifiedAt time.Time
}

// Browse lists a page of what is stored under a folder of assets/v1/, from
// the key after `after`, and says whether there is more. Not in
// FilesGRPCInterface: only the file sweep reads the bucket.
func (srv *FilesGRPC) Browse(prefix, after string, limit int) ([]BrowsedFile, bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, false, err
	}

	res, err := client.Browse(context.Background(), &filepb.BrowseRequest{
		Prefix: prefix,
		After:  after,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, false, err
	}

	files := make([]BrowsedFile, 0, len(res.Files))
	for _, file := range res.Files {
		files = append(files, BrowsedFile{Path: file.Path, Size: file.Size, ModifiedAt: time.Unix(file.ModifiedAt, 0)})
	}
	return files, res.More, nil
}

// Exists checks if a file exists
func (srv *FilesGRPC) Exists(req *FileExistsRequest) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}

	res, err := client.Exists(context.Background(), &filepb.ExistsRequest{
		Path: req.Path,
	})
	if err != nil {
		return false, err
	}

	return res.Exists, nil
}

// Presign returns a presigned url for the file
func (srv *FilesGRPC) Presign(req *FilePresignRequest) (string, error) {
	client, err := srv.getClient()
	if err != nil {
		return "", err
	}

	res, err := client.Presign(context.Background(), &filepb.PresignRequest{
		Path: req.Path,
	})
	if err != nil {
		return "", err
	}

	return res.Url, nil
}

// BatchPresign returns presigned urls for multiple files
func (srv *FilesGRPC) BatchPresign(paths []string) ([]string, error) {
	return srv.batchPresign(paths, false)
}

// BatchPresignPublic is BatchPresign for files anybody may see: the same
// address for the hour, which a browser keeps.
func (srv *FilesGRPC) BatchPresignPublic(paths []string) ([]string, error) {
	return srv.batchPresign(paths, true)
}

func (srv *FilesGRPC) batchPresign(paths []string, public bool) ([]string, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}

	res, err := client.BatchPresign(context.Background(), &filepb.BatchPresignRequest{
		Paths:  paths,
		Public: public,
	})
	if err != nil {
		return nil, err
	}

	return res.Urls, nil
}
