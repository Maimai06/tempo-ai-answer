package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAPIStatusRetryAdviceIsBoundedAndSafe(t *testing.T) {
	for _, status := range []int{401, 429, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "1000")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("private-response"))
		}))
		provider, err := NewCompatible(server.URL, "model", "secret", time.Second, 1, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = provider.Ask(context.Background(), "fixture", 1)
		server.Close()
		var statusErr *apiStatusError
		if !errors.As(err, &statusErr) || statusErr.Retryable() != (status != 401) || statusErr.RetryDelay(1) != 30*time.Second {
			t.Fatalf("status=%d err=%v", status, err)
		}
	}
	for _, raw := range []string{"bad", "-1", "0"} {
		if parseRetryAfter(raw) != 0 {
			t.Fatalf("invalid retry-after %q", raw)
		}
	}
	if parseRetryAfter(time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)) != 30*time.Second {
		t.Fatal("date delay is not capped")
	}
	if (&apiStatusError{status: 503}).RetryDelay(99) > 30*time.Second {
		t.Fatal("backoff is unbounded")
	}
}

func TestTruncatedResponseIsNotAcceptedAndPreviousAnswerIsCleared(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"content":"class A {}"}}]}`))
	}))
	defer server.Close()
	provider, err := NewCompatible(server.URL, "model", "key", time.Second, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	provider.latest = "stale answer"
	answer, err := provider.Ask(context.Background(), "fixture", 1)
	if err == nil || answer != "" {
		t.Fatal("truncated response accepted")
	}
	if latest, _ := provider.ReadLatest(context.Background()); latest != "" {
		t.Fatal("stale response remained")
	}
}
