package server

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"

	builderApiGloas "github.com/attestantio/go-builder-client/api/gloas"
	"github.com/attestantio/go-eth2-client/spec/gloas"
	"github.com/attestantio/go-eth2-client/spec/phase0"
	"github.com/flashbots/mev-boost/config"
	"github.com/flashbots/mev-boost/server/types"
	gloasAPI "github.com/flashbots/mev-boost/server/types/gloas"
	"github.com/sirupsen/logrus"
)

type proposal struct {
	proposer phase0.BLSPubKey
	slot     phase0.Slot
}

type gloasRoute struct {
	proposal   proposal
	relays     []types.RelayConfig
	lateMs     uint64
	delegation *gloasAPI.Delegation
}

func validateDelegateRelays(key *gloasAPI.DelegateKey, relays []types.RelayConfig, mux config.MuxMap) error {
	if key == nil {
		return nil
	}
	validate := func(set []types.RelayConfig) error {
		for _, relay := range set {
			if err := key.ValidateRelay(relay.RelayEntry.AuthData); err != nil {
				return fmt.Errorf("%s: %w", relay.RelayEntry.String(), err)
			}
		}
		return nil
	}
	if err := validate(relays); err != nil {
		return err
	}
	seen := make(map[*config.RuntimeMuxConfig]bool)
	for proposer, entry := range mux {
		if proposer != strings.ToLower(proposer) {
			return errDelegateMuxKey
		}
		if !seen[entry] {
			if err := validate(entry.RelayConfigs); err != nil {
				return err
			}
			seen[entry] = true
		}
	}
	return nil
}

// Sign once per relay, even when timing games send the same body repeatedly.
func (r gloasRoute) forward(log *logrus.Entry, contentType string, prefs *builderApiGloas.BuilderPreferences, send func(types.RelayConfig, []byte) *relayResponse) []*relayResponse {
	results := make([]*relayResponse, len(r.relays))
	var wg sync.WaitGroup
	for i, relay := range r.relays {
		wg.Go(func() {
			body, err := r.delegatedBody(relay.RelayEntry.AuthData, contentType, prefs)
			if err != nil {
				log.WithError(err).WithField("relay", relay.RelayEntry.String()).Warn("cannot encode delegated request")
				return
			}
			results[i] = send(relay, body)
		})
	}
	wg.Wait()
	return results
}

func (r gloasRoute) delegatedBody(prefix, contentType string, prefs *builderApiGloas.BuilderPreferences) ([]byte, error) {
	auth, err := r.delegation.Sign(prefix)
	if err != nil {
		return nil, err
	}
	var payload interface{ MarshalSSZ() ([]byte, error) } = auth
	if prefs != nil {
		payload = &builderApiGloas.BuilderPreferencesRequest{Auth: auth, Preferences: prefs}
	}
	if contentType == MediaTypeOctetStream {
		return payload.MarshalSSZ()
	}
	return json.Marshal(payload)
}

// validateBid returns the bid in resp if it can be used for this proposal. It only
// reads the response; bestBid records the bids that take part in the auction.
func (r gloasRoute) validateBid(log *logrus.Entry, relay types.RelayEntry, resp *relayResponse, parentHash, parentRoot string) *gloas.ExecutionPayloadBid {
	if resp == nil || resp.status == http.StatusNoContent {
		return nil
	}
	rlog := log.WithFields(logrus.Fields{"relay": relay.String(), "statusCode": resp.status})
	if resp.status != http.StatusOK {
		// typically a relay that does not accept this delegate key
		rlog.Warn("relay rejected delegated bid request")
		return nil
	}
	if resp.consensusVersion != "" && resp.consensusVersion != EthConsensusVersionGloas {
		rlog.WithField("consensusVersion", resp.consensusVersion).Warn("ignoring bid with unexpected consensus version")
		return nil
	}

	bid, err := decodeGloasBid(resp)
	if err != nil {
		rlog.WithError(err).Warn("could not decode bid from relay")
		return nil
	}
	if bid.Slot != r.proposal.slot ||
		!strings.EqualFold(bid.ParentBlockHash.String(), parentHash) ||
		!strings.EqualFold(bid.ParentBlockRoot.String(), parentRoot) {
		rlog.Warn("ignoring bid for a different slot or parent")
		return nil
	}
	return bid
}

// Return the winning response intact. The beacon node checks consensus validity.
func (r gloasRoute) bestBid(log *logrus.Entry, responses []*relayResponse, hash, root string, limit phase0.Gwei) *relayResponse {
	var best *relayResponse
	var highest phase0.Gwei
	var winner types.RelayEntry
	var blockHash string
	for i, resp := range responses {
		bid := r.validateBid(log, r.relays[i].RelayEntry, resp, hash, root)
		if bid == nil {
			continue
		}
		recordBid(log, r.relays[i].RelayEntry, bid)
		value := bid.Value + min(bid.ExecutionPayment, limit, math.MaxUint64-bid.Value)
		if best == nil || value > highest {
			best, highest = resp, value
			winner = r.relays[i].RelayEntry
			blockHash = bid.BlockHash.String()
		}
	}
	if best != nil {
		log.WithFields(logrus.Fields{
			"relay":            winner.GetURI(""),
			"blockHash":        blockHash,
			"rankingValueGwei": highest,
		}).Info("best delegated bid")
	}
	return best
}
