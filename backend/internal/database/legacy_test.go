package database_test

import (
	"testing"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/database"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/testdb"
)

func TestUpgradeOnce(t *testing.T) {
	db := testdb.New(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `with s as (insert into symbols(code,base_asset,quote_asset,source,chain,is_active,created_at)
 values('EXUSDT','EX','USDT','mexc_spot','cex',true,now()) returning id)
 insert into anomalies(symbol_id,ts,anomaly_type,score,severity,details,status)
 select id,now(),'price_move',7,'high','{}','active' from s`)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = database.Seed(ctx, db); err != nil {
			t.Fatal(err)
		}
		var score float64
		var version, legacy int
		if err = db.QueryRow("select score,details->>'score_model_version',details->>'legacy_final_score' from anomalies").Scan(&score, &version, &legacy); err != nil || score != detection.Score(7) || version != 3 || legacy != 7 {
			t.Fatal(score, version, legacy, err)
		}
	}
}
