package uploads

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrFileNotFound = errors.New("file not found")

type FileRepo interface {
	Create(ctx context.Context, tx pgx.Tx, file *File) error
	UpdateStatus(ctx context.Context, tx pgx.Tx, id uuid.UUID, status FileStatus, errMsg *string) error
	SetCompleted(ctx context.Context, tx pgx.Tx, id uuid.UUID, totalChunks int, sha256 string) error
	GetByID(ctx context.Context, id uuid.UUID) (*File, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]*File, error)
	FindResumable(ctx context.Context, userID uuid.UUID, sha256 string, sizeBytes int64) (*File, error)
}

type fileRepo struct {
	pool *pgxpool.Pool
}

func NewFileRepo(pool *pgxpool.Pool) FileRepo {
	return &fileRepo{pool: pool}
}

func scanFile(row pgx.Row) (*File, error) {
	var f File

	err := row.Scan(
		&f.ID,
		&f.UserID,
		&f.FileName,
		&f.MimeType,
		&f.SizeBytes,
		&f.Status,
		&f.StoragePath,
		&f.SHA256,
		&f.TotalChunks,
		&f.ErrorMessage,
		&f.CreatedAt,
		&f.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrFileNotFound
		}
		return nil, err
	}

	return &f, nil
}

func (r *fileRepo) Create(ctx context.Context, tx pgx.Tx, file *File) error {
	query := `
		INSERT INTO files (user_id, file_name, mime_type, size_bytes, status, total_chunks, sha256)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at, updated_at
	`

	return tx.QueryRow(ctx, query,
		file.UserID,
		file.FileName,
		file.MimeType,
		file.SizeBytes,
		file.Status,
		file.TotalChunks,
		file.SHA256,
	).Scan(&file.ID, &file.CreatedAt, &file.UpdatedAt)
}

func (r *fileRepo) UpdateStatus(ctx context.Context, tx pgx.Tx, id uuid.UUID, status FileStatus, errMsg *string) error {
	query := `
		UPDATE files
		SET status = $2, error_message = $3, updated_at = now()
		WHERE id = $1
	`

	tag, err := tx.Exec(ctx, query, id, status, errMsg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrFileNotFound
	}

	return nil
}

func (r *fileRepo) SetCompleted(ctx context.Context, tx pgx.Tx, id uuid.UUID, totalChunks int, sha256 string) error {
	query := `
		UPDATE files
		SET status = 'completed', total_chunks = $2, sha256 = $3, updated_at = now()
		WHERE id = $1
	`

	tag, err := tx.Exec(ctx, query, id, totalChunks, sha256)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrFileNotFound
	}

	return nil
}

func (r *fileRepo) GetByID(ctx context.Context, id uuid.UUID) (*File, error) {
	query := `
		SELECT id, user_id, file_name, mime_type, size_bytes, status,
		       storage_path, sha256, total_chunks, error_message, created_at, updated_at
		FROM files
		WHERE id = $1
	`

	return scanFile(r.pool.QueryRow(ctx, query, id))
}

func (r *fileRepo) FindResumable(ctx context.Context, userID uuid.UUID, sha256 string, sizeBytes int64) (*File, error) {
	query := `
		SELECT id, user_id, file_name, mime_type, size_bytes, status,
		       storage_path, sha256, total_chunks, error_message, created_at, updated_at
		FROM files
		WHERE user_id = $1 AND sha256 = $2 AND size_bytes = $3 AND status IN ('pending', 'processing')
		ORDER BY created_at DESC
		LIMIT 1
	`

	return scanFile(r.pool.QueryRow(ctx, query, userID, sha256, sizeBytes))
}

func (r *fileRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]*File, error) {
	query := `
		SELECT id, user_id, file_name, mime_type, size_bytes, status,
		       storage_path, sha256, total_chunks, error_message, created_at, updated_at
		FROM files
		WHERE user_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*File
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return files, nil
}
