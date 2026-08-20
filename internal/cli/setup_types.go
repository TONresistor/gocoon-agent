package cli

import "errors"

var errUnsafeWipe = errors.New("unsafe wipe")

type cocoonBalanceResult struct {
	BalanceTON  string
	BalanceNano uint64
}

type wipeResult struct {
	RecoveryDir string
}
