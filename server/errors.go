package server

import "errors"

var (
	errDelegateMuxKey     = errors.New("delegation requires lowercase mux validator public keys")
	errPreferenceTooEarly = errors.New("preferences more than two epochs ahead")
	errCapsFull           = errors.New("too many pending proposer preferences")
	errBidVersion         = errors.New("bid version is not gloas")
	errBidMissing         = errors.New("response carries no bid")
)
