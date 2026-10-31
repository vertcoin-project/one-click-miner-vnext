package ping

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func readList(t *testing.T, path string) []Nodes {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var list []Nodes
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	for _, n := range list {
		if n.Hostname == "" || n.Stratum == "" || n.URL == "" {
			t.Errorf("%s: incomplete entry %+v", path, n)
		}
	}
	return list
}

// Releases before the payout check read p2pool_nodes.json, which stays
// legacy-only. This release reads p2pool_nodes_v2.json, which may also list
// p2pool-go nodes, so it must keep every legacy node too.
func TestNodeListsParse(t *testing.T) {
	v1 := readList(t, "../p2pool_nodes.json")
	v2 := readList(t, "../p2pool_nodes_v2.json")
	inV2 := map[string]bool{}
	for _, n := range v2 {
		inV2[n.URL] = true
	}
	for _, n := range v1 {
		if !inV2[n.URL] {
			t.Errorf("%s is in p2pool_nodes.json but not p2pool_nodes_v2.json", n.URL)
		}
	}
	if !strings.HasSuffix(NodeListURL, "/p2pool_nodes_v2.json") {
		t.Errorf("NodeListURL = %s, want the v2 list", NodeListURL)
	}
}
