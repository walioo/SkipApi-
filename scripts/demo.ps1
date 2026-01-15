$ErrorActionPreference = "Stop"

$BaseUrl = $env:BRIDGE_BASE_URL
if ([string]::IsNullOrWhiteSpace($BaseUrl)) {
  $BaseUrl = "http://localhost:8080"
}

Write-Host "BaseUrl: $BaseUrl"

Write-Host "`n== healthz =="
Invoke-RestMethod -Method Get -Uri "$BaseUrl/healthz" | ConvertTo-Json -Depth 4

Write-Host "`n== meta (status only, body is huge) =="
$code = (curl.exe -s -o NUL -w "%{http_code}" "$BaseUrl/v1/meta")
Write-Host "GET /v1/meta => $code"

Write-Host "`n== quote (osmosis uosmo -> cosmoshub uatom) =="
$quoteReq = @{
  source_asset_chain_id = "osmosis-1"
  source_asset_denom    = "uosmo"
  dest_asset_chain_id   = "cosmoshub-4"
  dest_asset_denom      = "uatom"
  # NOTE: 1000000 在某些时刻会触发 Skip 的 BAD_PRICE_ERROR（价格保护）导致 route 失败，
  # 这里用更稳定的数值作为默认验收用例。
  amount_in             = "500000"
} | ConvertTo-Json

$quote = Invoke-RestMethod -Method Post -Uri "$BaseUrl/v1/quote" -ContentType "application/json" -Body $quoteReq
$quote | ConvertTo-Json -Depth 6

Write-Host "`nquote summary:"
Write-Host "  txs_required: $($quote.skip_route.txs_required)"
Write-Host "  required_chain_addresses: $([string]::Join(',', $quote.skip_route.required_chain_addresses))"
Write-Host "  amount_out: $($quote.skip_route.amount_out)"

Write-Host "`n== route (generate signable tx) =="

# NOTE:
# 这里的地址仅用于演示“格式校验 + 能生成 msgs”，请替换为你钱包真实地址。
$chainAddrs = @{
  "osmosis-1"   = "osmo1nqh5vdl3m9zmrn7ncf646265lf4f6qyc45vle5"
  "cosmoshub-4" = "cosmos1fqsgrqjv2wjh4sf7mpfsr5jync4wahpfrtecd5"
}

$routeReq = @{
  source_asset_chain_id = "osmosis-1"
  source_asset_denom    = "uosmo"
  dest_asset_chain_id   = "cosmoshub-4"
  dest_asset_denom      = "uatom"
  amount_in             = "500000"
  slippage_tolerance_percent = "1"
  chain_ids_to_addresses = $chainAddrs
} | ConvertTo-Json -Depth 6

$route = Invoke-RestMethod -Method Post -Uri "$BaseUrl/v1/route" -ContentType "application/json" -Body $routeReq
$route | ConvertTo-Json -Depth 8

Write-Host "`nroute summary:"
Write-Host "  route_id: $($route.route_id)"
Write-Host "  txs_required: $($route.skip_route.txs_required)"
Write-Host "  msgs.txs.length: $($route.skip_msgs.txs.Count)"
Write-Host "  signer: $($route.skip_msgs.txs[0].cosmos_tx.signer_address)"
Write-Host "  chain_id: $($route.skip_msgs.txs[0].cosmos_tx.chain_id)"
Write-Host "  msg_type_url: $($route.skip_msgs.txs[0].cosmos_tx.msgs[0].msg_type_url)"

Write-Host "`n== get route record =="
$rid = $route.route_id
Invoke-RestMethod -Method Get -Uri "$BaseUrl/v1/route/$rid" | ConvertTo-Json -Depth 6


