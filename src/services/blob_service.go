package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"blob/src/config"
	"blob/src/database"
	"blob/src/events"
	"blob/src/metrics"
	"blob/src/models"
	"blob/src/repository"
	"blob/src/storage"

	"github.com/google/uuid"
)

type counterUpdate struct {
	id    uuid.UUID
	field string
}

var ErrBlobHasActiveSignedURLGrants = errors.New("blob has active signed URL grants")

// BlobService orchestrates blob operations, separating the HTTP layer from the
// domain logic. It depends on a storage driver and metadata repository so that
// neither the transport nor the persistence details leak into the handlers.
type BlobService struct {
	repo      *repository.BlobRepository
	storage   storage.StorageDriver
	bus       *events.Bus
	metrics   *metrics.Service
	cfg       *config.Config
	cache     *blobCache
	counterCh chan counterUpdate
}

// Blobs is the process-wide blob service.
var Blobs *BlobService

// InitBlobService builds the default blob service.
func InitBlobService() *BlobService {
	cfg := config.Env
	if cfg == nil {
		cfg = config.Load()
	}
	driver, err := storage.New("", cfg)
	if err != nil {
		// filesystem driver never fails to construct
		panic(err)
	}
	svc := &BlobService{
		repo:      repository.NewBlobRepository(database.DB),
		storage:   driver,
		bus:       events.Default,
		metrics:   metrics.Default,
		cfg:       cfg,
		cache:     newBlobCache(),
		counterCh: make(chan counterUpdate, 1024),
	}
	for range 4 {
		go svc.runCounterWorker()
	}
	Blobs = svc
	return Blobs
}

func (s *BlobService) runCounterWorker() {
	for upd := range s.counterCh {
		bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.repo.IncrementCounter(bgCtx, upd.id, upd.field)
		cancel()
	}
}

func (s *BlobService) CreateOrGetSignedURLGrant(ctx context.Context, id, blobID uuid.UUID, expiresHours, maxDownloads int64) (*models.SignedURLGrant, error) {
	maxExpiryHours := int64((1<<63 - 1) / int64(time.Hour))
	if expiresHours <= 0 || expiresHours > maxExpiryHours || maxDownloads <= 0 {
		return nil, errors.New("invalid signed URL grant settings")
	}

	now := time.Now().UTC().Truncate(time.Second)
	grant := &models.SignedURLGrant{
		ID:           id,
		BlobID:       blobID,
		ExpiresHours: expiresHours,
		ExpiresAt:    now.Add(time.Duration(expiresHours) * time.Hour),
		MaxDownloads: maxDownloads,
	}
	return s.repo.CreateOrGetSignedURLGrant(ctx, grant)
}

func (s *BlobService) ConsumeSignedURLGrant(ctx context.Context, grantID, blobID uuid.UUID, expiresAt time.Time) (bool, error) {
	return s.repo.ConsumeSignedURLGrant(ctx, grantID, blobID, expiresAt, time.Now().UTC())
}

func (s *BlobService) RecordDownload(id uuid.UUID) {
	s.enqueueCounter(counterUpdate{id: id, field: "download_count"})
}

func (s *BlobService) enqueueCounter(update counterUpdate) {
	if s.counterCh == nil {
		return
	}
	select {
	case s.counterCh <- update:
	default:
		// Drop counter update if queue is saturated rather than blocking delivery.
	}
}

// BucketKey splits a stored path ("bucket/key") into its bucket and key parts.
// Buckets may contain slashes (subfolders), so only the first segment is the
// bucket and the remainder is the key.
func BucketKey(path string) (bucket, key string) {
	idx := strings.IndexByte(path, '/')
	if idx < 0 {
		return path, ""
	}
	return path[:idx], path[idx+1:]
}

