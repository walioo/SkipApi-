package policy

import (
	"fmt"

	"example.com/skip-bridge/internal/skipclient"
)

type Config struct {
	RequireOneTx bool
}

type Policy struct {
	cfg Config
}

func New(cfg Config) *Policy {
	return &Policy{cfg: cfg}
}

// ValidateRoute 用于在服务端强制约束“尽量 1 次签名”的产品策略。
// 当前策略以 Skip 的返回字段为准：
// - /v2/fungible/route: txs_required
// - /v2/fungible/msgs:  txs 的数量
func (p *Policy) ValidateRoute(route skipclient.RouteResponse) error {
	if !p.cfg.RequireOneTx {
		return nil
	}
	// txs_required 必须明确为 1；0 表示 Skip 未返回该字段，视为不确定
	if route.TxsRequired != 1 {
		if route.TxsRequired == 0 {
			return fmt.Errorf("route txs_required is unknown (0), policy requires exactly 1")
		}
		return fmt.Errorf("route requires %d txs, policy forbids multi-tx", route.TxsRequired)
	}
	return nil
}

func (p *Policy) ValidateMsgs(msgs skipclient.MsgsResponse) error {
	if !p.cfg.RequireOneTx {
		return nil
	}
	if len(msgs.Txs) != 1 {
		return fmt.Errorf("msgs returns %d txs, policy expects exactly 1", len(msgs.Txs))
	}
	return nil
}
