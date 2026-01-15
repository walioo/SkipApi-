package skipclient

import (
	"encoding/json"
	"strconv"
)

// --- Common errors ---

type APIError struct {
	StatusCode int
	Body       string
}

func (e APIError) Error() string {
	return "skip api error: status=" + strconv.Itoa(e.StatusCode) + " body=" + e.Body
}

// --- GET /v2/fungible/assets ---

type AssetsResponse struct {
	ChainToAssetsMap map[string]ChainAssets `json:"chain_to_assets_map"`
}

type ChainAssets struct {
	Assets []Asset `json:"assets"`
}

type Asset struct {
	Denom             string `json:"denom"`
	ChainID           string `json:"chain_id"`
	OriginDenom       string `json:"origin_denom,omitempty"`
	OriginChainID     string `json:"origin_chain_id,omitempty"`
	Trace             string `json:"trace,omitempty"`
	IsCW20            bool   `json:"is_cw20,omitempty"`
	IsEVM             bool   `json:"is_evm,omitempty"`
	IsSVM             bool   `json:"is_svm,omitempty"`
	Symbol            string `json:"symbol,omitempty"`
	Name              string `json:"name,omitempty"`
	LogoURI           string `json:"logo_uri,omitempty"`
	Decimals          int    `json:"decimals,omitempty"`
	Description       string `json:"description,omitempty"`
	CoingeckoID       string `json:"coingecko_id,omitempty"`
	RecommendedSymbol string `json:"recommended_symbol,omitempty"`
}

// --- GET /v2/fungible/venues ---

type VenuesResponse struct {
	Venues []Venue `json:"venues"`
}

type Venue struct {
	Name    string `json:"name"`
	ChainID string `json:"chain_id"`
	LogoURI string `json:"logo_uri"`
}

// --- POST /v2/fungible/route ---

type RouteRequest struct {
	SourceAssetChainID string `json:"source_asset_chain_id"`
	SourceAssetDenom   string `json:"source_asset_denom"`
	DestAssetChainID   string `json:"dest_asset_chain_id"`
	DestAssetDenom     string `json:"dest_asset_denom"`
	AmountIn           string `json:"amount_in"`

	// AllowMultiTx 控制是否允许返回需要多次签名的路由
	// 设为 false 可在 Skip 侧直接过滤，避免浪费 API 调用
	AllowMultiTx *bool `json:"allow_multi_tx,omitempty"`

	// CumulativeAffiliateFeeBPS 联盟费用（基点），如 "100" 表示 1%
	CumulativeAffiliateFeeBPS string `json:"cumulative_affiliate_fee_bps,omitempty"`

	// SmartRelay 是否启用智能中继（可选）
	SmartRelay *bool `json:"smart_relay,omitempty"`
}

type RouteResponse struct {
	SourceAssetDenom    string            `json:"source_asset_denom"`
	SourceAssetChainID  string            `json:"source_asset_chain_id"`
	DestAssetDenom      string            `json:"dest_asset_denom"`
	DestAssetChainID    string            `json:"dest_asset_chain_id"`
	AmountIn            string            `json:"amount_in"`
	AmountOut           string            `json:"amount_out"`
	EstimatedAmountOut  string            `json:"estimated_amount_out,omitempty"`
	EstimatedFees       json.RawMessage   `json:"estimated_fees,omitempty"`
	EstimatedRouteSecs  int64             `json:"estimated_route_duration_seconds,omitempty"`
	Operations          []json.RawMessage `json:"operations"`
	RequiredChainAddrs  []string          `json:"required_chain_addresses,omitempty"`
	TxsRequired         int               `json:"txs_required,omitempty"`
	DoesSwap            bool              `json:"does_swap,omitempty"`
	SwapVenue           *Venue            `json:"swap_venue,omitempty"`
	SwapVenues          []Venue           `json:"swap_venues,omitempty"`
	ChainIDs            []string          `json:"chain_ids,omitempty"`
	SwapPriceImpactPerc string            `json:"swap_price_impact_percent,omitempty"`
	USDAmountIn         string            `json:"usd_amount_in,omitempty"`
	USDAmountOut        string            `json:"usd_amount_out,omitempty"`
	RequiredChainMap    map[string]bool   `json:"-"`
	Extra               map[string]any    `json:"-"`
}

// --- POST /v2/fungible/msgs ---

type MsgsRequest struct {
	SourceAssetChainID string `json:"source_asset_chain_id"`
	DestAssetChainID   string `json:"dest_asset_chain_id"`
	SourceAssetDenom   string `json:"source_asset_denom"`
	DestAssetDenom     string `json:"dest_asset_denom"`
	AmountIn           string `json:"amount_in"`
	AmountOut          string `json:"amount_out"`

	Operations []json.RawMessage `json:"operations"`

	ChainIDsToAddresses      map[string]string `json:"chain_ids_to_addresses"`
	SlippageTolerancePercent string            `json:"slippage_tolerance_percent"`
}

type MsgsResponse struct {
	EstimatedFees json.RawMessage `json:"estimated_fees,omitempty"`
	MinAmountOut  string          `json:"min_amount_out,omitempty"`
	Msgs          []MsgWrapper    `json:"msgs"`
	Txs           []TxWrapper     `json:"txs"`
}

type MsgWrapper struct {
	MultiChainMsg MultiChainMsg `json:"multi_chain_msg"`
}

type MultiChainMsg struct {
	ChainID    string   `json:"chain_id"`
	Path       []string `json:"path"`
	Msg        string   `json:"msg"`
	MsgTypeURL string   `json:"msg_type_url"`
}

type TxWrapper struct {
	OperationsIndices []int     `json:"operations_indices,omitempty"`
	CosmosTx          *CosmosTx `json:"cosmos_tx,omitempty"`

	// 预留：当路线需要 EVM/SVM 等交易时，Skip 可能返回 evm_tx/svm_tx 等字段。
	// 为了让你们的后端在不升级的情况下也能“透传”，这里用 RawMessage 接住。
	EvmTx json.RawMessage `json:"evm_tx,omitempty"`
	SvmTx json.RawMessage `json:"svm_tx,omitempty"`
}

type CosmosTx struct {
	ChainID       string      `json:"chain_id"`
	Path          []string    `json:"path"`
	SignerAddress string      `json:"signer_address"`
	Msgs          []CosmosMsg `json:"msgs"`
}

type CosmosMsg struct {
	Msg        string `json:"msg"`
	MsgTypeURL string `json:"msg_type_url"`
}
