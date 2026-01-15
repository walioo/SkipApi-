package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"example.com/skip-bridge/internal/skipclient"
	"example.com/skip-bridge/internal/store"
)

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"name": "bridge-api",
		"time": time.Now().UTC().Format(time.RFC3339Nano),
	})
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// 并行调用 Skip API 以减少延迟
	type assetsResult struct {
		data skipclient.AssetsResponse
		err  error
	}
	type venuesResult struct {
		data skipclient.VenuesResponse
		err  error
	}

	assetsCh := make(chan assetsResult, 1)
	venuesCh := make(chan venuesResult, 1)

	go func() {
		data, err := s.skip.GetAssets(ctx)
		assetsCh <- assetsResult{data, err}
	}()
	go func() {
		data, err := s.skip.GetVenues(ctx)
		venuesCh <- venuesResult{data, err}
	}()

	assetsRes := <-assetsCh
	venuesRes := <-venuesCh

	assets, assetsErr := assetsRes.data, assetsRes.err
	venues, venuesErr := venuesRes.data, venuesRes.err

	// 两个都成功：更新缓存并返回新数据
	if assetsErr == nil && venuesErr == nil {
		now := time.Now().UTC()
		s.metaCache.Set(assets, venues, now)
		writeJSON(w, http.StatusOK, map[string]any{
			"assets":    assets,
			"venues":    venues,
			"stale":     false,
			"cached_at": now.Format(time.RFC3339Nano),
		})
		return
	}

	// 部分成功：混合使用新数据和缓存
	cachedAssets, cachedVenues, cachedAt, hasCache := s.metaCache.Get()

	// 构建最终响应：优先使用新数据，失败时使用缓存
	finalAssets := assets
	finalVenues := venues
	stale := false

	logger := LoggerFromContext(ctx)

	if assetsErr != nil {
		if hasCache {
			finalAssets = cachedAssets
			stale = true
			logger.Warn("skip get assets failed, using cache", "err", assetsErr)
		} else {
			// 冷启动且没有缓存：直接报错
			logger.Warn("skip get assets failed, no cache available", "err", assetsErr)
			writeErr(w, http.StatusBadGateway, "SKIP_ASSETS_FAILED", "failed to fetch assets")
			return
		}
	}

	if venuesErr != nil {
		if hasCache {
			finalVenues = cachedVenues
			stale = true
			logger.Warn("skip get venues failed, using cache", "err", venuesErr)
		} else {
			// 冷启动且没有缓存：直接报错
			logger.Warn("skip get venues failed, no cache available", "err", venuesErr)
			writeErr(w, http.StatusBadGateway, "SKIP_VENUES_FAILED", "failed to fetch venues")
			return
		}
	}

	// 如果有新数据成功，更新缓存（混合更新）
	now := time.Now().UTC()
	if assetsErr == nil || venuesErr == nil {
		if assetsErr == nil && venuesErr != nil && hasCache {
			// assets 新，venues 用缓存
			s.metaCache.Set(assets, cachedVenues, now)
		} else if assetsErr != nil && venuesErr == nil && hasCache {
			// venues 新，assets 用缓存
			s.metaCache.Set(cachedAssets, venues, now)
		}
	}

	// 响应时间：有新数据用当前时间，全用缓存则用缓存时间
	responseTime := now
	if assetsErr != nil && venuesErr != nil && hasCache {
		responseTime = cachedAt
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"assets":    finalAssets,
		"venues":    finalVenues,
		"stale":     stale,
		"cached_at": responseTime.Format(time.RFC3339Nano),
	})
}

// --- /v1/quote ---

type QuoteRequest struct {
	SourceAssetChainID string `json:"source_asset_chain_id"`
	SourceAssetDenom   string `json:"source_asset_denom"`
	DestAssetChainID   string `json:"dest_asset_chain_id"`
	DestAssetDenom     string `json:"dest_asset_denom"`
	AmountIn           string `json:"amount_in"`
}

