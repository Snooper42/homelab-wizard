package core

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// neverAnswers is an engine that is open and gives no answer.
type neverAnswers struct{ docker.Runner }

func (neverAnswers) Output(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// A frozen engine leaves no screen waiting, and isn't said to be stopped.
func TestContainersFromAFrozenEngine(t *testing.T) {
	saved, wait := NewClient, answerWait
	t.Cleanup(func() { NewClient, answerWait = saved, wait })
	NewClient = func() (*docker.Client, error) { return &docker.Client{Bin: "docker", Runner: neverAnswers{}}, nil }
	answerWait = 20 * time.Millisecond
	_, _, err := Containers(context.Background())
	if err == nil || !strings.Contains(err.Error(), "doesn't answer") || strings.Contains(err.Error(), "not running") {
		t.Errorf("said: %v", err)
	}
}
