package backend

import (
	"github.com/vertcoin-project/one-click-miner-vnext/keyfile"
	"github.com/vertcoin-project/one-click-miner-vnext/logging"
	"github.com/vertcoin-project/one-click-miner-vnext/ping"
)

func (m *Backend) SelectP2PoolNode() {
	logging.Infof("Finding best P2Pool node...")
	// Without a keyfile GetAddress would hash a missing key into a
	// valid-looking address, so only look up payouts for a real wallet.
	address := ""
	if keyfile.KeyFileValid() {
		address = keyfile.GetAddress()
	}
	ping.GetSelectedNode(address)
	logging.Infof("Found best P2Pool node: %v", ping.Selected.P2PoolURL)
	m.p2poolNodeSelected = true
}
