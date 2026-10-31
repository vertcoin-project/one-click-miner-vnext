package ping

import (
	"encoding/json"
	"fmt"
	"strings"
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

// reportsUnsynced is true when a node says it is still syncing. Legacy nodes
// don't report this; they load their shares before serving, so they count as
// synced.
func reportsUnsynced(info map[string]interface{}) bool {
	synced, ok := info["synced"].(bool)
	return ok && !synced
}
