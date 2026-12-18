package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/auth"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/testdb"
)

func TestHTTPPostgres(t *testing.T) {
	ctx := t.Context()
	db := testdb.New(t)
	var err error
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	hash, _ := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	var id int
	err = db.QueryRowContext(ctx, `with u as (insert into users(username,password_hash,is_active,created_at)
 values($1,$2,true,now())),
 s as (insert into symbols(code,base_asset,quote_asset,source,chain,is_active,created_at) values($1,'BTC','USDT','test','cex',true,now()) returning id),
 a as (insert into anomalies(symbol_id,ts,anomaly_type,score,severity,details,status) select id,now()-interval '2 minutes','price_move',77,'high','{"return_1m":0.2}','active' from s returning id),
 c as (insert into token_contracts(symbol_code,base_asset,chain,contract_address,decimals,is_active,created_at) values($1,'BTC','ethereum',$1,18,true,now()) returning id),
 x as (insert into token_transfers(token_contract_id,tx_hash,ts,holder_address,counterparty_address,direction,amount,raw) select c.id,'tx',now(),$1,'other','buy',50,'{}' from c)
 insert into anomaly_holder_impacts(anomaly_id,token_contract_id,holder_address,holder_rank,holder_balance,direction,amount,tx_hash,tx_ts,time_delta_seconds,confidence,score,explanation,raw,created_at)
 select a.id,c.id,$1,1,100,'buy',50,'tx',now(),0,0.9,5,'test','{}',now() from a,c returning anomaly_id`, name, string(hash)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	handler := Server{db, auth.Tokens{Key: []byte("test-secret"), Lifetime: time.Minute}}.Handler()
	token := ""
	call := func(method, path, body string, status int) Details {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		var data any
		if e := json.Unmarshal(w.Body.Bytes(), &data); e != nil {
			t.Fatal(e)
		}
		m, _ := data.(Details)
		return m
	}
	call("GET", "/system/health", "", 200)
	call("GET", "/symbols", "", 401)
	login := call("POST", "/auth/login", fmt.Sprintf(`{"username":"%s","password":"password"}`, name), 200)
	token = login["access_token"].(string)
	{
		read := func() (Details, Details) {
			m := call("GET", "/system/metrics-summary", "", 200)
			return m["detection_latency_24h"].(Details), m["telegram_latency_24h"].(Details)
		}
		d, tg := read()
		if d["count"] != float64(0) || d["avg_seconds"] != nil || tg["p95_seconds"] != nil {
			t.Fatal(d, tg)
		}
		_, err := db.ExecContext(ctx, `insert into alert_events(anomaly_id,channel,delivery_status,payload,detected_at,sent_at)
 select a.id,'telegram',v.status,json_build_object('kind',v.kind),
 a.ts+interval '1 minute'+v.delay*interval '1 second',a.ts+interval '1 minute 9.5 seconds'
 from anomalies a cross join (values ('detected','sent',3), ('detected','pending',5),
 ('detected','failed',7), ('detected','skipped',1), ('detected','partial',4),
 ('holder','sent',1), ('retracted','sent',2), ('detected','sent',null)) v(kind,status,delay)
 where a.id=$1`, id)
		if err != nil {
			t.Fatal(err)
		}
		d, tg = read()
		if d["count"] != float64(5) || d["avg_seconds"] != 4.0 || d["p95_seconds"] != 6.6 ||
			tg["count"] != float64(1) || tg["avg_seconds"] != 9.5 || tg["p95_seconds"] != 9.5 {
			t.Fatal(d, tg)
		}
		// A second detector type shares that Telegram message and its timestamp.
		_, err = db.ExecContext(ctx, `insert into alert_events(anomaly_id,channel,delivery_status,payload,detected_at,sent_at)
 select anomaly_id,channel,delivery_status,json_build_object('kind','detected','group_id',id),detected_at,sent_at
 from alert_events where anomaly_id=$1 and delivery_status='sent' and payload->>'kind'='detected' and detected_at is not null`, id)
		if err != nil {
			t.Fatal(err)
		}
		d, tg = read()
		if d["count"] != float64(6) || tg["count"] != float64(1) {
			t.Fatal(d, tg)
		}
	}
	for _, path := range []string{"/symbols", "/market/candles?symbol=BTCUSDT", "/system/metrics-summary", "/anomalies?symbol=" + name, fmt.Sprintf("/anomalies/%d", id), fmt.Sprintf("/anomalies/%d/holder-impacts", id)} {
		call("GET", path, "", 200)
	}
	wallet := call("GET", "/anomalies/wallets/ethereum/"+name, "", 200)
	if wallet["total"] != float64(1) || len(wallet["links"].([]any)) != 1 {
		t.Fatal(wallet)
	}
	link := wallet["links"].([]any)[0].(Details)
	if link["address_type_label"] != "unknown" || link["address_label"] != nil {
		t.Fatal(link)
	}
	// Older rows only identify the transfer. Activity and confidence
	// must be reconstructed before calculating both single and episode scores.
	_, err = db.ExecContext(ctx, `update anomalies set details=json_build_object(
	 'return_1m',0.2,'holder_analysis',json_build_object('status','found',
	 'tx_hash','tx','holder_address',$2::text,'impact_score',5)) where id=$1`, id, name)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `update anomaly_holder_impacts set raw='{"topics":["transfer","0x0000000000000000000000000000000000000000000000000000000000000000","0x00"]}' where anomaly_id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	single := call("GET", fmt.Sprintf("/anomalies/%d", id), "", 200)
	history := call("GET", "/anomalies?symbol="+name, "", 200)
	one := history["items"].([]any)[0].(Details)
	for _, item := range []Details{single, one} {
		d := item["details"].(Details)
		h := d["holder_analysis"].(Details)
		if h["confidence_score"] == nil || h["activity_type"] != "mint" || h["impact_score"] != float64(5) || h["counterparty_short"] != "0x000000...000000" {
			t.Fatalf("incomplete legacy analysis: %+v", h)
		}
		if d["anomaly_confidence_score"] != single["details"].(Details)["anomaly_confidence_score"] {
			t.Error("confidence differs")
		}
	}
	var persisted bool
	if err = db.QueryRowContext(ctx, "select details->'holder_analysis'->>'confidence_score' is not null from anomalies where id=$1", id).Scan(&persisted); err != nil || persisted {
		t.Fatal("read changed history", err)
	}
	_, err = db.ExecContext(ctx, `insert into anomalies(symbol_id,ts,anomaly_type,score,severity,details,status)
	 select symbol_id,ts-make_interval(secs=>gap),'volume_spike',42,'medium','{}','active'
	 from anomalies cross join unnest(array[120,240,361]) gap where id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range []int{3, 1, 0} {
		got := call("GET", fmt.Sprintf("/anomalies?symbol=%s&page_size=1&page=%d", name, page+1), "", 200)
		items := got["items"].([]any)
		if got["total"] != float64(2) || len(items) != min(want, 1) || want > 0 && items[0].(Details)["grouped_count"] != float64(want) {
			t.Fatal(got)
		}
	}
	for _, path := range []string{"/settings/detection", "/settings/alerts"} {
		data := call("GET", path, "", 200)
		b, _ := json.Marshal(data)
		call("PUT", path, string(b), 200)
	}
	call("GET", "/anomalies/999999999", "", 404)
	call("GET", "/anomalies?from=2026-02-02&to=2026-01-01", "", 400)
	call("PUT", "/settings/detection", `{"cooldown_min":0}`, 400)
}