type QuoteResponse struct {
	SkipRoute skipclient.RouteResponse `json:"skip_route"`
	// 在“尽量 1 次签名”模式下，前端可据此决定是否允许用户继续下单。
	OneTxSupported bool `json:"one_tx_supported"`
}

func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	var req QuoteRequest
	if err := readJSONWithWriter(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	if err := validateQuoteReq(req); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	// Quote 接口不强制 allow_multi_tx，让前端看到完整路由信息
	route, err := s.skip.Route(r.Context(), skipclient.RouteRequest{
		SourceAssetChainID: req.SourceAssetChainID,
		SourceAssetDenom:   req.SourceAssetDenom,
		DestAssetChainID:   req.DestAssetChainID,
		DestAssetDenom:     req.DestAssetDenom,
		AmountIn:           req.AmountIn,
	})
	if err != nil {
		writeSkipErr(w, err, "SKIP_ROUTE_FAILED", "SKIP_ROUTE_REJECTED")
		return
	}

	// 判断是否支持单签：txs_required 必须明确为 1
	oneTxSupported := route.TxsRequired == 1
	writeJSON(w, http.StatusOK, QuoteResponse{
		SkipRoute:      route,
		OneTxSupported: oneTxSupported,
	})
}

func validateQuoteReq(req QuoteRequest) error {
	if strings.TrimSpace(req.SourceAssetChainID) == "" {
		return fmt.Errorf("source_asset_chain_id is required")
	}
	if strings.TrimSpace(req.DestAssetChainID) == "" {
		return fmt.Errorf("dest_asset_chain_id is required")
	}
	if strings.TrimSpace(req.SourceAssetDenom) == "" {
		return fmt.Errorf("source_asset_denom is required")
	}
	if strings.TrimSpace(req.DestAssetDenom) == "" {
		return fmt.Errorf("dest_asset_denom is required")
	}
	if err := validateAmountIn(req.AmountIn); err != nil {
		return err
	}
	return nil
}

// validateSlippage 校验 slippage_tolerance_percent 是否为有效的数值（0-100）
func validateSlippage(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil // 空值使用默认
	}
	// 检查是否为有效的数字（支持小数）
	dotCount := 0
	for i, c := range s {
		if c == '.' {
			dotCount++
			// 只允许一个小数点，且不能在开头或结尾
			if dotCount > 1 || i == 0 || i == len(s)-1 {
				return fmt.Errorf("slippage_tolerance_percent has invalid format")
			}
			continue
		}
		if c < '0' || c > '9' {
			return fmt.Errorf("slippage_tolerance_percent must be a valid number")
		}
	}
	// 简单范围检查（0-100）
	if len(s) > 10 {
		return fmt.Errorf("slippage_tolerance_percent is too large")
	}
	return nil
}

// validateAmountIn 校验 amount_in 是否为有效的正整数字符串
func validateAmountIn(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return fmt.Errorf("amount_in is required")
	}
	// 检查是否为有效的正整数（不含前导零，除非是 "0"）
	if s == "0" {
		return fmt.Errorf("amount_in must be positive")
	}
	if s[0] == '0' && len(s) > 1 {
		return fmt.Errorf("amount_in has invalid leading zeros")
	}
	if s[0] == '-' {
		return fmt.Errorf("amount_in must be positive")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return fmt.Errorf("amount_in must be a valid integer")
		}
	}
	// 简单长度检查，防止超大数字（uint256 最大约 78 位）
	if len(s) > 80 {
		return fmt.Errorf("amount_in is too large")
	}
	return nil
}

// --- /v1/route ---

