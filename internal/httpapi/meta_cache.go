package httpapi

import (
	"sync"
	"time"

	"example.com/skip-bridge/internal/skipclient"
)

const (
	// metaCacheTTL 缓存有效期，超过此时间的缓存会被标记为 stale
	metaCacheTTL = 10 * time.Minute
	// metaCacheMaxAge 缓存最大存活时间，超过此时间拒绝使用缓存
	metaCacheMaxAge = 1 * time.Hour
)

type metaCache struct {
	mu sync.RWMutex

	assets    skipclient.AssetsResponse
	venues    skipclient.VenuesResponse
	updatedAt time.Time
	ok        bool
}

func newMetaCache() *metaCache {
	return &metaCache{}
}

// Get 返回缓存数据。ok 为 false 表示无缓存或缓存已超过最大存活时间。
// 调用方应检查 updatedAt 判断数据新鲜度。
func (c *metaCache) Get() (assets skipclient.AssetsResponse, venues skipclient.VenuesResponse, updatedAt time.Time, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.ok {
		return skipclient.AssetsResponse{}, skipclient.VenuesResponse{}, time.Time{}, false
	}
	// 超过最大存活时间，拒绝使用缓存
	if time.Since(c.updatedAt) > metaCacheMaxAge {
		return skipclient.AssetsResponse{}, skipclient.VenuesResponse{}, time.Time{}, false
	}
	return c.assets, c.venues, c.updatedAt, true
}

// IsStale 判断缓存是否过期（超过 TTL 但未超过最大存活时间）
func (c *metaCache) IsStale() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.ok {
		return true
	}
	return time.Since(c.updatedAt) > metaCacheTTL
}

func (c *metaCache) Set(assets skipclient.AssetsResponse, venues skipclient.VenuesResponse, updatedAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.assets = assets
	c.venues = venues
	c.updatedAt = updatedAt
	c.ok = true
}


