package failover

import (
	"encoding/csv"
	"io"
	"strconv"
)

// WriteBudgetCSV writes a header and one budget result row to w.
func WriteBudgetCSV(w io.Writer, result BudgetResult) error {
	out := csv.NewWriter(w)
	header := []string{
		"probe_detection_seconds", "remaining_ttl_seconds", "cache_propagation_seconds",
		"user_visible_recovery_seconds", "target_seconds", "verdict",
	}
	number := func(n float64) string { return strconv.FormatFloat(n, 'g', -1, 64) }
	row := []string{
		number(result.ProbeDetectionSeconds), number(result.RemainingTTLSeconds),
		number(result.CachePropagationSeconds), number(result.UserVisibleRecoverySeconds),
		number(result.TargetSeconds), result.Verdict,
	}
	if err := out.Write(header); err != nil {
		return err
	}
	if err := out.Write(row); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}
