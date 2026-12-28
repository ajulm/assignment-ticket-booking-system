package ticket

import (
	"context"

	"github.com/looplab/fsm"
)

const (
	StatusAvailable = "available"
	StatusHeld      = "held"
	StatusSold      = "sold"
)

const (
	eventHold    = "hold"    // a buyer reserves the ticket
	eventConfirm = "confirm" // the buyer paid
	eventRelease = "release" // the buyer cancelled or the payment failed
	eventExpire  = "expire"  // the hold ran out
)

// transitions lists every allowed change. Sold is final.
var transitions = fsm.Events{
	{Name: eventHold, Src: []string{StatusAvailable}, Dst: StatusHeld},
	{Name: eventConfirm, Src: []string{StatusHeld}, Dst: StatusSold},
	{Name: eventRelease, Src: []string{StatusHeld}, Dst: StatusAvailable},
	{Name: eventExpire, Src: []string{StatusHeld}, Dst: StatusAvailable},
}

// next returns the status that follows from an event, or an error if the event is
// not allowed in this status.
//
// This only says which changes are legal. It does not prevent races: two buyers
// could both read "available" and both be told "held". Callers must therefore have
// locked the ticket row first (see store.go).
func next(ctx context.Context, status, event string) (string, error) {
	machine := fsm.NewFSM(status, transitions, nil)
	err := machine.Event(ctx, event)
	return machine.Current(), err
}
