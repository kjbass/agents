package tui

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/kjbass/agents/internal/agent"
	"github.com/kjbass/agents/internal/authz"
)

// Config for the TUI trigger.
type Config struct {
	Prompt   string         // defaults to "> "
	Identity authz.Identity // identity for all requests from this TUI
}

// TUI is an interactive terminal trigger. It reads user input from stdin,
// sends it to the agent, and prints the response.
//
// Follows the trigger convention: Run(ctx) error, Close() error.
type TUI struct {
	agent    *agent.Agent
	prompt   string
	identity authz.Identity
	cancel   context.CancelFunc
}

func New(a *agent.Agent, cfg Config) *TUI {
	prompt := cfg.Prompt
	if prompt == "" {
		prompt = "> "
	}

	return &TUI{
		agent:    a,
		prompt:   prompt,
		identity: cfg.Identity,
	}
}

// Run starts the interactive REPL. Blocks until ctx is canceled,
// stdin is closed, or the user presses ctrl+c.
func (t *TUI) Run(ctx context.Context) error {
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	t.cancel = cancel
	defer cancel()

	scanner := bufio.NewScanner(os.Stdin)
	fmt.Println("Agent ready. Type your message (ctrl+c to quit).")
	fmt.Println()

	for {
		fmt.Print(t.prompt)

		// Check for cancellation between prompts.
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		if !scanner.Scan() {
			return scanner.Err()
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		resp, err := t.agent.Send(ctx, t.identity, input)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			continue
		}

		fmt.Println()
		fmt.Println(resp)
		fmt.Println()
	}
}

// Close shuts down the TUI trigger.
func (t *TUI) Close() error {
	if t.cancel != nil {
		t.cancel()
	}
	return nil
}