// countingReader wraps a reader and tracks the number of bytes read.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// UploadInput carries validated fields from the HTTP layer.
type UploadInput struct {
	TenantID  *uuid.UUID
	Bucket    string
	Filename  string
	Mime      string
	Size      int64
	Public    bool
	ExpiresAt *time.Time
	Metadata  map[string]interface{}
	File      io.Reader
}

func validateBucketName(bucket string) error {
	b := strings.TrimSpace(bucket)
	if b == "" {
		return fmt.Errorf("invalid bucket: empty value")
	}
	if filepath.IsAbs(b) {
		return fmt.Errorf("invalid bucket: absolute paths are not allowed")
	}
	if strings.Contains(b, "\\") {
		return fmt.Errorf("invalid bucket: backslashes are not allowed")
	}
	if strings.Contains(b, "..") {
		return fmt.Errorf("invalid bucket: parent directory references are not allowed")
	}
	if strings.Contains(b, "//") {
		return fmt.Errorf("invalid bucket: empty path segments are not allowed")
	}
	return nil
}

// Upload streams the file into storage, computes its SHA256, applies
// deduplication when enabled and persists the metadata row.
func (s *BlobService) Upload(ctx context.Context, in UploadInput) (*models.Blob, error) {
	if err := validateBucketName(in.Bucket); err != nil {
		return nil, err
	}

	id := uuid.New()
	bucket := in.Bucket
	key := id.String()

	if err := s.storage.EnsureBucket(ctx, bucket); err != nil {
		return nil, fmt.Errorf("failed to create bucket directory: %w", err)
	}

	hasher := sha256.New()
	counting := &countingReader{r: in.File}
	tee := io.TeeReader(counting, hasher)

	if err := s.storage.Put(ctx, bucket, key, tee, in.Size); err != nil {
		return nil, fmt.Errorf("failed to save file: %w", err)
	}

	hash := hex.EncodeToString(hasher.Sum(nil))
	path := bucket + "/" + key
	size := counting.n

	// Deduplication: if the same content already exists and physical
	// storage is still available, reuse it instead of keeping a copy.
	deduplicated := false
	if s.cfg.DedupEnabled {
		if existing, err := s.repo.GetByHash(ctx, hash); err == nil {
			exBucket, exKey := BucketKey(existing.Path)
			ok, _ := s.storage.Exists(ctx, exBucket, exKey)
			if ok {
				_ = s.storage.Delete(ctx, bucket, key)
				path = existing.Path
				size = existing.Size
				deduplicated = true
			}
		}
	}

	blob := models.Blob{
		ID:        id,
		TenantID:  in.TenantID,
		Bucket:    bucket,
		Filename:  in.Filename,
		Mime:      in.Mime,
		Size:      size,
		Hash:      hash,
		Path:      path,
		Public:    &in.Public,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		ExpiresAt: in.ExpiresAt,
	}
	if in.Metadata != nil {
		raw, _ := json.Marshal(in.Metadata)
		blob.Metadata = raw
	}

	if err := s.repo.Create(ctx, &blob); err != nil {
		if !deduplicated {
			_ = s.storage.Delete(ctx, bucket, key)
		}
		return nil, fmt.Errorf("failed to save blob metadata: %w", err)
	}
	if s.cache != nil {
		s.cache.InvalidateKey(blob.Bucket, blob.Filename)
		s.cache.Set(&blob)
	}

	s.bus.Publish(events.Event{
		Type:     events.BlobUploaded,
		BlobID:   blob.ID,
		Bucket:   blob.Bucket,
		Filename: blob.Filename,
		Size:     blob.Size,
		Data:     map[string]interface{}{"hash": blob.Hash, "path": blob.Path},
	})

	return &blob, nil
}

// ListResult wraps a page of blobs with pagination metadata.
type ListResult struct {
	Blobs    []models.Blob `json:"blobs"`
	Page     int           `json:"page"`
	PageSize int           `json:"per_page"`
	Count    int           `json:"count"`
	Pages    int           `json:"pages"`
	Total    int64         `json:"total"`
}

