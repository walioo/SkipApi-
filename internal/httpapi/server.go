package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"example.com/skip-bridge/internal/config"
	"example.com/skip-bridge/internal/policy"
	"example.com/skip-bridge/internal/skipclient"
	"example.com/skip-bridge/internal/store"
)

// requestIDKey 用于在 context 中存储 request ID
type requestIDKey struct{}

// RequestIDHeader 请求 ID 的 HTTP 头名称
const RequestIDHeader = "X-Request-ID"

const (
	// 各接口的默认超时时间
	healthzTimeout = 5 * time.Second
	metaTimeout    = 60 * time.Second // assets 响应体大，给足时间
	quoteTimeout   = 30 * time.Second
	routeTimeout   = 45 * time.Second // route + msgs 两次调用
	getRouteTimeout = 5 * time.Second
)

type Dependencies struct {
	Config     config.Config
	Skip       *skipclient.Client
	Policy     *policy.Policy
	RouteStore store.RouteStore
}

type Server struct {
	cfg        config.Config
	skip       *skipclient.Client
	policy     *policy.Policy
	routeStore store.RouteStore

	metaCache *metaCache
}

func NewServer(deps Dependencies) *Server {
	return &Server{
		cfg:        deps.Config,
		skip:       deps.Skip,
		policy:     deps.Policy,
		routeStore: deps.RouteStore,
		metaCache:  newMetaCache(),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// 为每个 handler 添加超时保护
	mux.HandleFunc("GET /healthz", withTimeout(s.handleHealthz, healthzTimeout))
	mux.HandleFunc("GET /v1/meta", withTimeout(s.handleMeta, metaTimeout))
	mux.HandleFunc("POST /v1/quote", withTimeout(s.handleQuote, quoteTimeout))
	mux.HandleFunc("POST /v1/route", withTimeout(s.handleRoute, routeTimeout))
	mux.HandleFunc("GET /v1/route/{route_id}", withTimeout(s.handleGetRoute, getRouteTimeout))

	// 中间件链：RequestID -> CORS -> 路由
	// RequestID 在最外层，确保所有响应（包括 OPTIONS）都有 X-Request-ID
	var handler http.Handler = mux
	if s.cfg.CORSEnabled {
		handler = withCORS(handler, s.cfg.CORSAllowOrigins)
	}
	return withRequestID(handler)
}

// withRequestID 为每个请求生成或传递 Request ID
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 优先使用客户端传入的 Request ID
		requestID := r.Header.Get(RequestIDHeader)
		if requestID == "" {
			requestID = generateRequestID()
		}

		// 设置响应头
		w.Header().Set(RequestIDHeader, requestID)

		// 存入 context（不修改全局 logger，避免并发竞争）
		ctx := context.WithValue(r.Context(), requestIDKey{}, requestID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// generateRequestID 生成随机 Request ID
func generateRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// fallback：使用纳秒时间戳，比 time.Now().String() 更精确
		ts := time.Now().UnixNano()
		for i := 0; i < 8; i++ {
			b[i] = byte(ts >> (i * 8))
		}
	}
	return "req_" + hex.EncodeToString(b[:])
}

// GetRequestID 从 context 中获取 Request ID
func GetRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	return ""
}

// LoggerFromContext 返回带有 request_id 的 logger（并发安全）
func LoggerFromContext(ctx context.Context) *slog.Logger {
	if id := GetRequestID(ctx); id != "" {
		return slog.Default().With("request_id", id)
	}
	return slog.Default()
}

// withCORS 添加 CORS 响应头
func withCORS(next http.Handler, allowOrigins string) http.Handler {
	// 预解析允许的来源
	var origins []string
	allowAll := false
	if allowOrigins == "*" {
		allowAll = true
	} else {
		for _, o := range strings.Split(allowOrigins, ",") {
			if trimmed := strings.TrimSpace(o); trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")

		// 判断是否允许该来源
		allowed := allowAll
		if !allowed && origin != "" {
			for _, o := range origins {
				if o == origin {
					allowed = true
					break
				}
			}
		}

		if allowed && origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
			w.Header().Set("Access-Control-Max-Age", "86400") // 24 小时
		}

		// 处理预检请求
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
