package ping

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vertcoin-project/one-click-miner-vnext/logging"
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

// Nodes on one network list the same miners; another network lists others.
func legacy(vme float64) map[string]float64 { return miners(vme, "La", "Lb", "Lc") }
func gonet(vme float64) map[string]float64  { return miners(vme, "Ga", "Gb", "Gc") }

func miners(vme float64, others ...string) map[string]float64 {
	m := map[string]float64{}
	for _, a := range others {
		m[a] = 1
	}
	if vme > 0 {
		m["Vme"] = vme
	}
	return m
}

// node builds a test node. synced nil leaves the field out, as legacy nodes
// do; nil payouts means the payout fetch failed.
func node(host string, synced interface{}, payouts map[string]float64) Nodes {
	info := map[string]interface{}{}
	if synced != nil {
		info["synced"] = synced
	}
	return Nodes{Hostname: host, URL: "http://" + host + "/", info: info, payouts: payouts}
}

func hosts(ns []Nodes) []string {
	h := []string{}
	for _, x := range ns {
		h = append(h, x.Hostname)
	}
	return h
}

func TestCandidatesPrefersPayoutNetwork(t *testing.T) {
	got, _ := candidates([]Nodes{node("a", nil, legacy(2.0)), node("g", true, gonet(0)), node("b", nil, legacy(1.99)), node("d", nil, nil)}, "Vme")
	if !reflect.DeepEqual(hosts(got), []string{"a", "b"}) {
		t.Fatalf("got %v", hosts(got))
	}
}

func TestCandidatesLargerNetworkWins(t *testing.T) {
	got, _ := candidates([]Nodes{node("legacy", nil, legacy(3.0)), node("go1", true, gonet(0.4)), node("go2", true, gonet(0.4))}, "Vme")
	if !reflect.DeepEqual(hosts(got), []string{"legacy"}) {
		t.Fatalf("got %v", hosts(got))
	}
}

// One stale node reporting a bigger payout must not narrow the candidates to
// itself: the rest of its network outvotes it.
func TestCandidatesStaleNodeOutvoted(t *testing.T) {
	got, _ := candidates([]Nodes{node("l1", nil, legacy(1.0)), node("stale", nil, legacy(1.5)), node("l2", nil, legacy(1.0))}, "Vme")
	if !reflect.DeepEqual(hosts(got), []string{"l1", "stale", "l2"}) {
		t.Fatalf("got %v", hosts(got))
	}
}

func TestCandidatesNoPayoutKeepsAll(t *testing.T) {
	got, _ := candidates([]Nodes{node("a", nil, legacy(0)), node("b", nil, nil), node("c", true, gonet(0))}, "Vme")
	if !reflect.DeepEqual(hosts(got), []string{"a", "b", "c"}) {
		t.Fatalf("got %v", hosts(got))
	}
}

func TestCandidatesAllPayoutHoldersUnsynced(t *testing.T) {
	got, dropped := candidates([]Nodes{node("go1", false, gonet(2.0)), node("legacy", nil, legacy(0))}, "Vme")
	if !reflect.DeepEqual(hosts(got), []string{"legacy"}) {
		t.Fatalf("got %v", hosts(got))
	}
	if !reflect.DeepEqual(dropped, []string{"go1"}) {
		t.Fatalf("unsynced payout holders = %v, want [go1]", dropped)
	}
}

func TestCandidatesNoAddress(t *testing.T) {
	got, _ := candidates([]Nodes{node("a", nil, legacy(2.0)), node("b", nil, gonet(0))}, "")
	if !reflect.DeepEqual(hosts(got), []string{"a", "b"}) {
		t.Fatalf("got %v", hosts(got))
	}
}

func TestPickPrefersPayoutNetwork(t *testing.T) {
	nodes := []Nodes{pnode("near-go", 10*time.Millisecond, 1, gonet(0)), pnode("l1", 50*time.Millisecond, 1, legacy(1.0)), pnode("l2", 60*time.Millisecond, 1, legacy(1.0))}
	if got := picked(t, nodes, "Vme", nil); got != "http://l1/" {
		t.Fatalf("picked %s, want the nearest node holding the payout", got)
	}
	if got := picked(t, nodes, "", nil); got != "http://near-go/" {
		t.Fatalf("with no wallet picked %s, want the nearest node", got)
	}
}

// A node's stats and payouts are fetched at the same time, so a slow node
// costs one timeout, not two.
func TestFetchNodeParallel(t *testing.T) {
	const delay = 400 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
		switch r.URL.Path {
		case "/local_stats":
			fmt.Fprint(w, `{"fee": 0}`)
		case "/current_payouts":
			fmt.Fprint(w, `{"Vme": 1.5}`)
		}
	}))
	defer srv.Close()

	start := time.Now()
	info, payouts := fetchNode(srv.URL+"/", "Vme")
	if took := time.Since(start); took >= 2*delay*9/10 {
		t.Errorf("fetchNode took %v; the two requests ran one after the other", took)
	}
	if info == nil || payouts["Vme"] != 1.5 {
		t.Fatalf("got %v, %v", info, payouts)
	}
}

// Payouts from a node whose stats failed are not kept.
func TestFetchNodeStatsFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/current_payouts" {
			fmt.Fprint(w, `{"Vme": 1.5}`)
			return
		}
		fmt.Fprint(w, "---ERROR---")
	}))
	defer srv.Close()
	if info, payouts := fetchNode(srv.URL+"/", "Vme"); info != nil || payouts != nil {
		t.Fatalf("got %v, %v; want nil, nil", info, payouts)
	}
}

// A node that answers local_stats but not current_payouts is logged, so a
// silent "no payout" can be explained.
func TestFetchNodeLogsPayoutFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/local_stats" {
			fmt.Fprint(w, `{"fee": 0}`)
			return
		}
		fmt.Fprint(w, "---ERROR---")
	}))
	defer srv.Close()

	var buf bytes.Buffer
	logging.SetLogFile(&buf)
	logging.SetLogLevel(int(logging.LogLevelWarning))
	defer logging.SetLogLevel(int(logging.LogLevelError))

	if info, payouts := fetchNode(srv.URL+"/", "Vme"); info == nil || payouts != nil {
		t.Fatalf("got %v, %v", info, payouts)
	}
	if !strings.Contains(buf.String(), "current_payouts") {
		t.Fatalf("no warning logged; log: %q", buf.String())
	}
}

// A node that is down already logs its local_stats failure; its payout
// failure adds nothing.
func TestFetchNodeDeadNodeNoPayoutWarning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "---ERROR---") }))
	defer srv.Close()

	var buf bytes.Buffer
	logging.SetLogFile(&buf)
	logging.SetLogLevel(int(logging.LogLevelWarning))
	defer logging.SetLogLevel(int(logging.LogLevelError))

	fetchNode(srv.URL+"/", "Vme")
	if strings.Contains(buf.String(), "current_payouts") {
		t.Fatalf("payout failure logged for a node that is down; log: %q", buf.String())
	}
}
