package uploads

import (
	"time"

	"github.com/google/uuid"
)

type FileStatus string

const (
	FileStatusPending    FileStatus = "pending"
	FileStatusProcessing FileStatus = "processing"
	FileStatusCompleted  FileStatus = "completed"
)

type File struct {
	ID           uuid.UUID  `db:"id" json:"id"`
	UserID       uuid.UUID  `db:"user_id" json:"user_id"`
	FileName     string     `db:"file_name" json:"file_name"`
	MimeType     *string    `db:"mime_type" json:"mime_type,omitempty"`
	SizeBytes    *int64     `db:"size_bytes" json:"size_bytes,omitempty"`
	Status       FileStatus `db:"status" json:"status"`
	StoragePath  *string    `db:"storage_path" json:"storage_path,omitempty"`
	SHA256       *string    `db:"sha256" json:"sha256,omitempty"`
	TotalChunks  *int       `db:"total_chunks" json:"total_chunks,omitempty"`
	ErrorMessage *string    `db:"error_message" json:"error_message,omitempty"`
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at" json:"updated_at"`
}

type FileChunk struct {
	ID          uuid.UUID  `db:"id" json:"id"`
	FileID      uuid.UUID  `db:"file_id" json:"file_id"`
	ChunkIndex  int        `db:"chunk_index" json:"chunk_index"`
	SizeBytes   int64      `db:"size_bytes" json:"size_bytes"`
	SHA256      string     `db:"sha256" json:"sha256"`
	StoragePath *string    `db:"storage_path" json:"storage_path,omitempty"`
	UploadedAt  *time.Time `db:"uploaded_at" json:"uploaded_at,omitempty"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
}