type RouteRequest struct {
	SourceAssetChainID  string            `json:"source_asset_chain_id"`
	SourceAssetDenom    string            `json:"source_asset_denom"`
	DestAssetChainID    string            `json:"dest_asset_chain_id"`
	DestAssetDenom      string            `json:"dest_asset_denom"`
	AmountIn            string            `json:"amount_in"`
	ChainIDsToAddresses map[string]string `json:"chain_ids_to_addresses"`

	// 可选：如果前端不传，用服务端默认值（BRIDGE_DEFAULT_SLIPPAGE_TOLERANCE_PERCENT）
	SlippageTolerancePercent string `json:"slippage_tolerance_percent,omitempty"`
}

type RouteResponse struct {
	RouteID   string `json:"route_id"`
	CreatedAt string `json:"created_at"`

	SkipRoute skipclient.RouteResponse `json:"skip_route"`
	SkipMsgs  skipclient.MsgsResponse  `json:"skip_msgs"`
}

func (s *Server) handleRoute(w http.ResponseWriter, r *http.Request) {
	var req RouteRequest
	if err := readJSONWithWriter(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	if err := validateRouteReq(req); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	slippage := strings.TrimSpace(req.SlippageTolerancePercent)
	if slippage == "" {
		slippage = s.cfg.DefaultSlippageTolerancePercent
	} else {
		// 校验用户传入的 slippage 是否有效
		if err := validateSlippage(slippage); err != nil {
			writeErr(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
	}

	ctx := r.Context()

	// 在 Skip 侧直接过滤多签路由，避免浪费 API 调用
	allowMultiTx := !s.cfg.RequireOneTx
	route, err := s.skip.Route(ctx, skipclient.RouteRequest{
		SourceAssetChainID: req.SourceAssetChainID,
		SourceAssetDenom:   req.SourceAssetDenom,
		DestAssetChainID:   req.DestAssetChainID,
		DestAssetDenom:     req.DestAssetDenom,
		AmountIn:           req.AmountIn,
		AllowMultiTx:       &allowMultiTx,
	})
	if err != nil {
		writeSkipErr(w, err, "SKIP_ROUTE_FAILED", "SKIP_ROUTE_REJECTED")
		return
	}
	if err := s.policy.ValidateRoute(route); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "ROUTE_POLICY_REJECTED", err.Error())
		return
	}

	if missing := missingChainAddresses(route.RequiredChainAddrs, req.ChainIDsToAddresses); len(missing) > 0 {
		writeErr(w, http.StatusBadRequest, "MISSING_CHAIN_ADDRESSES", "missing addresses for chains: "+strings.Join(missing, ","))
		return
	}

	msgs, err := s.skip.Msgs(ctx, skipclient.MsgsRequest{
		SourceAssetChainID:       route.SourceAssetChainID,
		DestAssetChainID:         route.DestAssetChainID,
		SourceAssetDenom:         route.SourceAssetDenom,
		DestAssetDenom:           route.DestAssetDenom,
		AmountIn:                 route.AmountIn,
		AmountOut:                route.AmountOut,
		Operations:               route.Operations,
		ChainIDsToAddresses:      req.ChainIDsToAddresses,
		SlippageTolerancePercent: slippage,
	})
	if err != nil {
		writeSkipErr(w, err, "SKIP_MSGS_FAILED", "SKIP_MSGS_REJECTED")
		return
	}
	if err := s.policy.ValidateMsgs(msgs); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "MSGS_POLICY_REJECTED", err.Error())
		return
	}

	now := time.Now().UTC()
	routeID := newRouteID()
	rec := store.RouteRecord{
		RouteID: routeID,
		Created: now,

		SourceAssetChainID:       req.SourceAssetChainID,
		SourceAssetDenom:         req.SourceAssetDenom,
		DestAssetChainID:         req.DestAssetChainID,
		DestAssetDenom:           req.DestAssetDenom,
		AmountIn:                 req.AmountIn,
		SlippageTolerancePercent: slippage,

		SkipRoute: route,
		SkipMsgs:  msgs,
	}
	if err := s.routeStore.Put(ctx, rec); err != nil {
		LoggerFromContext(ctx).Error("failed to store route record", "route_id", routeID, "err", err)
		// 存储失败不阻塞响应，但记录日志以便排查
	}

	writeJSON(w, http.StatusOK, RouteResponse{
		RouteID:   routeID,
		CreatedAt: now.Format(time.RFC3339Nano),
		SkipRoute: route,
		SkipMsgs:  msgs,
	})
}

