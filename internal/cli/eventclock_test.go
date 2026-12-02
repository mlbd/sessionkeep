package cli

import (
	"testing"
	"time"
)

// Hook events are kept in the order of their time, so two hooks run one after another must
// never get the same time. This checks the event clock moves forward and agrees with time.Now.
// It does not reliably fail with Windows' time.Now, whose steps depend on the machine's timer
// state at the moment; the evidence for the fix is TestAFileAndACommitLeadBackToTheirConversations
// run 50 times with -race: 7 failures with time.Now, none with the precise clock (D146).
func TestHookEventTimesAlwaysMoveForward(t *testing.T) {
	prev := eventNow()
	for i := 0; i < 500; i++ {
		start := time.Now()
		for time.Since(start) < 20*time.Microsecond {
		}
		now := eventNow()
		if !now.After(prev) {
			t.Fatalf("reading %d: %v is not after %v", i, now, prev)
		}
		if d := now.Sub(time.Now()); d > time.Second || d < -time.Second {
			t.Fatalf("the event clock is %v away from time.Now", d)
		}
		prev = now
	}
}
