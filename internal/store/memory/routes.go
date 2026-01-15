package memory

import (
	"context"
	"sync"
	"time"

	"example.com/skip-bridge/internal/store"
)

const (
	// 默认容量上限，防止 OOM
	defaultMaxEntries = 10000
	// 默认 TTL，过期数据会被清理
	defaultTTL = 24 * time.Hour
	// 清理间隔
	cleanupInterval = 10 * time.Minute
)

type RouteStore struct {
	mu         sync.RWMutex
	m          map[string]store.RouteRecord
	maxEntries int
	ttl        time.Duration
	stopClean  chan struct{}
}

func NewRouteStore() *RouteStore {
	return NewRouteStoreWithConfig(defaultMaxEntries, defaultTTL)
}

func NewRouteStoreWithConfig(maxEntries int, ttl time.Duration) *RouteStore {
	if maxEntries <= 0 {
		maxEntries = defaultMaxEntries
	}
	if ttl <= 0 {
		ttl = defaultTTL
	}
	s := &RouteStore{
		m:          make(map[string]store.RouteRecord),
		maxEntries: maxEntries,
		ttl:        ttl,
		stopClean:  make(chan struct{}),
	}
	go s.cleanupLoop()
	return s
}

func (s *RouteStore) cleanupLoop() {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.cleanup()
		case <-s.stopClean:
			return
		}
	}
}

func (s *RouteStore) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for id, r := range s.m {
		if now.Sub(r.Created) > s.ttl {
			delete(s.m, id)
		}
	}
}

// Close 停止后台清理协程
func (s *RouteStore) Close() {
	close(s.stopClean)
}

func (s *RouteStore) Put(_ context.Context, r store.RouteRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 容量检查：如果已满，先清理过期数据
	if len(s.m) >= s.maxEntries {
		now := time.Now()
		for id, rec := range s.m {
			if now.Sub(rec.Created) > s.ttl {
				delete(s.m, id)
			}
		}
	}

	// 如果仍然满，删除最老的记录（简单 LRU 策略）
	if len(s.m) >= s.maxEntries {
		var oldestID string
		var oldestTime time.Time
		for id, rec := range s.m {
			if oldestID == "" || rec.Created.Before(oldestTime) {
				oldestID = id
				oldestTime = rec.Created
			}
		}
		if oldestID != "" {
			delete(s.m, oldestID)
		}
	}

	s.m[r.RouteID] = r
	return nil
}

func (s *RouteStore) Get(_ context.Context, routeID string) (store.RouteRecord, bool, error) {
	s.mu.RLock()
	r, ok := s.m[routeID]
	if !ok {
		s.mu.RUnlock()
		return store.RouteRecord{}, false, nil
	}
	// 检查 TTL
	if time.Since(r.Created) > s.ttl {
		s.mu.RUnlock()
		// 懒删除：升级为写锁并删除过期记录
		s.mu.Lock()
		// 双重检查，避免竞态
		if r2, exists := s.m[routeID]; exists && time.Since(r2.Created) > s.ttl {
			delete(s.m, routeID)
		}
		s.mu.Unlock()
		return store.RouteRecord{}, false, nil
	}
	s.mu.RUnlock()
	return r, true, nil
}
