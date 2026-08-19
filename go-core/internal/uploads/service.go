package uploads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"

	"github.com/bimal009/distributed-file-system/cmd/coordinator"
	"github.com/bimal009/distributed-file-system/configs"
	"github.com/bimal009/distributed-file-system/internal/checksum"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrForbidden            = errors.New("not the owner of this file")
	ErrChunkIndexOutOfRange = errors.New("chunk index out of range")
	ErrHashMismatch         = errors.New("chunk hash mismatch")
	ErrChunkConflict        = errors.New("chunk already stored with a different hash")
	ErrIncompleteUpload     = errors.New("not all chunks have been uploaded")
	ErrNotEnoughReplicas    = errors.New("not enough healthy storage nodes for replication")
	ErrFileNotReady         = errors.New("file is not fully uploaded yet")
	ErrChunkUnavailable     = errors.New("chunk unavailable on every replica")
)

type FileService interface {
	InitUpload(ctx context.Context, userID uuid.UUID, req InitUploadRequest) (*InitUploadResponse, error)
	UploadChunk(ctx context.Context, userID, fileID uuid.UUID, chunkIndex int, expectedSHA256 string, data []byte) (*ChunkAck, error)
	CompleteUpload(ctx context.Context, userID, fileID uuid.UUID) (*CompleteUploadResponse, error)
	GetByID(ctx context.Context, userID, fileID uuid.UUID) (*FileView, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]*FileView, error)
	ListUploadedChunks(ctx context.Context, userID, fileID uuid.UUID) (*UploadedChunksResponse, error)
	StreamFile(ctx context.Context, userID, fileID uuid.UUID, w io.Writer) error
}

type fileService struct {
	pool      *pgxpool.Pool
	fileRepo  FileRepo
	chunkRepo FileChunkRepo
	log       *slog.Logger
}

func NewFileService(pool *pgxpool.Pool, fileRepo FileRepo, chunkRepo FileChunkRepo, log *slog.Logger) FileService {
	return &fileService{pool: pool, fileRepo: fileRepo, chunkRepo: chunkRepo, log: log}
}

func (s *fileService) InitUpload(ctx context.Context, userID uuid.UUID, req InitUploadRequest) (*InitUploadResponse, error) {
	sha := strings.ToLower(req.FileHash)

	existing, err := s.fileRepo.FindResumable(ctx, userID, sha, req.FileSize)
	if err == nil {
		uploaded, err := s.uploadedIndexes(ctx, existing.ID)
		if err != nil {
			return nil, err
		}

		s.log.Info("init upload: resuming existing upload", "file_id", existing.ID, "user_id", userID)
		return &InitUploadResponse{
			FileID:         existing.ID,
			Status:         existing.Status,
			ChunkSize:      req.ChunkSize,
			TotalChunks:    req.TotalChunks,
			UploadedChunks: uploaded,
		}, nil
	} else if !errors.Is(err, ErrFileNotFound) {
		return nil, err
	}

	mimeType := req.ContentType
	totalChunks := req.TotalChunks
	fileSize := req.FileSize

	newFile := &File{
		UserID:      userID,
		FileName:    req.FileName,
		MimeType:    nullableString(mimeType),
		SizeBytes:   &fileSize,
		Status:      FileStatusPending,
		TotalChunks: &totalChunks,
		SHA256:      &sha,
	}

	if err := s.withTx(ctx, func(tx pgx.Tx) error {
		return s.fileRepo.Create(ctx, tx, newFile)
	}); err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}

	s.log.Info("init upload: created pending file", "file_id", newFile.ID, "user_id", userID, "total_chunks", totalChunks)

	return &InitUploadResponse{
		FileID:         newFile.ID,
		Status:         newFile.Status,
		ChunkSize:      req.ChunkSize,
		TotalChunks:    totalChunks,
		UploadedChunks: []int{},
	}, nil
}

func (s *fileService) UploadChunk(ctx context.Context, userID, fileID uuid.UUID, chunkIndex int, expectedSHA256 string, data []byte) (*ChunkAck, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file.UserID != userID {
		return nil, ErrForbidden
	}

	if file.Status == FileStatusCompleted {
		return &ChunkAck{FileID: fileID, ChunkIndex: chunkIndex, Received: true}, nil
	}

	if file.TotalChunks == nil || chunkIndex < 0 || chunkIndex >= *file.TotalChunks {
		return nil, ErrChunkIndexOutOfRange
	}

	actualSHA256 := checksum.SHA256HexBytes(data)
	expectedSHA256 = strings.ToLower(expectedSHA256)
	if actualSHA256 != expectedSHA256 {
		return nil, ErrHashMismatch
	}

	if existing, err := s.chunkRepo.GetByFileIDAndIndex(ctx, fileID, chunkIndex); err == nil {
		if existing.SHA256 == actualSHA256 {
			return &ChunkAck{FileID: fileID, ChunkIndex: chunkIndex, Received: true}, nil
		}
		return nil, ErrChunkConflict
	} else if !errors.Is(err, ErrFileChunkNotFound) {
		return nil, err
	}

	if file.Status == FileStatusPending {
		if err := s.withTx(ctx, func(tx pgx.Tx) error {
			return s.fileRepo.UpdateStatus(ctx, tx, fileID, FileStatusProcessing, nil)
		}); err != nil {
			return nil, fmt.Errorf("mark processing: %w", err)
		}
	}

	nodes, err := coordinator.GetHealthyNodesCached()
	if err != nil || len(nodes) < coordinator.ReplicaCount {
		return nil, ErrNotEnoughReplicas
	}

	replicaNodes, err := coordinator.GetReplicaNodes(nodes, chunkIndex, coordinator.ReplicaCount)
	if err != nil {
		return nil, ErrNotEnoughReplicas
	}

	if err := coordinator.UploadChunk(replicaNodes, fileID.String(), chunkIndex, *file.TotalChunks, data); err != nil {
		coordinator.InvalidateHealthCache()
		s.log.Error("upload chunk: replication failed", "file_id", fileID, "chunk_index", chunkIndex, "error", err)
		return nil, fmt.Errorf("replicate chunk: %w", err)
	}

	paths := make([]string, len(replicaNodes))
	for i, n := range replicaNodes {
		paths[i] = n.Path
	}
	storagePath := strings.Join(paths, ",")

	chunk := &FileChunk{
		FileID:      fileID,
		ChunkIndex:  chunkIndex,
		SizeBytes:   int64(len(data)),
		SHA256:      actualSHA256,
		StoragePath: &storagePath,
	}

	if err := s.withTx(ctx, func(tx pgx.Tx) error {
		return s.chunkRepo.Create(ctx, tx, chunk)
	}); err != nil {
		return nil, fmt.Errorf("record chunk: %w", err)
	}

	s.log.Info("upload chunk: stored", "file_id", fileID, "chunk_index", chunkIndex, "replicas", len(replicaNodes))

	return &ChunkAck{
		FileID:     fileID,
		ChunkIndex: chunkIndex,
		Received:   true,
		Replicas:   len(replicaNodes),
	}, nil
}

