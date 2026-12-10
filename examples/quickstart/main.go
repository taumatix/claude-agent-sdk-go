// Command quickstart sends one prompt to Claude Code and prints the reply.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	finished := false
	for msg, err := range agent.Query(ctx, "What is 2+2?", agent.DefaultOptions()) {
		if err != nil {
			log.Fatal(err)
		}
		if msg.Assistant != nil {
			for _, block := range msg.Assistant.Content {
				if block.Text != nil {
					fmt.Println(block.Text.Text)
				}
			}
		}
		if msg.Result != nil {
			finished = true
			// A failed turn (bad login, API error, turn limit) is not an
			// iterator error. It is a result with IsError set.
			if err := msg.Result.Err(); err != nil {
				log.Fatal(err)
			}
		}
	}
	if !finished {
		log.Fatal("no result: claude exited early or the deadline passed")
	}
}
