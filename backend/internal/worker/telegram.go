package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

type Telegram struct {
	DB     *sql.DB
	Client *http.Client
	Base   string
}
type update struct {
	ID      int64 `json:"update_id"`
	Message struct {
		Text string
		Chat struct {
			Type string
			ID   int64
		}
		From struct {
			Username string
			First    string `json:"first_name"`
			Last     string `json:"last_name"`
		}
	}
}

func (b Telegram) request(ctx context.Context, token, method string, body Details, result any) (int, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", b.Base+"/bot"+token+"/"+method, bytes.NewReader(data))
	if err != nil {
		return 0, errors.New("invalid Telegram URL")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.Client.Do(req)
	if err != nil {
		return 0, errors.New("Telegram unavailable")
	}
	defer resp.Body.Close()
	var envelope struct {
		OK     bool
		Result json.RawMessage
	}
	if err = json.NewDecoder(resp.Body).Decode(&envelope); err != nil || !envelope.OK || resp.StatusCode != 200 {
		return resp.StatusCode, fmt.Errorf("Telegram HTTP %d", resp.StatusCode)
	}
	if result != nil {
		err = json.Unmarshal(envelope.Result, result)
	}
	return resp.StatusCode, err
}

func (b Telegram) Sync(ctx context.Context) error {
	var token string
	var offset int64
	if err := b.DB.QueryRowContext(ctx, "select telegram_bot_token,updates_offset from alert_settings cross join telegram_sync_state limit 1").Scan(&token, &offset); err != nil {
		return err
	}
	if token == "" {
		return nil
	}
	var items []update
	if _, err := b.request(ctx, token, "getUpdates", Details{"offset": offset, "limit": 100, "allowed_updates": []string{"message"}}, &items); err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	tx, err := b.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, u := range items {
		offset = max(offset, u.ID+1)
		m := u.Message
		if m.Chat.Type != "private" || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.Text)), "/start") {
			continue
		}
		_, err = tx.ExecContext(ctx, `insert into telegram_subscribers(chat_id,username,first_name,last_name,is_active,subscribed_at,last_seen_at) values($1,$2,$3,$4,true,now(),now()) on conflict(chat_id) do update set username=excluded.username,first_name=excluded.first_name,last_name=excluded.last_name,is_active=true,last_seen_at=now()`, fmt.Sprint(m.Chat.ID), m.From.Username, m.From.First, m.From.Last)
		if err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "update telegram_sync_state set updates_offset=greatest(updates_offset,$1),updated_at=now()", offset); err != nil {
		return err
	}
	return tx.Commit()
}

type notice struct {
	ID, Anomaly                                int
	Kind, Code, Source, Type, Severity, Status string
	TS                                         time.Time
	Score                                      float64
	Details                                    Details
}

type noticeBatch []notice

func (batch noticeBatch) text() string {
	n := batch[0]
	label := map[string]string{"detected": "Сигналы по свече", "retracted": "Отмена сигналов после исправления свечи", "holder": "Onchain-подтверждение"}[n.Kind]
	types := map[string]string{
		"price_move": "Изменение цены", "volume_spike": "Всплеск объёма", "volatility_spike": "Рост волатильности",
		"balance_move": "Изменение баланса", "onchain_flow_spike": "Всплеск переводов", "onchain_tx_spike": "Рост числа транзакций",
	}
	text := fmt.Sprintf("%s\n%s · %s\n%s UTC", label, n.Code, n.Source, n.TS.UTC().Format("2006-01-02 15:04"))
	for _, item := range batch {
		name := types[item.Type]
		if name == "" {
			name = item.Type
		}
		text += fmt.Sprintf("\n#%d · %s", item.Anomaly, name)
		if item.Score > n.Score {
			n = item
		}
	}
	if n.Kind == "retracted" {
		return text
	}
	text += fmt.Sprintf("\nОценка %.2f/100 · %s\nУверенность %.2f/100", n.Score, n.Severity, detection.Number(n.Details, "anomaly_confidence_score", 0))
	if n.Kind == "holder" {
		h, _ := n.Details["holder_analysis"].(Details)
		scanner := map[any]string{"ethereum": "https://etherscan.io/tx/", "solana": "https://solscan.io/tx/", "bnb": "https://bscscan.com/tx/", "hyperevm": "https://hypurrscan.io/tx/"}[h["token_chain"]]
		text += fmt.Sprintf("\n%v · %v\nКошелёк %v\n%s%v", h["activity_label"], h["amount"], h["holder_address"], scanner, h["tx_hash"])
	} else {
		text += fmt.Sprintf("\nИзменение %.2f%% · Объём %.4f", 100*detection.Number(n.Details, "return_1m", detection.Number(n.Details, "balance_return_1m", 0)), detection.Number(n.Details, "volume_1m", detection.Number(n.Details, "native_flow_1m", 0)))
	}
	return text
}

