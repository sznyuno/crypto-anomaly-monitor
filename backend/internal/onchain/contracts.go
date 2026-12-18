package onchain

import (
	"context"
	"database/sql"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
)

func store(ctx context.Context, db *sql.DB, c *Contract) error {
	c.Address = Normalize(c.Chain, c.Address)
	return db.QueryRowContext(ctx, `insert into token_contracts(symbol_code,base_asset,chain,contract_address,decimals,is_active,created_at)
 values($1,$2,$3,$4,$5,true,now()) on conflict(symbol_code,chain,contract_address) do update set decimals=excluded.decimals,is_active=true returning id`,
		c.Code, strings.TrimSuffix(c.Code, "USDT"), c.Chain, c.Address, c.Decimals).Scan(&c.ID)
}

func Seed(ctx context.Context, db *sql.DB) error {
	contracts := slices.Clone(ref.Contracts)
	for _, entry := range strings.Split(config.Env("ONCHAIN_TOKEN_CONTRACTS", ""), ",") {
		parts := strings.Split(entry, "|")
		if len(parts) < 3 {
			parts = strings.Split(entry, ":")
		}
		if len(parts) < 3 {
			continue
		}
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		c := Contract{Code: strings.ToUpper(parts[0]), Chain: strings.ToLower(parts[1]), Address: parts[2], Decimals: 18}
		if c.Chain == "solana" {
			c.Decimals = 9
		}
		if len(parts) > 3 {
			if n, e := strconv.Atoi(parts[3]); e == nil {
				c.Decimals = n
			}
		}
		contracts = append(contracts, c)
	}
	for _, c := range contracts {
		if c.Chain == "hyperevm" && !config.Enabled("HYPEREVM_ENABLED", false) {
			continue
		}
		if err := store(ctx, db, &c); err != nil {
			return err
		}
	}
	return nil
}

func (p *Provider) Contracts(ctx context.Context, db *sql.DB, code string) ([]Contract, string, error) {
	rows, err := db.QueryContext(ctx, `select id,chain,contract_address,decimals from token_contracts where is_active and symbol_code=$1 order by id`, code)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var contracts []Contract
	for rows.Next() {
		c := Contract{Code: code}
		if err = rows.Scan(&c.ID, &c.Chain, &c.Address, &c.Decimals); err != nil {
			return nil, "", err
		}
		if c.Chain == "hyperevm" && !config.Enabled("HYPEREVM_ENABLED", false) {
			continue
		}
		contracts = append(contracts, c)
	}
	if err = rows.Err(); err != nil {
		return nil, "", err
	}
	base := strings.TrimSuffix(code, "USDT")
	if len(contracts) > 0 {
		if slices.Contains([]string{"ADA", "BCH", "DOGE", "XRP", "ZEC"}, base) {
			for _, c := range contracts {
				if c.Chain == "bnb" {
					return []Contract{c}, "no_activity", nil
				}
			}
		}
		return contracts, "no_activity", nil
	}
	if slices.Contains(ref.Native, base) {
		return nil, "native_asset", nil
	}
	if !config.Enabled("ONCHAIN_TOKEN_AUTO_DISCOVERY_ENABLED", true) {
		return nil, "no_contract", nil
	}
	var result struct{ Coins []struct{ ID, Symbol string } }
	if err = p.call(ctx, "/search?query="+url.QueryEscape(base), nil, &result); err != nil {
		return nil, Status(err), nil
	}
	tries := 0
	for _, coin := range result.Coins {
		if !strings.EqualFold(coin.Symbol, base) || coin.ID == "" {
			continue
		}
		tries++
		if tries > 5 {
			break
		}
		var data struct {
			Platforms map[string]string
			Details   map[string]struct {
				Decimals *int   `json:"decimal_place"`
				Address  string `json:"contract_address"`
			} `json:"detail_platforms"`
		}
		if err = p.call(ctx, "/coins/"+url.PathEscape(coin.ID)+"?market_data=false&tickers=false&community_data=false&developer_data=false", nil, &data); err != nil {
			return nil, Status(err), nil
		}
		for _, platform := range []string{"ethereum", "binance-smart-chain", "solana"} {
			detail := data.Details[platform]
			addr := detail.Address
			if addr == "" {
				addr = data.Platforms[platform]
			}
			if addr == "" {
				continue
			}
			c := Contract{Code: code, Chain: platform, Address: addr, Decimals: 18}
			if platform == "solana" {
				c.Decimals = 9
			}
			if platform == "binance-smart-chain" {
				c.Chain = "bnb"
			}
			if detail.Decimals != nil {
				c.Decimals = *detail.Decimals
			}
			if err = store(ctx, db, &c); err != nil {
				return nil, "", err
			}
			contracts = append(contracts, c)
		}
		if len(contracts) > 0 {
			return contracts, "no_activity", nil
		}
	}
	return nil, "no_contract", nil
}
func Status(err error) string {
	switch err {
	case limited:
		return "provider_limited"
	case unavailable:
		return "history_unavailable"
	default:
		return "provider_error"
	}
}
