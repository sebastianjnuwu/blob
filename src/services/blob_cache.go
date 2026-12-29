package services

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"blob/src/database"
	"blob/src/models"

	"github.com/google/uuid"
)

const (
	blobCacheTTL        = 60 * time.Second
	blobRedisCacheTTL   = 5 * time.Minute
	blobRedisTimeout    = 500 * time.Millisecond
	blobCacheMaxEntries = 5000
)

func redisIDKey(id uuid.UUID) string {
	return "blob:meta:id:" + id.String()
}

func redisBucketKey(bucket, filename string) string {
	return "blob:meta:key:" + bucket + ":" + filename
}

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
		if b, hit := c.getRedis(redisIDKey(id)); hit {
			c.setLocal(b)
			return b, true
		}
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
		if b, hit := c.getRedis(redisBucketKey(bucket, filename)); hit {
			c.setLocal(b)
			return b, true
		}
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

func (c *blobCache) getRedis(key string) (*models.Blob, bool) {
	if database.RedisClient == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), blobRedisTimeout)
	defer cancel()
	raw, err := database.RedisClient.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var b models.Blob
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, false
	}
	if b.ExpiresAt != nil && time.Now().After(*b.ExpiresAt) {
		return nil, false
	}
	return &b, true
}

func (c *blobCache) setLocal(b *models.Blob) {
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

func (c *blobCache) Set(b *models.Blob) {
	if b == nil {
		return
	}
	c.setLocal(b)
	if database.RedisClient == nil {
		return
	}
	ttl := blobRedisCacheTTL
	if b.ExpiresAt != nil {
		rem := time.Until(*b.ExpiresAt)
		if rem <= 0 {
			return
		}
		if rem < ttl {
			ttl = rem
		}
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), blobRedisTimeout)
	defer cancel()
	pipe := database.RedisClient.Pipeline()
	pipe.Set(ctx, redisIDKey(b.ID), raw, ttl)
	if b.Bucket != "" && b.Filename != "" {
		pipe.Set(ctx, redisBucketKey(b.Bucket, b.Filename), raw, ttl)
	}
	_, _ = pipe.Exec(ctx)
}

// Invalidate removes a blob from both ID and (bucket, filename) caches (L1 + Redis L2).
func (c *blobCache) Invalidate(id uuid.UUID, bucket, filename string) {
	var oldBucket, oldFilename string
	c.mu.Lock()
	if existing, ok := c.byID[id]; ok {
		oldBucket, oldFilename = existing.blob.Bucket, existing.blob.Filename
		delete(c.byKey, bucketFilenameKey(oldBucket, oldFilename))
		delete(c.byID, id)
	}
	if bucket != "" && filename != "" {
		delete(c.byKey, bucketFilenameKey(bucket, filename))
	}
	c.mu.Unlock()

	if database.RedisClient != nil {
		keys := []string{redisIDKey(id)}
		if oldBucket != "" && oldFilename != "" {
			keys = append(keys, redisBucketKey(oldBucket, oldFilename))
		}
		if bucket != "" && filename != "" {
			keys = append(keys, redisBucketKey(bucket, filename))
		}
		ctx, cancel := context.WithTimeout(context.Background(), blobRedisTimeout)
		defer cancel()
		_ = database.RedisClient.Del(ctx, keys...).Err()
	}
}

// InvalidateKey removes a (bucket, filename) entry (e.g. on upload overwrite).
func (c *blobCache) InvalidateKey(bucket, filename string) {
	if bucket == "" || filename == "" {
		return
	}
	c.mu.Lock()
	delete(c.byKey, bucketFilenameKey(bucket, filename))
	c.mu.Unlock()

	if database.RedisClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), blobRedisTimeout)
		defer cancel()
		_ = database.RedisClient.Del(ctx, redisBucketKey(bucket, filename)).Err()
	}
}
