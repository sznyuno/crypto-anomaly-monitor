package api

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/auth"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/database"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

//go:embed openapi.json
var spec []byte

type Server struct {
	DB     *sql.DB
	Tokens auth.Tokens
}

type failure struct {
	code   int
	detail string
}

func (f failure) Error() string { return f.detail }
func respond(w http.ResponseWriter, data any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		var f failure
		if !errors.As(err, &f) {
			slog.Error("api", "error", err)
			f = failure{500, "Internal server error"}
		}
		w.WriteHeader(f.code)
		data = Details{"detail": f.detail}
	}
	if e := json.NewEncoder(w).Encode(data); e != nil {
		slog.Error("response", "error", e)
	}
}
func read(r *http.Request, target any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(target); err != nil {
		return failure{422, "Invalid request body"}
	}
	return nil
}
func (s Server) Handler() http.Handler {
	mux := http.NewServeMux()
	prefix := strings.TrimRight(config.Env("API_PREFIX", "/api/v1"), "/")
	route := func(method, path string, fn func(*http.Request) (any, error)) {
		mux.HandleFunc(method+" "+prefix+path, func(w http.ResponseWriter, r *http.Request) {
			if path != "/auth/login" && path != "/system/health" {
				scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
				sub, err := s.Tokens.Subject(token)
				if !strings.EqualFold(scheme, "Bearer") || err != nil {
					respond(w, nil, failure{401, "Invalid credentials"})
					return
				}
				var ok bool
				if err = s.DB.QueryRowContext(r.Context(), "select exists(select from users where username=$1 and is_active)", sub).Scan(&ok); err != nil {
					respond(w, nil, err)
					return
				}
				if !ok {
					respond(w, nil, failure{401, "Invalid credentials"})
					return
				}
			}
			data, err := fn(r)
			respond(w, data, err)
		})
	}
	route("GET", "/system/health", func(r *http.Request) (any, error) {
		return Details{"status": "ok", "database": "ok"}, s.DB.PingContext(r.Context())
	})
	route("POST", "/auth/login", s.login)
	route("GET", "/symbols", func(r *http.Request) (any, error) {
		return s.objects(r.Context(), "select * from symbols where is_active order by source,code")
	})
	route("GET", "/system/metrics-summary", s.metrics)
	route("GET", "/market/candles", s.candles)
	route("GET", "/anomalies", s.anomalies)
	route("GET", "/anomalies/{id}", s.anomalies)
	route("GET", "/anomalies/{id}/holder-impacts", s.impacts)
	route("GET", "/anomalies/wallets/{chain}/{address}", s.wallet)
	for _, method := range []string{"GET", "PUT"} {
		route(method, "/settings/detection", s.settings)
		route(method, "/settings/alerts", s.alerts)
	}
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(spec)
	})
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html lang="ru"><head><meta charset="utf-8">
<title>Crypto Anomaly Monitor API</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui.css"></head>
<body><main id="swagger-ui"><a href="/openapi.json">OpenAPI JSON</a></main>
<script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.17.14/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url:"/openapi.json",dom_id:"#swagger-ui",validatorUrl:null,deepLinking:true})</script></body></html>`)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s Server) login(r *http.Request) (any, error) {
	var p struct{ Username, Password string }
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
		if err := r.ParseForm(); err != nil {
			return nil, failure{422, "Invalid request body"}
		}
		p.Username, p.Password = r.PostForm.Get("username"), r.PostForm.Get("password")
	} else if err := read(r, &p); err != nil {
		return nil, err
	}
	var hash string
	err := s.DB.QueryRowContext(r.Context(), "select password_hash from users where is_active and username=$1", p.Username).Scan(&hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	raw, err := s.Tokens.Login(p.Username, hash, p.Password)
	if err != nil {
		return nil, failure{401, "Incorrect username or password"}
	}
	return Details{"access_token": raw, "token_type": "bearer"}, nil
}

func (s Server) settings(r *http.Request) (any, error) {
	ctx := r.Context()
	if r.Method == "PUT" {
		p := detection.Defaults()
		if err := read(r, &p); err != nil {
			return nil, err
		}
		if p.Cooldown < 1 {
			return nil, failure{400, "cooldown_min must be >= 1"}
		}
		if p.Days < 3 {
			return nil, failure{400, "baseline_days must be >= 3"}
		}
		if p.Filters == nil || p.Thresholds == nil || p.Weights == nil {
			return nil, failure{422, "Invalid settings"}
		}
		p.Thresholds["composite"] = detection.Threshold(p.Thresholds["composite"], 3)
		p.Thresholds["score_model_version"] = 3
		_, err := s.DB.ExecContext(ctx, "update detection_settings set thresholds=$1,weights=$2,filters=$3,cooldown_min=$4,baseline_days=$5,updated_at=now() where id=(select min(id) from detection_settings)", p.Thresholds, p.Weights, p.Filters, p.Cooldown, p.Days)
		if err != nil {
			return nil, err
		}
	}
	settings, ts, err := database.Settings(ctx, s.DB)
	return struct {
		detection.Settings
		Updated time.Time `json:"updated_at"`
	}{settings, ts}, err
}

func (s Server) alerts(r *http.Request) (any, error) {
	ctx := r.Context()
	if r.Method == "PUT" {
		p := struct {
			Enabled bool    `json:"telegram_enabled"`
			Chat    string  `json:"telegram_chat_id"`
			Token   *string `json:"telegram_bot_token"`
		}{Enabled: true}
		if err := read(r, &p); err != nil {
			return nil, err
		}
		_, err := s.DB.ExecContext(ctx, "update alert_settings set telegram_enabled=$1,telegram_chat_id=$2,telegram_bot_token=coalesce($3,telegram_bot_token),updated_at=now() where id=(select min(id) from alert_settings)", p.Enabled, p.Chat, p.Token)
		if err != nil {
			return nil, err
		}
	}
	var enabled bool
	var chat, token string
	var ts time.Time
	err := s.DB.QueryRowContext(ctx, "select telegram_enabled,telegram_chat_id,telegram_bot_token,updated_at from alert_settings order by id limit 1").Scan(&enabled, &chat, &token, &ts)
	masked := strings.Repeat("*", len(token))
	if len(token) > 8 {
		masked = token[:4] + masked[4:len(token)-4] + token[len(token)-4:]
	}
	return Details{"telegram_enabled": enabled, "telegram_chat_id": chat, "telegram_bot_token_masked": masked, "updated_at": ts}, err
}

func (s Server) objects(ctx context.Context, query string, args ...any) ([]Details, error) {
	rows, err := s.DB.QueryContext(ctx, "select row_to_json(t) from ("+query+") t", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Details{}
	for rows.Next() {
		var raw []byte
		var v Details
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}

func timeRange(r *http.Request) (time.Time, time.Time, error) {
	parse := func(key string, fallback time.Time) (time.Time, error) {
		raw := r.URL.Query().Get(key)
		if raw == "" {
			return fallback, nil
		}
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
			if t, e := time.Parse(layout, raw); e == nil {
				return t.UTC(), nil
			}
		}
		return time.Time{}, failure{422, "Invalid timestamp"}
	}
	end, err := parse("to", time.Now().UTC())
	if err != nil {
		return end, end, err
	}
	start, err := parse("from", end.Add(-24*time.Hour))
	if start.After(end) {
		err = failure{400, "from must be <= to"}
	}
	return start, end, err
}

func (s Server) candles(r *http.Request) (any, error) {
	q := r.URL.Query()
	if q.Get("symbol") == "" {
		return nil, failure{422, "symbol required"}
	}
	if interval := q.Get("interval"); interval != "" && interval != "1m" {
		return []any{}, nil
	}
	start, end, err := timeRange(r)
	if err != nil {
		return nil, err
	}
	source := q.Get("source")
	if source == "" {
		source = "binance_spot"
	}
	return s.objects(r.Context(), `select c.ts,c.open,c.high,c.low,c.close,c.volume,c.trades,c.quote_volume from candles_1m c join symbols s on s.id=c.symbol_id
 where s.code=$1 and s.source=$2 and ($3::text='' or s.chain=$3) and c.ts between $4 and $5 order by c.ts`, q.Get("symbol"), source, q.Get("chain"), start, end)
}

func param(r *http.Request, key string, fallback, limit int) (int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback, nil
	}
	v, e := strconv.Atoi(raw)
	if e != nil || v < 1 || v > limit {
		return 0, failure{422, "Invalid " + key}
	}
	return v, nil
}

func (s Server) anomalies(r *http.Request) (any, error) {
	q := r.URL.Query()
	stmt := `select a.id,s.code,s.source,s.chain,a.ts,a.anomaly_type,a.score,a.severity,a.details,a.status from anomalies a join symbols s on s.id=a.symbol_id where `
	args := []any{}
	id := r.PathValue("id")
	if id != "" {
		n, e := strconv.Atoi(id)
		if e != nil {
			return nil, failure{422, "Invalid id"}
		}
		stmt += "a.id=$1"
		args = append(args, n)
	} else {
		start, end, err := timeRange(r)
		if err != nil {
			return nil, err
		}
		args = append(args, start, end)
		stmt += "a.ts between $1 and $2"
		for key, column := range map[string]string{"symbol": "s.code", "source": "s.source", "chain": "s.chain", "type": "a.anomaly_type", "severity": "a.severity", "status": "a.status"} {
			if v := q.Get(key); v != "" {
				args = append(args, v)
				stmt += fmt.Sprintf(" and %s=$%d", column, len(args))
			}
		}
		if v := q.Get("min_score"); v != "" {
			minScore, e := strconv.ParseFloat(v, 64)
			if e != nil || minScore < 0 {
				return nil, failure{422, "Invalid min_score"}
			}
			args = append(args, minScore)
			stmt += fmt.Sprintf(" and a.score>=$%d", len(args))
		}
	}
	if id == "" {
		return s.page(r, stmt, args)
	}
	var a Anomaly
	var raw []byte
	err := s.DB.QueryRowContext(r.Context(), stmt, args...).Scan(&a.ID, &a.Symbol, &a.Source, &a.Chain, &a.TS, &a.Type, &a.Score, &a.Severity, &raw, &a.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, failure{404, "Anomaly not found"}
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &a.Details); err != nil {
		return nil, err
	}
	if err = s.completeHolders(r.Context(), []Anomaly{a}); err != nil {
		return nil, err
	}
	a.single()
	return a, nil
}

//go:embed page.sql
var pageSQL string

func (s Server) page(r *http.Request, stmt string, args []any) (any, error) {
	page, err := param(r, "page", 1, 10000000)
	if err != nil {
		return nil, err
	}
	size, err := param(r, "page_size", 50, 10000)
	if err != nil {
		return nil, err
	}
	query := fmt.Sprintf(pageSQL, stmt, len(args)+1, len(args)+2)
	args = append(args, size, (page-1)*size)
	rows, err := s.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	total, last := 0, 0
	items := []Anomaly{}
	var members []Anomaly
	var boundaries []int
	for rows.Next() {
		var tie, owner sql.NullInt64
		var a Anomaly
		var raw []byte
		// The totals row survives a request beyond the last page.
		if err = rows.Scan(&total, &tie, &owner, &a.ID, &a.Symbol, &a.Source, &a.Chain, &a.TS, &a.Type, &a.Score, &a.Severity, &raw, &a.Status); err != nil {
			return nil, err
		}
		if !tie.Valid {
			break
		}
		if err = json.Unmarshal(raw, &a.Details); err != nil {
			return nil, err
		}
		if owner.Valid && int(owner.Int64) != a.ID {
			a.deduplicate(int(owner.Int64))
		}
		if len(members) > 0 && last != int(tie.Int64) {
			boundaries = append(boundaries, len(members))
		}
		last = int(tie.Int64)
		members = append(members, a)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = s.completeHolders(r.Context(), members); err != nil {
		return nil, err
	}
	start := 0
	for _, end := range append(boundaries, len(members)) {
		if start < end {
			items = append(items, episode(members[start:end]))
		}
		start = end
	}
	return Details{"items": items, "total": total, "page": page, "page_size": size}, nil
}

func (s Server) metrics(r *http.Request) (any, error) {
	data, err := s.objects(r.Context(), `with signals as (
 select a.ts,s.code,s.chain,a.status from anomalies a join symbols s on s.id=a.symbol_id
 ), groups as (
 select tag,ts,lag(ts) over(partition by tag,code,chain,status order by ts) prev from (
 select 'recent' tag,* from signals where ts>=now()-interval '24 hours'
 union all select 'active' tag,* from signals where status='active') x),
 latency as (
 select extract(epoch from e.detected_at - a.ts - interval '1 minute') detection,
 case when e.delivery_status='sent' and e.sent_at>=e.detected_at
      and coalesce(e.payload->>'group_id',e.id::text)=e.id::text
      then extract(epoch from e.sent_at - a.ts - interval '1 minute') end telegram
 from alert_events e join anomalies a on a.id=e.anomaly_id join symbols s on s.id=a.symbol_id
 where e.detected_at between now()-interval '24 hours' and now()
 and e.detected_at>=a.ts+interval '1 minute' and s.chain='cex'
 and e.channel='telegram' and e.payload->>'kind'='detected')
 select (select count(*) from symbols where is_active) active_symbols,
 count(*) filter(where tag='recent') anomalies_last_24h,count(*) filter(where tag='active') active_anomalies,
 (select json_build_object('count',count(detection),'avg_seconds',round(avg(detection),3),
   'p95_seconds',round((percentile_cont(0.95) within group(order by detection))::numeric,3)) from latency) detection_latency_24h,
 (select json_build_object('count',count(telegram),'avg_seconds',round(avg(telegram),3),
   'p95_seconds',round((percentile_cont(0.95) within group(order by telegram))::numeric,3)) from latency) telegram_latency_24h,
 (select max(finished_at) from system_runs where status='success' and job_name='detect_anomalies') last_detection_run
 from groups where prev is null or ts-prev>interval '120 seconds'`)
	if err != nil {
		return nil, err
	}
	return data[0], nil
}
