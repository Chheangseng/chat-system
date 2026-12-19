package attachment

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Chheangseng/chat-system/backend/internal/platform/apperr"
	"github.com/Chheangseng/chat-system/backend/internal/platform/storage"
	"github.com/Chheangseng/chat-system/backend/internal/room"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RoomAccessChecker interface {
	IsActiveMember(ctx context.Context, roomID, userID uuid.UUID) (bool, error)
	GetRoomMeta(ctx context.Context, roomID uuid.UUID) (*room.RoomMeta, error)
}

type Service struct {
	repo  *Repository
	rooms RoomAccessChecker
	store storage.ObjectStore
}

func NewService(repo *Repository, rooms RoomAccessChecker, store storage.ObjectStore) *Service {
	return &Service{
		repo:  repo,
		rooms: rooms,
		store: store,
	}
}

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	base = strings.ReplaceAll(base, `"`, "")
	base = strings.ReplaceAll(base, "\r", "")
	base = strings.ReplaceAll(base, "\n", "")
	if base == "" || base == "." || base == "/" {
		return "file"
	}
	if len(base) > 180 {
		ext := filepath.Ext(base)
		base = base[:180-len(ext)] + ext
	}
	return base
}

func (s *Service) PresignUpload(ctx context.Context, roomID, uploaderID uuid.UUID, req PresignRequest) (*PresignResponse, error) {
	if s.store == nil {
		return nil, Unavailable()
	}

	contentType := strings.ToLower(strings.TrimSpace(strings.Split(req.ContentType, ";")[0]))
	if !AllowedContentTypes[contentType] {
		return nil, InvalidContentType("unsupported attachment content type: " + contentType)
	}
	if req.SizeBytes <= 0 || req.SizeBytes > MaxFileSizeBytes {
		return nil, FileTooLarge()
	}

	ok, err := s.rooms.IsActiveMember(ctx, roomID, uploaderID)
	if err != nil {
		return nil, apperr.Internal("failed to verify room membership", err)
	}
	if !ok {
		return nil, room.NotRoomMember(nil)
	}
	meta, err := s.rooms.GetRoomMeta(ctx, roomID)
	if err != nil {
		if errors.Is(err, room.ErrRoomNotFound) {
			return nil, room.RoomNotFound(err)
		}
		return nil, apperr.Internal("failed to load room", err)
	}
	if meta.Status == room.StatusArchived {
		return nil, room.RoomArchived()
	}
	if meta.Status == room.StatusFrozen {
		return nil, room.RoomFrozen()
	}

	safeName := sanitizeFilename(req.Filename)
	objID, err := uuid.NewV7()
	if err != nil {
		objID = uuid.New()
	}
	objectKey := fmt.Sprintf("rooms/%s/%s-%s", roomID.String(), objID.String(), safeName)

	a := &Attachment{
		RoomID:      roomID,
		UploaderID:  uploaderID,
		ObjectKey:   objectKey,
		Filename:    safeName,
		ContentType: contentType,
		SizeBytes:   req.SizeBytes,
		Status:      StatusPending,
	}
	if err := s.repo.Create(ctx, a); err != nil {
		return nil, apperr.Internal("failed to create attachment record", err)
	}

	uploadURL, err := s.store.PresignPut(ctx, objectKey, contentType, PresignPutTTL)
	if err != nil {
		return nil, apperr.Internal("failed to generate upload URL", err)
	}

	return &PresignResponse{
		Attachment: toResponse(a, ""),
		UploadURL:  uploadURL,
		ExpiresIn:  int(PresignPutTTL.Seconds()),
	}, nil
}

