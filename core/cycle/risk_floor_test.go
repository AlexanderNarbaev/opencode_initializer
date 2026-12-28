package cycle

import (
	"testing"

	"opencode-initializer/core/types"
)

func TestInfraCannotLowerSensitiveRisk(t *testing.T) {
	for _, sensitive := range []string{"production", "security", "secrets"} {
		for _, labels := range [][]string{{sensitive, "infra"}, {"infra", sensitive}} {
			d := Authorize(Request{Task: types.Task{Labels: labels, Checks: []string{"check.sh"}}})
			if d.Allowed || !d.ApprovalNeeded || d.Risk < 70 {
				t.Errorf("%v lowered the required approval: %+v", labels, d)
			}
		}
	}
}
