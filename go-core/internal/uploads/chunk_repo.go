package uploads

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrFileChunkNotFound = errors.New("file chunk not found")

type FileChunkRepo interface {
	Create(ctx context.Context, tx pgx.Tx, chunk *FileChunk) error
	ListByFileID(ctx context.Context, fileID uuid.UUID) ([]*FileChunk, error)
	CountByFileID(ctx context.Context, fileID uuid.UUID) (int, error)
	GetByFileIDAndIndex(ctx context.Context, fileID uuid.UUID, chunkIndex int) (*FileChunk, error)
}

type fileChunkRepo struct {
	pool *pgxpool.Pool
}

func NewFileChunkRepo(pool *pgxpool.Pool) FileChunkRepo {
	return &fileChunkRepo{pool: pool}
}

func scanFileChunk(row pgx.Row) (*FileChunk, error) {
	var c FileChunk

	err := row.Scan(
		&c.ID,
		&c.FileID,
		&c.ChunkIndex,
		&c.SizeBytes,
		&c.SHA256,
		&c.StoragePath,
		&c.UploadedAt,
		&c.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrFileChunkNotFound
		}
		return nil, err
	}

	return &c, nil
}

func (r *fileChunkRepo) Create(ctx context.Context, tx pgx.Tx, chunk *FileChunk) error {
	query := `
		INSERT INTO file_chunks (file_id, chunk_index, size_bytes, sha256, storage_path, uploaded_at)
		VALUES ($1, $2, $3, $4, $5, now())
		RETURNING id, uploaded_at, created_at
	`

	return tx.QueryRow(ctx, query,
		chunk.FileID,
		chunk.ChunkIndex,
		chunk.SizeBytes,
		chunk.SHA256,
		chunk.StoragePath,
	).Scan(&chunk.ID, &chunk.UploadedAt, &chunk.CreatedAt)
}

func (r *fileChunkRepo) ListByFileID(ctx context.Context, fileID uuid.UUID) ([]*FileChunk, error) {
	query := `
		SELECT id, file_id, chunk_index, size_bytes, sha256, storage_path, uploaded_at, created_at
		FROM file_chunks
		WHERE file_id = $1
		ORDER BY chunk_index ASC
	`

	rows, err := r.pool.Query(ctx, query, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chunks []*FileChunk
	for rows.Next() {
		c, err := scanFileChunk(rows)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, c)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return chunks, nil
}

func (r *fileChunkRepo) GetByFileIDAndIndex(ctx context.Context, fileID uuid.UUID, chunkIndex int) (*FileChunk, error) {
	query := `
		SELECT id, file_id, chunk_index, size_bytes, sha256, storage_path, uploaded_at, created_at
		FROM file_chunks
		WHERE file_id = $1 AND chunk_index = $2
	`

	return scanFileChunk(r.pool.QueryRow(ctx, query, fileID, chunkIndex))
}

func (r *fileChunkRepo) CountByFileID(ctx context.Context, fileID uuid.UUID) (int, error) {
	query := `SELECT COUNT(*) FROM file_chunks WHERE file_id = $1`

	var count int
	if err := r.pool.QueryRow(ctx, query, fileID).Scan(&count); err != nil {
		return 0, err
	}

	return count, nil
}