// GetByBucketFilename returns the most recent live blob for an exact bucket+filename.
func (s *BlobService) GetByBucketFilename(ctx context.Context, bucket, filename string) (*models.Blob, error) {
	if s.cache != nil {
		if cached, ok := s.cache.GetByBucketFilename(bucket, filename); ok {
			return cached, nil
		}
	}
	blob, err := s.repo.GetByBucketFilename(ctx, bucket, filename)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(blob)
	}
	return blob, nil
}

// Buckets lists distinct buckets with live objects.
func (s *BlobService) Buckets(ctx context.Context) ([]repository.Bucket, error) {
	return s.repo.Buckets(ctx)
}

// Clone persists a pre-built row (used by S3 CopyObject; shares the file).
func (s *BlobService) Clone(ctx context.Context, blob *models.Blob) error {
	if err := s.repo.Create(ctx, blob); err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.InvalidateKey(blob.Bucket, blob.Filename)
		s.cache.Set(blob)
	}
	s.bus.Publish(events.Event{
		Type:     events.BlobUploaded,
		BlobID:   blob.ID,
		Bucket:   blob.Bucket,
		Filename: blob.Filename,
		Size:     blob.Size,
		Data:     map[string]interface{}{"hash": blob.Hash, "path": blob.Path, "copy": true},
	})
	return nil
}

// List returns a paginated, filtered list of blobs.
func (s *BlobService) List(ctx context.Context, f repository.ListFilter) (*ListResult, error) {
	blobs, total, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	pages := 1
	if total > 0 {
		pages = int((total + int64(f.PageSize) - 1) / int64(f.PageSize))
	}
	return &ListResult{
		Blobs:    blobs,
		Page:     f.Page,
		PageSize: f.PageSize,
		Count:    len(blobs),
		Pages:    pages,
		Total:    total,
	}, nil
}

// Get fetches a blob by ID (served from in-memory TTL cache when available).
func (s *BlobService) Get(ctx context.Context, id uuid.UUID) (*models.Blob, error) {
	if s.cache != nil {
		if cached, ok := s.cache.GetByID(id); ok {
			return cached, nil
		}
	}
	blob, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(blob)
	}
	return blob, nil
}

// EditInput carries optional updates to a blob.
type EditInput struct {
	Metadata  map[string]interface{}
	Public    *bool
	ExpiresAt *time.Time
	Bucket    *string
	Filename  *string
}

// Edit applies field updates and moves the physical file when the bucket changes.
func (s *BlobService) Edit(ctx context.Context, id uuid.UUID, in EditInput) (*models.Blob, error) {
	blob, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if in.Metadata != nil {
		raw, _ := json.Marshal(in.Metadata)
		blob.Metadata = raw
	}
	if in.Public != nil {
		blob.Public = in.Public
	}
	if in.ExpiresAt != nil {
		blob.ExpiresAt = in.ExpiresAt
	}
	if in.Filename != nil && *in.Filename != "" {
		blob.Filename = *in.Filename
	}
	var moved bool
	var oldBucket, oldPath, srcBucket, srcKey, dstBucket, dstKey string
	if in.Bucket != nil && *in.Bucket != "" {
		if err := validateBucketName(*in.Bucket); err != nil {
			return nil, err
		}
		oldBucket = blob.Bucket
		oldPath = blob.Path
		srcBucket, srcKey = BucketKey(oldPath)
		blob.Bucket = *in.Bucket
		blob.Path = blob.Bucket + "/" + blob.ID.String()
		dstBucket, dstKey = BucketKey(blob.Path)
		if err := s.storage.Move(ctx, srcBucket, srcKey, dstBucket, dstKey); err != nil {
			blob.Bucket = oldBucket
			blob.Path = oldPath
			return nil, fmt.Errorf("failed to move file: %w", err)
		}
		moved = true
	}

	blob.UpdatedAt = time.Now().UTC()
	if err := s.repo.Update(ctx, blob); err != nil {
		if moved {
			_ = s.storage.Move(ctx, dstBucket, dstKey, srcBucket, srcKey)
			blob.Bucket = oldBucket
			blob.Path = oldPath
		}
		if errors.Is(err, repository.ErrActiveSignedURLGrants) {
			return nil, ErrBlobHasActiveSignedURLGrants
		}
		return nil, err
	}
	if s.cache != nil {
		// Invalidate old (bucket, filename) entry via byID lookup, then store updated blob.
		s.cache.Invalidate(blob.ID, oldBucket, "")
		s.cache.Set(blob)
	}
	return blob, nil
}

