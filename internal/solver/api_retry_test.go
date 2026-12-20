package solver

import (
	"context"
	"errors"
	"testing"
	"time"
)

type retryFixtureError struct {
	temporary bool
	delay     time.Duration
}

func (retryFixtureError) Error() string                  { return "fixture API failure" }
func (e retryFixtureError) Retryable() bool              { return e.temporary }
func (e retryFixtureError) RetryDelay(int) time.Duration { return e.delay }

func TestAPIRetryDoesNotRepeatPermanentFailure(t *testing.T) {
	for _, temporary := range []bool{false, true} {
		provider := &fakeAI{err: retryFixtureError{temporary: temporary, delay: time.Millisecond}}
		engine := Engine{AI: provider, Platform: &fakePlatform{step: codeStep()}, MaxRetry: 2}
		_, err := engine.Solve(context.Background(), "one", 1)
		requests := 1
		if temporary {
			requests = 3
		}
		if err == nil || len(provider.prompts) != requests {
			t.Fatalf("temporary=%t err=%v requests=%d", temporary, err, len(provider.prompts))
		}
	}
}

func TestAPIBackoffCanBeCanceled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	provider := &fakeAI{err: retryFixtureError{temporary: true, delay: time.Second}}
	engine := Engine{AI: provider, Platform: &fakePlatform{step: codeStep()}, MaxRetry: 2}
	_, err := engine.Solve(ctx, "one", 1)
	if !errors.Is(err, context.DeadlineExceeded) || len(provider.prompts) != 1 {
		t.Fatal(err, len(provider.prompts))
	}
}
