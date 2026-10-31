package ping

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetNodePayouts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/current_payouts" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"VbW1KBnLmhPXuRNeHGLVKsdYEE5MWqPjEi": 5.37512092, "Vother": 0.00031406}`)
	}))
	defer srv.Close()

	got, err := GetNodePayouts(srv.URL + "/")
	if err != nil || got["VbW1KBnLmhPXuRNeHGLVKsdYEE5MWqPjEi"] != 5.37512092 || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Legacy nodes answer bad requests with ---ERROR---, unknown things with
// null. None of these is a payout list.
func TestGetNodePayoutsBadBodies(t *testing.T) {
	for _, body := range []string{"---ERROR---", "null", "<html></html>", `["a"]`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		got, err := GetNodePayouts(srv.URL + "/")
		srv.Close()
		if err == nil || got != nil {
			t.Errorf("body %q: got %v, %v; want nil, error", body, got, err)
		}
	}
}

func TestPayoutForCase(t *testing.T) {
	p := map[string]float64{"vtc1qexample": 2, "VbW1KB": 1}
	if payoutFor(p, "VTC1QEXAMPLE") != 2 {
		t.Error("bech32 should match case-insensitively")
	}
	if payoutFor(p, "vbw1kb") != 0 {
		t.Error("base58 must match exactly")
	}
	if payoutFor(p, "") != 0 || payoutFor(nil, "VbW1KB") != 0 {
		t.Error("empty address or nil map should be 0")
	}
}

func TestReportsUnsynced(t *testing.T) {
	if !reportsUnsynced(map[string]interface{}{"synced": false}) {
		t.Error("synced:false should be unsynced")
	}
	if reportsUnsynced(map[string]interface{}{"synced": true}) ||
		reportsUnsynced(map[string]interface{}{}) ||
		reportsUnsynced(map[string]interface{}{"synced": "no"}) {
		t.Error("only bool false is unsynced")
	}
}
