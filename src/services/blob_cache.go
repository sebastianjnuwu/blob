package services

import (
	"sync"
	"time"

	"blob/src/models"

	"github.com/google/uuid"
)

const (
	blobCacheTTL        = 60 * time.Second
	blobCacheMaxEntries = 5000
)

type cachedBlob struct {
	blob      models.Blob
	expiresAt time.Time
}

// blobCache is a bounded, concurrency-safe in-memory TTL cache for blob metadata
// indexed by ID and by (bucket, filename). Any mutation (Edit, Delete, Upload
// overwrite, PurgeExpired) explicitly invalidates the affected entries.
type blobCache struct {
	mu      sync.RWMutex
	byID    map[uuid.UUID]cachedBlob
	byKey   map[string]cachedBlob
	ttl     time.Duration
	maxSize int
}

func newBlobCache() *blobCache {
	return &blobCache{
		byID:    make(map[uuid.UUID]cachedBlob),
		byKey:   make(map[string]cachedBlob),
		ttl:     blobCacheTTL,
		maxSize: blobCacheMaxEntries,
	}
}

func bucketFilenameKey(bucket, filename string) string {
	return bucket + "\x00" + filename
}

func (c *blobCache) GetByID(id uuid.UUID) (*models.Blob, bool) {
	now := time.Now()
	c.mu.RLock()
	entry, ok := c.byID[id]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if now.After(entry.expiresAt) {
		c.mu.Lock()
		if cur, exists := c.byID[id]; exists && now.After(cur.expiresAt) {
			delete(c.byID, id)
		}
		c.mu.Unlock()
		return nil, false
	}
	cp := entry.blob
	return &cp, true
}

func (c *blobCache) GetByBucketFilename(bucket, filename string) (*models.Blob, bool) {
	k := bucketFilenameKey(bucket, filename)
	now := time.Now()
	c.mu.RLock()
	entry, ok := c.byKey[k]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if now.After(entry.expiresAt) {
		c.mu.Lock()
		if cur, exists := c.byKey[k]; exists && now.After(cur.expiresAt) {
			delete(c.byKey, k)
		}
		c.mu.Unlock()
		return nil, false
	}
	cp := entry.blob
	return &cp, true
}

func (c *blobCache) Set(b *models.Blob) {
	if b == nil {
		return
	}
	now := time.Now()
	exp := now.Add(c.ttl)
	if b.ExpiresAt != nil && b.ExpiresAt.Before(exp) {
		exp = *b.ExpiresAt
	}
	if !exp.After(now) {
		return
	}

	cp := *b
	entry := cachedBlob{blob: cp, expiresAt: exp}
	k := bucketFilenameKey(b.Bucket, b.Filename)

	c.mu.Lock()
	if len(c.byID) >= c.maxSize {
		for id, e := range c.byID {
			if now.After(e.expiresAt) {
				delete(c.byID, id)
			}
		}
		if len(c.byID) >= c.maxSize {
			clear(c.byID)
		}
	}
	if len(c.byKey) >= c.maxSize {
		for key, e := range c.byKey {
			if now.After(e.expiresAt) {
				delete(c.byKey, key)
			}
		}
		if len(c.byKey) >= c.maxSize {
			clear(c.byKey)
		}
	}
	c.byID[b.ID] = entry
	c.byKey[k] = entry
	c.mu.Unlock()
}

// Invalidate removes a blob from both ID and (bucket, filename) caches.
func (c *blobCache) Invalidate(id uuid.UUID, bucket, filename string) {
	c.mu.Lock()
	if existing, ok := c.byID[id]; ok {
		delete(c.byKey, bucketFilenameKey(existing.blob.Bucket, existing.blob.Filename))
		delete(c.byID, id)
	}
	if bucket != "" && filename != "" {
		delete(c.byKey, bucketFilenameKey(bucket, filename))
	}
	c.mu.Unlock()
}

// InvalidateKey removes a (bucket, filename) entry (e.g. on upload overwrite).
func (c *blobCache) InvalidateKey(bucket, filename string) {
	if bucket == "" || filename == "" {
		return
	}
	c.mu.Lock()
	delete(c.byKey, bucketFilenameKey(bucket, filename))
	c.mu.Unlock()
}
