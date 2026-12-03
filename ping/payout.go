package ping

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/vertcoin-project/one-click-miner-vnext/logging"
)

// GetNodePayouts returns what each address would be paid by the node's
// network if a block were found now, in VTC. Every node on a P2Pool network
// computes the same list from the same sharechain.
func GetNodePayouts(NodeURL string) (map[string]float64, error) {
	r, err := nodeClient.Get(fmt.Sprintf("%scurrent_payouts", NodeURL))
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var payouts map[string]float64
	if err := json.NewDecoder(r.Body).Decode(&payouts); err != nil {
		return nil, err
	}
	if payouts == nil {
		return nil, fmt.Errorf("%scurrent_payouts returned no payout list", NodeURL)
	}
	return payouts, nil
}

// fetchNode returns a node's local_stats, and its current_payouts when
// address is set. Both are nil if the node didn't answer local_stats. The two
// requests run at the same time, so a slow node costs one timeout, not two.
func fetchNode(NodeURL string, address string) (map[string]interface{}, map[string]float64) {
	var payouts map[string]float64
	var payoutErr error
	done := make(chan struct{})
	if address != "" {
		go func() {
			defer close(done)
			payouts, payoutErr = GetNodePayouts(NodeURL)
		}()
	} else {
		close(done)
	}
	info, err := GetNodeInformation(NodeURL)
	<-done
	if err != nil {
		return nil, nil
	}
	if payoutErr != nil {
		logging.Warnf("Unable to fetch %scurrent_payouts: %v\n", NodeURL, payoutErr)
	}
	return info, payouts
}

// payoutFor returns the payout listed for address, or 0. Bech32 addresses
// are case-insensitive; Base58 addresses are not.
func payoutFor(payouts map[string]float64, address string) float64 {
	if address == "" {
		return 0
	}
	if vtc, ok := payouts[address]; ok {
		return vtc
	}
	if strings.HasPrefix(strings.ToLower(address), "vtc1") {
		for a, vtc := range payouts {
			if strings.EqualFold(a, address) {
				return vtc
			}
		}
	}
	return 0
}

// candidates drops nodes that say they are still syncing, then keeps only the
// network that owes address the largest payout, so OCM stays where the user's
// payout is. Nodes are grouped into networks by the miners their payout lists
// share, and each network's payout is the median of its nodes, so one stale
// node can't outvote the rest. With no payout anywhere, every synced node
// stays. It also returns the unsynced nodes it dropped that listed a payout.
func candidates(nodes []Nodes, address string) ([]Nodes, []string) {
	synced := make([]Nodes, 0, len(nodes))
	var unsyncedHolders []string
	for _, n := range nodes {
		if reportsUnsynced(n.info) {
			if payoutFor(n.payouts, address) > 0 {
				unsyncedHolders = append(unsyncedHolders, n.Hostname)
			}
			continue
		}
		synced = append(synced, n)
	}

	group := payoutNetworks(synced)
	best, bestPayout := -1, 0.0
	for g, members := range groupMembers(group) {
		amounts := make([]float64, 0, len(members))
		for _, i := range members {
			amounts = append(amounts, payoutFor(synced[i].payouts, address))
		}
		if p := median(amounts); p > bestPayout {
			best, bestPayout = g, p
		}
	}
	if best < 0 {
		return synced, unsyncedHolders
	}
	keep := make([]Nodes, 0, len(synced))
	for i, n := range synced {
		if group[i] == best {
			keep = append(keep, n)
		}
	}
	return keep, unsyncedHolders
}

// payoutNetworks labels each node with a network: nodes whose payout lists
// share at least half their addresses are on the same one. Nodes without a
// payout list get -1.
func payoutNetworks(nodes []Nodes) []int {
	group := make([]int, len(nodes))
	for i := range group {
		group[i] = -1
	}
	next := 0
	for i := range nodes {
		if nodes[i].payouts == nil || group[i] >= 0 {
			continue
		}
		group[i] = next
		// Spread the label to every node linked to this one, directly or through others.
		for queue := []int{i}; len(queue) > 0; queue = queue[1:] {
			for j := range nodes {
				if group[j] < 0 && nodes[j].payouts != nil && sameMiners(nodes[queue[0]].payouts, nodes[j].payouts) {
					group[j] = next
					queue = append(queue, j)
				}
			}
		}
		next++
	}
	return group
}

func groupMembers(group []int) map[int][]int {
	members := map[int][]int{}
	for i, g := range group {
		if g >= 0 {
			members[g] = append(members[g], i)
		}
	}
	return members
}

// sameMiners is true when two payout lists share at least half their
// addresses (Jaccard index of 0.5 or more).
func sameMiners(a, b map[string]float64) bool {
	shared := 0
	for addr := range a {
		if _, ok := b[addr]; ok {
			shared++
		}
	}
	union := len(a) + len(b) - shared
	return union > 0 && shared*2 >= union
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

// reportsUnsynced is true when a node says it is still syncing. Legacy nodes
// don't report this; they load their shares before serving, so they count as
// synced.
func reportsUnsynced(info map[string]interface{}) bool {
	synced, ok := info["synced"].(bool)
	return ok && !synced
}
