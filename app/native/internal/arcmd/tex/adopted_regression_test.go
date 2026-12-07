package tex

import (
	"strings"
	"testing"
)

// A bounded fixture checks rejection without risking a process stack overflow.
func TestAdoptedRegressionTagDepth(t *testing.T) {
	src := `x \tag{` + strings.Repeat("{", 80) + "a" + strings.Repeat("}", 81)
	if _, err := Layout(src, 20, fixed); err == nil {
		t.Fatal("80-level nested tag is accepted without the upstream depth guard")
	}
}