func (s *Service) CompleteUpload(ctx context.Context, attachmentID, userID uuid.UUID) (*AttachmentResponse, error) {
	if s.store == nil {
		return nil, Unavailable()
	}

	a, err := s.repo.FindByID(ctx, attachmentID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, NotFound(err)
		}
		return nil, apperr.Internal("failed to load attachment", err)
	}
	if a.UploaderID != userID {
		return nil, Forbidden("only the uploader can complete this attachment")
	}

	info, err := s.store.Stat(ctx, a.ObjectKey)
	if err != nil {
		return nil, NotUploaded(err)
	}
	if info.Size <= 0 || info.Size > MaxFileSizeBytes {
		_ = s.store.Delete(ctx, a.ObjectKey)
		_ = s.repo.MarkRejected(ctx, a.ID)
		return nil, FileTooLarge()
	}
	// Verify server-reported size matches declared intent (within exact byte check).
	if info.Size != a.SizeBytes {
		_ = s.store.Delete(ctx, a.ObjectKey)
		_ = s.repo.MarkRejected(ctx, a.ID)
		return nil, SizeMismatch(fmt.Sprintf("uploaded size %d does not match declared size %d", info.Size, a.SizeBytes))
	}
	actualCT := strings.ToLower(strings.TrimSpace(strings.Split(info.ContentType, ";")[0]))
	if actualCT != "" && actualCT != "application/octet-stream" && !AllowedContentTypes[actualCT] {
		_ = s.store.Delete(ctx, a.ObjectKey)
		_ = s.repo.MarkRejected(ctx, a.ID)
		return nil, InvalidContentType("uploaded object content type is not allowed: " + actualCT)
	}
	finalCT := a.ContentType
	if AllowedContentTypes[actualCT] {
		finalCT = actualCT
	}

	updated, err := s.repo.MarkReady(ctx, a.ID, info.Size, finalCT, info.ETag)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Already attached — return idempotently with fresh download URL.
			downloadURL, _ := s.store.PresignGet(ctx, a.ObjectKey, a.Filename, PresignGetTTL)
			resp := toResponse(a, downloadURL)
			return &resp, nil
		}
		return nil, apperr.Internal("failed to mark attachment ready", err)
	}

	downloadURL, _ := s.store.PresignGet(ctx, updated.ObjectKey, updated.Filename, PresignGetTTL)
	resp := toResponse(updated, downloadURL)
	return &resp, nil
}

func (s *Service) GetDownloadURL(ctx context.Context, attachmentID, userID uuid.UUID) (*AttachmentResponse, error) {
	if s.store == nil {
		return nil, Unavailable()
	}
	a, err := s.repo.FindByID(ctx, attachmentID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, NotFound(err)
		}
		return nil, apperr.Internal("failed to load attachment", err)
	}
	ok, err := s.rooms.IsActiveMember(ctx, a.RoomID, userID)
	if err != nil {
		return nil, apperr.Internal("failed to verify room membership", err)
	}
	if !ok {
		return nil, room.NotRoomMember(nil)
	}
	if a.Status != StatusReady && a.Status != StatusAttached {
		return nil, NotUploaded(nil)
	}
	downloadURL, err := s.store.PresignGet(ctx, a.ObjectKey, a.Filename, PresignGetTTL)
	if err != nil {
		return nil, apperr.Internal("failed to generate download URL", err)
	}
	resp := toResponse(a, downloadURL)
	return &resp, nil
}

// AttachToMessageTx satisfies message.AttachmentBinder so messages link attachments atomically.
func (s *Service) AttachToMessageTx(ctx context.Context, tx *gorm.DB, roomID, uploaderID, messageID uuid.UUID, attachmentIDs []uuid.UUID) ([]AttachmentResponse, error) {
	rows, err := s.repo.AttachToMessageTx(ctx, tx, roomID, uploaderID, messageID, attachmentIDs)
	if err != nil {
		return nil, err
	}
	out := make([]AttachmentResponse, 0, len(rows))
	for i := range rows {
		var dl string
		if s.store != nil {
			dl, _ = s.store.PresignGet(ctx, rows[i].ObjectKey, rows[i].Filename, PresignGetTTL)
		}
		out = append(out, toResponse(&rows[i], dl))
	}
	return out, nil
}

func (s *Service) FindByMessageIDs(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID][]AttachmentResponse, error) {
	grouped, err := s.repo.FindByMessageIDs(ctx, messageIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]AttachmentResponse, len(grouped))
	for msgID, rows := range grouped {
		items := make([]AttachmentResponse, 0, len(rows))
		for i := range rows {
			var dl string
			if s.store != nil {
				dl, _ = s.store.PresignGet(ctx, rows[i].ObjectKey, rows[i].Filename, PresignGetTTL)
			}
			items = append(items, toResponse(&rows[i], dl))
		}
		out[msgID] = items
	}
	return out, nil
}
