package detection

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestDetectionRegression(t *testing.T) {
	var fixture struct {
		Z []struct {
			X, Want float64
			Values  []float64
		}
		Scores []struct {
			Raw, Score float64
			Severity   string
		}
		Confidence []struct {
			Score             float64
			Details, Expected Details
			Types, Sources    []string
		}
	}
	data, err := os.ReadFile("testdata/regression.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Z)+len(fixture.Scores)+len(fixture.Confidence) != 29 {
		t.Fatal("missing reference data")
	}
	for _, c := range fixture.Z {
		if z := RobustZ(c.X, c.Values); math.Abs(z-c.Want) > 1e-10 || math.IsNaN(z) {
			t.Errorf("z %v vs %v", z, c.Want)
		}
	}
	for _, c := range fixture.Scores {
		if v := Score(c.Raw); v != c.Score || Severity(v) != c.Severity {
			t.Errorf("%v vs %+v", v, c)
		}
	}
	for _, c := range fixture.Confidence {
		actual, _ := json.Marshal(Confidence(c.Score, c.Details, c.Types, c.Sources, 4))
		expected, _ := json.Marshal(c.Expected)
		if !bytes.Equal(actual, expected) {
			t.Errorf("%s vs %s", actual, expected)
		}
	}
	if Threshold(7, 1) != 32.219 || Threshold(7, 2) != 7 {
		t.Fatal("threshold migration")
	}
}
