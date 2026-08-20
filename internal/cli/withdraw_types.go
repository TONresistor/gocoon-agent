package cli

import "time"

const (
	withdrawStageResolve      = "resolve"
	withdrawStageFindClientSC = "find_client_sc"
	withdrawStageSpawnRunner  = "spawn_runner"
	withdrawStageCloseChannel = "close_channel"
	withdrawStageWaitRefund   = "wait_refund"
	withdrawStageCocoon       = "withdraw_cocoon"
	withdrawStageAgent        = "withdraw_agent"
	withdrawStageComplete     = "complete"
)

const (
	withdrawEventStatusStarted = "started"
	withdrawEventStatusOK      = "ok"
	withdrawEventStatusWarn    = "warn"
	withdrawEventStatusSkipped = "skipped"
	withdrawEventStatusError   = "error"
)

type withdrawEvent struct {
	Stage   string
	Status  string
	Message string
	At      time.Time
}

type withdrawProgress func(withdrawEvent)
