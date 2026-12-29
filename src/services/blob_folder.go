package services

import (
	"context"
	"errors"
	"path"
	"strings"

	"blob/src/database"
	"blob/src/models"
)

// RenameFolder moves every blob whose bucket equals fromPrefix or starts with
// fromPrefix+"/" to the corresponding path under toPrefix, preserving all
// /blob/{id} URLs and invalidating L1 + Redis L2 metadata caches.
func (s *BlobService) RenameFolder(ctx context.Context, fromPrefix, toPrefix string) (int, error) {
	fromPrefix = strings.Trim(path.Clean("/"+strings.TrimSpace(fromPrefix)), "/")
	toPrefix = strings.Trim(path.Clean("/"+strings.TrimSpace(toPrefix)), "/")
	if fromPrefix == "" || toPrefix == "" || fromPrefix == toPrefix {
		return 0, errors.New("invalid source or destination folder prefix")
	}
	if strings.HasPrefix(toPrefix, fromPrefix+"/") {
		return 0, errors.New("cannot move a folder inside itself")
	}

	var blobs []models.Blob
	if err := database.DB.WithContext(ctx).
		Where("bucket = ? OR bucket LIKE ?", fromPrefix, fromPrefix+"/%").
		Find(&blobs).Error; err != nil {
		return 0, err
	}

	moved := 0
	for _, b := range blobs {
		oldBucket := b.Bucket
		newBucket := toPrefix + strings.TrimPrefix(oldBucket, fromPrefix)
		srcBucket, srcKey := BucketKey(b.Path)
		if srcBucket == "" {
			srcBucket = oldBucket
		}
		if srcKey == "" {
			srcKey = b.Filename
		}
		if err := s.storage.Move(ctx, srcBucket, srcKey, newBucket, srcKey); err != nil {
			return moved, err
		}
		newPath := newBucket + "/" + srcKey
		if err := database.DB.WithContext(ctx).Model(&models.Blob{}).
			Where("id = ?", b.ID).
			Updates(map[string]any{"bucket": newBucket, "path": newPath}).Error; err != nil {
			return moved, err
		}
		s.cache.Invalidate(b.ID, oldBucket, b.Filename)
		s.cache.InvalidateKey(newBucket, b.Filename)
		moved++
	}
	return moved, nil
}

// DeleteFolder removes every blob whose bucket equals prefix or starts with
// prefix+"/", prunes empty parent directories, invalidates caches, and returns
// the count of deleted objects and total freed bytes.
func (s *BlobService) DeleteFolder(ctx context.Context, prefix string) (int, int64, error) {
	prefix = strings.Trim(path.Clean("/"+strings.TrimSpace(prefix)), "/")
	if prefix == "" {
		return 0, 0, errors.New("folder prefix is required")
	}

	var blobs []models.Blob
	if err := database.DB.WithContext(ctx).
		Where("bucket = ? OR bucket LIKE ?", prefix, prefix+"/%").
		Find(&blobs).Error; err != nil {
		return 0, 0, err
	}

	deleted := 0
	var freedBytes int64
	for _, b := range blobs {
		if err := s.Delete(ctx, b.ID); err != nil {
			return deleted, freedBytes, err
		}
		deleted++
		freedBytes += b.Size
	}
	return deleted, freedBytes, nil
}
