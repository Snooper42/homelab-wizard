package main

import (
	"context"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/ask"
)

// AskState is the Ask box as it stands: who answers, and about what this
// month came to. Never the key.
func (a *App) AskState() ask.State {
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	return ask.Box{Root: a.root}.Look(ctx, time.Now())
}

// SetAsk changes one thing about the Ask box: keeps the key found in what
// was pasted once it has answered, picks this machine's Ollama, forgets the
// key, or sets the most a month may cost.
func (a *App) SetAsk(set ask.Set) (ask.State, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	return ask.Box{Root: a.root}.Change(ctx, set, time.Now())
}

// Ask reads a question about money: what to add up, and over which days.
// The page adds it up itself. Only the question and the categories' names go
// to whoever answers.
func (a *App) Ask(question string, categories []string) (ask.Question, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	return ask.Box{Root: a.root}.Ask(ctx, question, categories, time.Now())
}
