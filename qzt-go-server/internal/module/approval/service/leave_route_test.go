package service

import (
	"testing"

	m "qzt-go-server/internal/model/approval"
)

func TestSkipRepeatedApprover(t *testing.T) {
	seen := make(map[uint]bool)
	for i, id := range []uint{1, 2, 1} {
		isSkipped, err := skipRepeatedApprover(m.DupRuleFirstOnly, seen, []uint{id}, "审批")
		if err != nil || isSkipped != (i == 2) {
			t.Fatalf("step %d skipped=%v err=%v", i, isSkipped, err)
		}
	}
	for _, ids := range [][]uint{{1}, {1, 2}} {
		if isSkipped, err := skipRepeatedApprover(m.DupRuleEach, seen, ids, "审批"); err != nil || isSkipped {
			t.Fatalf("EACH must preserve %v", ids)
		}
	}
	if _, err := skipRepeatedApprover(m.DupRuleFirstOnly, seen, []uint{1, 2}, "会签"); err == nil {
		t.Fatal("a multi-person step must not be silently skipped")
	}
}
