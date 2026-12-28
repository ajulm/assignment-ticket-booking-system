package ticket

import (
	"context"
	"testing"
)

func TestFSMAllowsOnlyListedTransitions(t *testing.T) {
	allowed := map[[2]string]string{
		{StatusAvailable, eventHold}: StatusHeld,
		{StatusHeld, eventConfirm}:   StatusSold,
		{StatusHeld, eventRelease}:   StatusAvailable,
		{StatusHeld, eventExpire}:    StatusAvailable,
	}

	for _, status := range []string{StatusAvailable, StatusHeld, StatusSold} {
		for _, event := range []string{eventHold, eventConfirm, eventRelease, eventExpire} {
			got, err := next(context.Background(), status, event)
			want, ok := allowed[[2]string{status, event}]
			if ok && (err != nil || got != want) {
				t.Errorf("%s + %s = %s, %v; want %s", status, event, got, err, want)
			}
			if !ok && err == nil {
				t.Errorf("%s + %s = %s; want an error", status, event, got)
			}
		}
	}
}
