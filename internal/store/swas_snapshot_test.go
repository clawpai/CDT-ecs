package store

import (
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestSWASSnapshotArchiveRollbackAndReappearance(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	row := app.SWASInstance{GroupKey: "g", RegionID: "cn-hongkong", InstanceID: "s-1", AutoStopEnabled: true, ThresholdPercent: 86}
	if err = st.UpsertSWASInstance(row); err != nil {
		t.Fatal(err)
	}
	snap := func(rows ...app.SWASInstance) error { return st.SaveSWASSnapshot("g", "cn-hongkong", rows) }
	invalid := row
	invalid.GroupKey = "another"
	if err = snap(invalid); err == nil {
		t.Fatal("foreign row accepted")
	}
	initial, _ := st.ListSWASInstances()
	if len(initial) != 1 {
		t.Fatal("failed snapshot committed")
	}
	if err = snap(); err != nil {
		t.Fatal(err)
	}
	missing, _ := st.MonitoredSWASInstances()
	if len(missing) != 1 || !missing[0].AutoStopEnabled {
		t.Fatal("first miss lost configured guard")
	}
	if err = snap(); err != nil {
		t.Fatal(err)
	}
	archived, _ := st.MonitoredSWASInstances()
	if len(archived) != 0 {
		t.Fatal("archived account still monitored")
	}
	row.AutoStopEnabled = false
	row.ThresholdPercent = 95
	if err = snap(row); err != nil {
		t.Fatal(err)
	}
	restored, _ := st.ListSWASInstances()
	if len(restored) != 1 || restored[0].ID != initial[0].ID || !restored[0].AutoStopEnabled || restored[0].ThresholdPercent != 86 {
		t.Fatalf("policy lost: %+v", restored)
	}
}
