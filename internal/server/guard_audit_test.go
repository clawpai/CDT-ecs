package server

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestPartialSWASAndCDTStateIntegrity(t *testing.T) {
	var opens atomic.Int32
	var phase atomic.Int32
	s, c, done := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "ListInstances":
			fmt.Fprintln(w, `{"TotalCount":2,"Instances":[{"InstanceId":"s1","Status":"Running"}]}`)
		case "ListInstancesTrafficPackages":
			fmt.Fprintln(w, `{"InstanceTrafficPackageUsages":[]}`)
		case "ListCdtInternetTraffic":
			w.WriteHeader(403)
			fmt.Fprintln(w, `{"Code":"Forbidden.RAM"}`)
		case "GetCdtServiceStatus", "GetCdtCbServiceStatus":
			if phase.Load() == 1 || opens.Load() > 0 {
				w.WriteHeader(403)
				fmt.Fprintln(w, `{"Code":"Forbidden.RAM"}`)
			} else {
				fmt.Fprintln(w, `{"Enabled":false}`)
			}
		case "OpenCdtService":
			opens.Add(1)
			fmt.Fprintln(w, `{"OrderId":"123"}`)
		default:
			t.Errorf("unexpected %v", p["Action"])
		}
	})
	defer done()
	g, a := seedV4GroupAndAccount(t, s.Store)
	if e := s.Store.UpsertSWASInstance(app.SWASInstance{GroupKey: g.GroupKey, RegionID: g.RegionID, InstanceID: "s2", AutoStopEnabled: true, ThresholdPercent: 88}); e != nil {
		t.Fatal(e)
	}
	code, out, _ := doV4POST(t, s, c, "sync_swas_instances", map[string]any{"groupKey": g.GroupKey})
	rows, _ := s.Store.ListSWASInstances()
	if code != 200 || len(rows) != 1 || rows[0].InstanceID != "s2" || !rows[0].AutoStopEnabled || rows[0].ThresholdPercent != 88 || len(out["warnings"].([]any)) == 0 {
		t.Fatalf("partial list lost guard: %v", out)
	}
	for _, q := range []string{"&refresh=1", ""} {
		_, body, _ := doV4GET(t, s, c, "/index.php?action=get_cdt_diagnostics"+q)
		item := body["items"].([]any)[0].(map[string]any)
		if item["known"] != true || item["error"] == nil || item["stale"] != true {
			t.Fatalf("partial state lost: %v", item)
		}
	}
	phase.Store(1)
	if status, _, _ := doV4POST(t, s, c, "open_cdt_service", map[string]any{"groupKey": g.GroupKey}); status != 409 || opens.Load() != 0 {
		t.Fatal("unreadable status allowed activation")
	}
	phase.Store(0)
	code, out, _ = doV4POST(t, s, c, "open_cdt_service", map[string]any{"groupKey": g.GroupKey})
	cached, _ := s.Store.GetCDTStatusCache(s.ownerKeyForGroup(g))
	if code != 200 || out["pending"] != true || cached == nil || cached.StatusKnown || !cached.Pending {
		t.Fatalf("unverified activation %v %+v", out, cached)
	}
	if status, _, _ := doV4POST(t, s, c, "open_cdt_service", map[string]any{"groupKey": g.GroupKey}); status != 409 || opens.Load() != 1 {
		t.Fatal("pending activation repeated")
	}
	_ = s.Store.UpdateAccountBwSchedule(a.ID, true, "09:00", "12:00", 5, 80)
	_ = s.Store.SetAccountBwScheduleActive(a.ID, true)
	code, out, _ = doV4POST(t, s, c, "save_account_v4_policy", map[string]any{"accountId": a.ID, "bwScheduleEnabled": false})
	row, _ := s.Store.Account(a.ID, false)
	if code != 200 || row.BwScheduleActive || out["data"].(map[string]any)["bwScheduleActive"] != false {
		t.Fatalf("disable response %v", out)
	}
}
