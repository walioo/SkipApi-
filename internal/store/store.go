package store

import (
	"context"
	"time"

	"example.com/skip-bridge/internal/skipclient"
)

type RouteRecord struct {
	RouteID string    `json:"route_id"`
	Created time.Time `json:"created_at"`

	// Request inputs (normalized)
	SourceAssetChainID       string `json:"source_asset_chain_id"`
	SourceAssetDenom         string `json:"source_asset_denom"`
	DestAssetChainID         string `json:"dest_asset_chain_id"`
	DestAssetDenom           string `json:"dest_asset_denom"`
	AmountIn                 string `json:"amount_in"`
	SlippageTolerancePercent string `json:"slippage_tolerance_percent"`

	// Skip raw responses (useful for debugging)
	SkipRoute skipclient.RouteResponse `json:"skip_route"`
	SkipMsgs  skipclient.MsgsResponse  `json:"skip_msgs"`
}

type RouteStore interface {
	Put(ctx context.Context, r RouteRecord) error
	Get(ctx context.Context, routeID string) (RouteRecord, bool, error)
}