func (s *fileService) CompleteUpload(ctx context.Context, userID, fileID uuid.UUID) (*CompleteUploadResponse, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file.UserID != userID {
		return nil, ErrForbidden
	}

	if file.Status == FileStatusCompleted {
		return &CompleteUploadResponse{
			FileID:      file.ID,
			Status:      file.Status,
			TotalChunks: derefInt(file.TotalChunks),
			SHA256:      derefString(file.SHA256),
		}, nil
	}

	if file.TotalChunks == nil {
		return nil, ErrIncompleteUpload
	}

	count, err := s.chunkRepo.CountByFileID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if count != *file.TotalChunks {
		return nil, ErrIncompleteUpload
	}

	if err := s.withTx(ctx, func(tx pgx.Tx) error {
		return s.fileRepo.SetCompleted(ctx, tx, fileID, *file.TotalChunks, derefString(file.SHA256))
	}); err != nil {
		return nil, fmt.Errorf("complete upload: %w", err)
	}

	s.log.Info("complete upload: file completed", "file_id", fileID, "total_chunks", *file.TotalChunks)

	return &CompleteUploadResponse{
		FileID:      file.ID,
		Status:      FileStatusCompleted,
		TotalChunks: *file.TotalChunks,
		SHA256:      derefString(file.SHA256),
	}, nil
}

func (s *fileService) GetByID(ctx context.Context, userID, fileID uuid.UUID) (*FileView, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file.UserID != userID {
		return nil, ErrForbidden
	}
	return toFileView(file), nil
}

func (s *fileService) ListByUser(ctx context.Context, userID uuid.UUID) ([]*FileView, error) {
	files, err := s.fileRepo.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	views := make([]*FileView, len(files))
	for i, f := range files {
		views[i] = toFileView(f)
	}
	return views, nil
}

func (s *fileService) ListUploadedChunks(ctx context.Context, userID, fileID uuid.UUID) (*UploadedChunksResponse, error) {
	file, err := s.fileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file.UserID != userID {
		return nil, ErrForbidden
	}

	uploaded, err := s.uploadedIndexes(ctx, fileID)
	if err != nil {
		return nil, err
	}

	return &UploadedChunksResponse{
		FileID:         fileID,
		TotalChunks:    derefInt(file.TotalChunks),
		UploadedChunks: uploaded,
	}, nil
}

func (s *fileService) StreamFile(ctx context.Context, userID, fileID uuid.UUID, w io.Writer) error {
	file, err := s.fileRepo.GetByID(ctx, fileID)
	if err != nil {
		return err
	}
	if file.UserID != userID {
		return ErrForbidden
	}
	if file.Status != FileStatusCompleted {
		return ErrFileNotReady
	}

	chunks, err := s.chunkRepo.ListByFileID(ctx, fileID)
	if err != nil {
		return err
	}

	for _, c := range chunks {
		paths := strings.Split(derefString(c.StoragePath), ",")

		var data []byte
		var lastErr error
		for _, path := range paths {
			node, ok := configs.NodeByStoragePath(path)
			if !ok {
				lastErr = fmt.Errorf("no configured node for storage path %q", path)
				continue
			}
			data, lastErr = coordinator.DownloadChunk(node.Address, fileID.String(), c.ChunkIndex)
			if lastErr == nil {
				break
			}
		}
		if lastErr != nil {
			return fmt.Errorf("%w: chunk %d: %v", ErrChunkUnavailable, c.ChunkIndex, lastErr)
		}

		if _, err := w.Write(data); err != nil {
			return err
		}
	}

	return nil
}

func (s *fileService) uploadedIndexes(ctx context.Context, fileID uuid.UUID) ([]int, error) {
	chunks, err := s.chunkRepo.ListByFileID(ctx, fileID)
	if err != nil {
		return nil, err
	}

	indexes := make([]int, len(chunks))
	for i, c := range chunks {
		indexes[i] = c.ChunkIndex
	}
	sort.Ints(indexes)
	return indexes, nil
}

func (s *fileService) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func nullableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefInt(i *int) int {
	if i == nil {
		return 0
	}
	return *i
}