func validateRouteReq(req RouteRequest) error {
	if err := validateQuoteReq(QuoteRequest{
		SourceAssetChainID: req.SourceAssetChainID,
		SourceAssetDenom:   req.SourceAssetDenom,
		DestAssetChainID:   req.DestAssetChainID,
		DestAssetDenom:     req.DestAssetDenom,
		AmountIn:           req.AmountIn,
	}); err != nil {
		return err
	}
	if len(req.ChainIDsToAddresses) == 0 {
		return fmt.Errorf("chain_ids_to_addresses is required")
	}
	return nil
}

func missingChainAddresses(required []string, provided map[string]string) []string {
	var missing []string
	for _, chainID := range required {
		addr := strings.TrimSpace(provided[chainID])
		if addr == "" {
			missing = append(missing, chainID)
		}
	}
	return missing
}

func (s *Server) handleGetRoute(w http.ResponseWriter, r *http.Request) {
	routeID := r.PathValue("route_id")
	if strings.TrimSpace(routeID) == "" {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "route_id is required")
		return
	}

	rec, ok, err := s.routeStore.Get(r.Context(), routeID)
	if err != nil {
		LoggerFromContext(r.Context()).Error("route store get failed", "route_id", routeID, "err", err)
		writeErr(w, http.StatusInternalServerError, "STORE_FAILED", "internal error")
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "route not found")
		return
	}

	writeJSON(w, http.StatusOK, rec)
}

// --- helpers ---

func newRouteID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// 极端情况下的 fallback：使用时间戳 + 简单随机
		// 这种情况几乎不会发生，但比全零 ID 更安全
		ts := time.Now().UnixNano()
		for i := 0; i < 8; i++ {
			b[i] = byte(ts >> (i * 8))
		}
	}
	return "r_" + hex.EncodeToString(b[:])
}

// maxRequestBodySize 限制请求体大小，防止恶意大请求
const maxRequestBodySize = 1 << 20 // 1MB

func readJSONWithWriter(w http.ResponseWriter, r *http.Request, out any) error {
	// 限制请求体大小，传入 ResponseWriter 以便在超限时自动关闭连接
	limited := http.MaxBytesReader(w, r.Body, maxRequestBodySize)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	return dec.Decode(out)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiError{Code: code, Message: msg})
}

type skipErrBody struct {
	Message string `json:"message"`
}

// writeSkipErr 将 Skip 的 4xx/5xx 区分开来，避免把“业务不可达/价格保护”误判成 502。
func writeSkipErr(w http.ResponseWriter, err error, failedCode, rejectedCode string) {
	var apiErr skipclient.APIError
	if errors.As(err, &apiErr) {
		msg := extractSkipMessage(apiErr.Body)
		switch {
		case apiErr.StatusCode == 429:
			writeErr(w, http.StatusServiceUnavailable, failedCode, msg)
		case apiErr.StatusCode >= 400 && apiErr.StatusCode < 500:
			writeErr(w, http.StatusUnprocessableEntity, rejectedCode, msg)
		default:
			writeErr(w, http.StatusBadGateway, failedCode, msg)
		}
		return
	}
	// 非 API 错误（网络故障等）不暴露内部细节
	writeErr(w, http.StatusBadGateway, failedCode, "upstream service unavailable")
}

func extractSkipMessage(body string) string {
	var b skipErrBody
	if json.Unmarshal([]byte(body), &b) == nil && strings.TrimSpace(b.Message) != "" {
		return b.Message
	}
	return body
}

// withTimeout 给 handler 做兜底超时（未来可扩展为中间件）。
func withTimeout(next http.HandlerFunc, d time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next(w, r.WithContext(ctx))
	}
}
