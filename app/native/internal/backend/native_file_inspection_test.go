package backend

import (
	"context"
	"testing"
)

func TestNativeFileInspectionDoesNotChangeHistoryOrDraft(t *testing.T) {
	k, ref, shas := historyStatisticsFixture(t, 3)
	ctx := context.Background()
	before := k.native.snapshot()
	for _, mode := range []string{"base", "version", "history", "blame"} {
		result, err := k.InspectFile(ctx, ref, "file.txt", shas[1], mode)
		if err != nil {
			t.Fatal(mode, err)
		}
		file := result.FileInspection
		if file == nil || !file.Exists || file.Revision != shas[1] || string(file.Content) != "line 1\n" {
			t.Fatalf("%s: %+v", mode, file)
		}
		if mode == "history" && len(file.History) != 2 {
			t.Fatal("history escaped requested revision")
		}
		if mode == "blame" && (len(file.Blame) != 1 || file.Blame[0].Commit != shas[1]) {
			t.Fatal("wrong blame revision")
		}
		if result.Snapshot.Revision != before.Revision || result.Snapshot.Selected.History[0].SHA != shas[0] {
			t.Fatal("inspection changed the workspace")
		}
	}
}
