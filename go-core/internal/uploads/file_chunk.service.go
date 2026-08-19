package uploads

import (
	"context"

	"github.com/google/uuid"
)

type FileChunkService interface {
	ListByFile(ctx context.Context, fileID uuid.UUID) ([]*FileChunk, error)
	CountByFile(ctx context.Context, fileID uuid.UUID) (int, error)
}

type fileChunkService struct {
	repo FileChunkRepo
}

func NewFileChunkService(repo FileChunkRepo) FileChunkService {
	return &fileChunkService{repo: repo}
}

func (s *fileChunkService) ListByFile(ctx context.Context, fileID uuid.UUID) ([]*FileChunk, error) {
	return s.repo.ListByFileID(ctx, fileID)
}

func (s *fileChunkService) CountByFile(ctx context.Context, fileID uuid.UUID) (int, error) {
	return s.repo.CountByFileID(ctx, fileID)
}
