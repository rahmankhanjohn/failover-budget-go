package failover

import (
	"bytes"
	"encoding/csv"
	"errors"
	"reflect"
	"testing"
)

type failingCSVWriter struct{}

func (failingCSVWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestWriteBudgetCSV(t *testing.T) {
	var buf bytes.Buffer
	result := ComputeBudget(2.5, 3, 30, 1.25)
	result.TargetSeconds = 40
	result.Verdict = Verdict(result.UserVisibleRecoverySeconds, result.TargetSeconds)
	if err := WriteBudgetCSV(&buf, result); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"probe_detection_seconds", "remaining_ttl_seconds", "cache_propagation_seconds", "user_visible_recovery_seconds", "target_seconds", "verdict"},
		{"7.5", "30", "1.25", "38.75", "40", "WITHIN_TARGET"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %v, want %v", rows, want)
	}
}

func TestWriteBudgetCSVError(t *testing.T) {
	if err := WriteBudgetCSV(failingCSVWriter{}, BudgetResult{}); err == nil {
		t.Fatal("expected write error")
	}
}
