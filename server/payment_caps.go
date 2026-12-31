package server

import (
	"maps"
	"math"
	"sync"

	"github.com/attestantio/go-eth2-client/spec/phase0"
)

const (
	maxPreferenceLookahead = 2 * 32 // two epochs
	maxPaymentCaps         = 1024
)

// Caps belong to proposals, not relay configurations. Keep them across reloads.
type paymentCaps struct {
	mu      sync.Mutex
	entries map[proposal]phase0.Gwei
}

func (c *paymentCaps) remember(p proposal, current phase0.Slot, limit phase0.Gwei) error {
	if p.slot > current+maxPreferenceLookahead {
		return errPreferenceTooEarly
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// The proposer signature doesn't cover the payment, so a replay can carry any
	// cap. Keep the lowest one seen: a replay can then only make ranking more
	// conservative, never raise the cap the proposer asked for.
	if seen, ok := c.entries[p]; ok {
		c.entries[p] = min(seen, limit)
		return nil
	}
	if c.entries == nil {
		c.entries = make(map[proposal]phase0.Gwei)
	}
	maps.DeleteFunc(c.entries, func(k proposal, _ phase0.Gwei) bool { return k.slot < current })
	if len(c.entries) >= maxPaymentCaps {
		return errCapsFull
	}
	c.entries[p] = limit
	return nil
}

func (c *paymentCaps) limit(p proposal) phase0.Gwei {
	c.mu.Lock()
	defer c.mu.Unlock()
	if limit, ok := c.entries[p]; ok {
		return limit
	}
	// Without a cached preference, count the full execution payment.
	return math.MaxUint64
}
