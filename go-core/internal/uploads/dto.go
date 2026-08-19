package uploads

import (
	"time"

	"github.com/google/uuid"
)

type InitUploadRequest struct {
	FileName    string `json:"file_name" binding:"required,min=1,max=255"`
	FileSize    int64  `json:"file_size" binding:"required,gt=0"`
	ContentType string `json:"content_type"`
	ChunkSize   int64  `json:"chunk_size" binding:"required,gt=0"`
	TotalChunks int    `json:"total_chunks" binding:"required,gt=0"`
	FileHash    string `json:"file_hash" binding:"required,len=64,hexadecimal"`
}

type InitUploadResponse struct {
	FileID         uuid.UUID  `json:"file_id"`
	Status         FileStatus `json:"status"`
	ChunkSize      int64      `json:"chunk_size"`
	TotalChunks    int        `json:"total_chunks"`
	UploadedChunks []int      `json:"uploaded_chunks"`
}

type ChunkAck struct {
	FileID     uuid.UUID `json:"file_id"`
	ChunkIndex int       `json:"chunk_index"`
	Received   bool      `json:"received"`
	Replicas   int       `json:"replicas"`
}

type CompleteUploadResponse struct {
	FileID      uuid.UUID  `json:"file_id"`
	Status      FileStatus `json:"status"`
	TotalChunks int        `json:"total_chunks"`
	SHA256      string     `json:"sha256"`
}

type UploadedChunksResponse struct {
	FileID         uuid.UUID `json:"file_id"`
	TotalChunks    int       `json:"total_chunks"`
	UploadedChunks []int     `json:"uploaded_chunks"`
}

type FileView struct {
	ID           uuid.UUID  `json:"id"`
	FileName     string     `json:"file_name"`
	MimeType     *string    `json:"mime_type,omitempty"`
	SizeBytes    *int64     `json:"size_bytes,omitempty"`
	Status       FileStatus `json:"status"`
	SHA256       *string    `json:"sha256,omitempty"`
	TotalChunks  *int       `json:"total_chunks,omitempty"`
	ErrorMessage *string    `json:"error_message,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func toFileView(f *File) *FileView {
	return &FileView{
		ID:           f.ID,
		FileName:     f.FileName,
		MimeType:     f.MimeType,
		SizeBytes:    f.SizeBytes,
		Status:       f.Status,
		SHA256:       f.SHA256,
		TotalChunks:  f.TotalChunks,
		ErrorMessage: f.ErrorMessage,
		CreatedAt:    f.CreatedAt,
		UpdatedAt:    f.UpdatedAt,
	}
}
