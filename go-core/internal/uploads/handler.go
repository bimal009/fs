package uploads

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/bimal009/distributed-file-system/responses"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxChunkBody = 1 * 1024 * 1024

type FileHandler struct {
	service FileService
}

func NewFileHandler(service FileService) *FileHandler {
	return &FileHandler{service: service}
}

func (h *FileHandler) Init(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized(err.Error()))
		return
	}

	var req InitUploadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, responses.Validation(err.Error()))
		return
	}

	result, err := h.service.InitUpload(c.Request.Context(), userID, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, responses.InternalServerError(err.Error()))
		return
	}

	c.JSON(http.StatusOK, responses.Success("upload initialized", result))
}

func (h *FileHandler) UploadChunk(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized(err.Error()))
		return
	}

	fileID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, responses.Validation("invalid file id"))
		return
	}

	chunkIndex, err := strconv.Atoi(c.Param("index"))
	if err != nil || chunkIndex < 0 {
		c.JSON(http.StatusBadRequest, responses.Validation("invalid chunk index"))
		return
	}

	sha256 := c.GetHeader("X-Chunk-SHA256")
	if sha256 == "" {
		c.JSON(http.StatusBadRequest, responses.Validation("missing X-Chunk-SHA256 header"))
		return
	}

	data, err := io.ReadAll(io.LimitReader(c.Request.Body, maxChunkBody+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, responses.Validation("failed to read chunk body"))
		return
	}
	if len(data) > maxChunkBody {
		c.JSON(http.StatusRequestEntityTooLarge, responses.Validation("chunk too large"))
		return
	}

	ack, err := h.service.UploadChunk(c.Request.Context(), userID, fileID, chunkIndex, sha256, data)
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, responses.Success("chunk received", ack))
}

func (h *FileHandler) Complete(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized(err.Error()))
		return
	}

	fileID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, responses.Validation("invalid file id"))
		return
	}

	result, err := h.service.CompleteUpload(c.Request.Context(), userID, fileID)
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, responses.Success("upload completed", result))
}

func (h *FileHandler) GetByID(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized(err.Error()))
		return
	}

	fileID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, responses.Validation("invalid file id"))
		return
	}

	file, err := h.service.GetByID(c.Request.Context(), userID, fileID)
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, responses.Success("ok", file))
}

func (h *FileHandler) ListByUser(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized(err.Error()))
		return
	}

	files, err := h.service.ListByUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, responses.InternalServerError(err.Error()))
		return
	}

	c.JSON(http.StatusOK, responses.Success("ok", files))
}

func (h *FileHandler) Download(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized(err.Error()))
		return
	}

	fileID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, responses.Validation("invalid file id"))
		return
	}

	file, err := h.service.GetByID(c.Request.Context(), userID, fileID)
	if err != nil {
		h.handleServiceError(c, err)
		return
	}
	if file.Status != FileStatusCompleted {
		c.JSON(http.StatusConflict, responses.Conflict(ErrFileNotReady.Error()))
		return
	}

	contentType := "application/octet-stream"
	if file.MimeType != nil && *file.MimeType != "" {
		contentType = *file.MimeType
	}
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", file.FileName))
	c.Header("Content-Type", contentType)
	if file.SizeBytes != nil {
		c.Header("Content-Length", strconv.FormatInt(*file.SizeBytes, 10))
	}

	if err := h.service.StreamFile(c.Request.Context(), userID, fileID, c.Writer); err != nil {
		return
	}
}

func (h *FileHandler) ListChunks(c *gin.Context) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, responses.Unauthorized(err.Error()))
		return
	}

	fileID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, responses.Validation("invalid file id"))
		return
	}

	result, err := h.service.ListUploadedChunks(c.Request.Context(), userID, fileID)
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, responses.Success("ok", result))
}

func (h *FileHandler) handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrFileNotFound):
		c.JSON(http.StatusNotFound, responses.NotFound("file not found"))
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, responses.Forbidden("not the owner of this file"))
	case errors.Is(err, ErrChunkIndexOutOfRange):
		c.JSON(http.StatusUnprocessableEntity, responses.Validation(err.Error()))
	case errors.Is(err, ErrHashMismatch):
		c.JSON(http.StatusBadRequest, responses.Validation(err.Error()))
	case errors.Is(err, ErrChunkConflict):
		c.JSON(http.StatusConflict, responses.Conflict(err.Error()))
	case errors.Is(err, ErrIncompleteUpload):
		c.JSON(http.StatusConflict, responses.Conflict(err.Error()))
	case errors.Is(err, ErrNotEnoughReplicas):
		c.JSON(http.StatusServiceUnavailable, &responses.Response[any]{Success: false, Message: err.Error(), Error: "service_unavailable"})
	default:
		c.JSON(http.StatusInternalServerError, responses.InternalServerError(err.Error()))
	}
}

func getUserID(c *gin.Context) (uuid.UUID, error) {
	raw := c.GetString("userId")
	if raw == "" {
		return uuid.UUID{}, errors.New("unauthenticated")
	}

	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.UUID{}, errors.New("invalid user id in context")
	}

	return id, nil
}