// All types for one candle become visible together when Process commits.
// Select only one exchange, pair, minute and event kind. A holder confirmation
// has its own transaction details and remains a separate message.
func (b Telegram) nextBatch(ctx context.Context) (noticeBatch, error) {
	rows, err := b.DB.QueryContext(ctx, `with head as (
 select e.id,a.symbol_id,a.ts,e.payload->>'kind' kind
 from alert_events e join anomalies a on a.id=e.anomaly_id
 where e.channel='telegram' and e.delivery_status='pending' and e.payload->>'kind' is not null
 order by e.id limit 1)
 select e.id,a.id,h.kind,s.code,s.source,a.anomaly_type,a.severity,a.status,a.ts,a.score,a.details
 from head h join anomalies a on a.symbol_id=h.symbol_id and a.ts=h.ts
 join symbols s on s.id=a.symbol_id join alert_events e on e.anomaly_id=a.id
 where e.channel='telegram' and e.delivery_status='pending' and e.payload->>'kind'=h.kind
 and (h.kind in ('detected','retracted') or e.id=h.id)
 order by e.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batch noticeBatch
	for rows.Next() {
		var n notice
		var raw []byte
		if err = rows.Scan(&n.ID, &n.Anomaly, &n.Kind, &n.Code, &n.Source, &n.Type, &n.Severity, &n.Status, &n.TS, &n.Score, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &n.Details); err != nil {
			return nil, err
		}
		batch = append(batch, n)
	}
	return batch, rows.Err()
}

func (b Telegram) finishBatch(ctx context.Context, batch noticeBatch, state string, sent, failed int) error {
	ids := make([]int, len(batch))
	for i, n := range batch {
		ids[i] = n.ID
	}
	// Use a single acknowledgement timestamp for every member of this send.
	_, err := b.DB.ExecContext(ctx, `update alert_events set delivery_status=$2,
 payload=(payload::jsonb || $3::jsonb)::json, sent_at=statement_timestamp() at time zone 'UTC'
 where id=any($1::int[]) and delivery_status='pending'`, ids, state,
		Details{"group_id": ids[0], "sent_count": sent, "failed_count": failed})
	return err
}

func (b Telegram) Deliver(ctx context.Context) error {
	var token, chat string
	var enabled bool
	if err := b.DB.QueryRowContext(ctx, "select telegram_enabled,telegram_bot_token,telegram_chat_id from alert_settings order by id limit 1").Scan(&enabled, &token, &chat); err != nil {
		return err
	}
	if !enabled || token == "" {
		_, err := b.DB.ExecContext(ctx, "update alert_events set delivery_status='skipped' where delivery_status='pending' and channel='telegram'")
		return err
	}
	rows, err := b.DB.QueryContext(ctx, `select chat_id from telegram_subscribers where is_active union select $1::text where $1::text<>''`, chat)
	if err != nil {
		return err
	}
	defer rows.Close()
	var dest []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		dest = append(dest, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for range 50 {
		pending, err := b.nextBatch(ctx)
		if err != nil || len(pending) == 0 {
			return err
		}
		var batch, skipped noticeBatch
		seen := map[int]bool{}
		for _, n := range pending {
			if seen[n.Anomaly] || (n.Kind == "retracted") != (n.Status == "retracted") {
				skipped = append(skipped, n)
				continue
			}
			seen[n.Anomaly] = true
			batch = append(batch, n)
		}
		if len(skipped) > 0 {
			if err = b.finishBatch(ctx, skipped, "skipped", 0, 0); err != nil {
				return err
			}
		}
		if len(batch) == 0 {
			continue
		}
		message := batch.text()
		sent, failed := 0, 0
		for _, id := range dest {
			var e error
			for attempt := 1; attempt <= 3; attempt++ {
				var status int
				status, e = b.request(ctx, token, "sendMessage", Details{"chat_id": id, "text": message, "disable_web_page_preview": true}, nil)
				if e == nil {
					break
				}
				if status == 403 {
					if _, err = b.DB.ExecContext(ctx, "update telegram_subscribers set is_active=false where chat_id=$1", id); err != nil {
						return err
					}
					break
				}
				if attempt < 3 {
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(time.Second * time.Duration(attempt)):
					}
				}
			}
			if e == nil {
				sent++
			} else {
				failed++
			}
		}
		state := "skipped"
		switch {
		case sent > 0 && failed > 0:
			state = "partial"
		case sent > 0:
			state = "sent"
		case failed > 0:
			state = "failed"
		}
		if err = b.finishBatch(ctx, batch, state, sent, failed); err != nil {
			return err
		}
	}
	return nil
}