// Delete removes the metadata row and, when no other blob shares the physical
// file (deduplication), the file itself.
func (s *BlobService) Delete(ctx context.Context, id uuid.UUID) error {
	blob, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.removePhysicalIfUnshared(ctx, blob.Path); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.Invalidate(blob.ID, blob.Bucket, blob.Filename)
	}
	s.bus.Publish(events.Event{
		Type:     events.BlobDeleted,
		BlobID:   blob.ID,
		Bucket:   blob.Bucket,
		Filename: blob.Filename,
		Size:     blob.Size,
	})
	return nil
}

// removePhysicalIfUnshared deletes the physical object unless another metadata
// row still references the same path (shared by deduplication).
func (s *BlobService) removePhysicalIfUnshared(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	sharers, err := s.repo.CountByPath(ctx, path)
	if err != nil {
		return err
	}
	if sharers > 1 {
		return nil
	}
	bucket, key := BucketKey(path)
	return s.storage.Delete(ctx, bucket, key)
}

// BlobFile is an open, seekable file ready to be streamed.
type BlobFile struct {
	Blob    *models.Blob
	Reader  io.ReadSeekCloser
	Size    int64
	ModTime time.Time
}

// OpenFile opens the physical file for a blob and increments a counter
// (download_count or view_count). The caller is responsible for closing.
func (s *BlobService) OpenFile(ctx context.Context, id uuid.UUID, counterField string) (*BlobFile, error) {
	blob, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.OpenBlob(ctx, blob, counterField)
}

// OpenBlob opens an already-fetched blob without a redundant database lookup
// and increments the view/download counter asynchronously so it never blocks delivery.
func (s *BlobService) OpenBlob(ctx context.Context, blob *models.Blob, counterField string) (*BlobFile, error) {
	bucket, key := BucketKey(blob.Path)
	info, err := s.storage.Stat(ctx, bucket, key)
	if err != nil {
		return nil, err
	}
	reader, err := s.storage.Open(ctx, bucket, key)
	if err != nil {
		return nil, err
	}
	if counterField != "" {
		s.enqueueCounter(counterUpdate{id: blob.ID, field: counterField})
	}
	return &BlobFile{Blob: blob, Reader: reader, Size: info.Size, ModTime: info.ModTime}, nil
}

// PurgeExpired removes all blobs whose expiration has passed. It is used by
// the expiration worker.
func (s *BlobService) PurgeExpired(ctx context.Context) (int, error) {
	expired, err := s.repo.FindExpired(ctx, time.Now())
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, blob := range expired {
		if err := s.removePhysicalIfUnshared(ctx, blob.Path); err != nil {
			continue
		}
		if err := s.repo.Delete(ctx, blob.ID); err != nil {
			continue
		}
		if s.cache != nil {
			s.cache.Invalidate(blob.ID, blob.Bucket, blob.Filename)
		}
		s.bus.Publish(events.Event{
			Type:     events.BlobExpired,
			BlobID:   blob.ID,
			Bucket:   blob.Bucket,
			Filename: blob.Filename,
			Size:     blob.Size,
		})
		removed++
	}
	return removed, nil
}
