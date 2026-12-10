// Command gotool lets Claude call a Go function as a tool.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/taumatix/claude-agent-sdk-go/domains/agent"
)

type stockArgs struct {
	SKU string `json:"sku" description:"product code"`
}

func main() {
	stock := agent.NewTypedMCPTool("stock", "Units in stock for a product",
		func(ctx context.Context, in stockArgs) (agent.MCPToolResult, error) {
			// Your database lookup goes here.
			return agent.MCPToolResult{Content: []agent.MCPContent{
				agent.TextContent(fmt.Sprintf("%s: 12 units", in.SKU)),
			}}, nil
		})

	opts := agent.DefaultOptions()
	opts.MCPServers = []agent.MCPServerConfig{
		agent.SDKMCPServerConfig(agent.NewSDKMCPServer("shop", "1.0.0", stock)),
	}
	// Without this entry the CLI asks for permission, and denies the call.
	opts.AllowedTools = []string{"mcp__shop__stock"}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	for msg, err := range agent.Query(ctx, "How many A-42 do we have?", opts) {
		if err != nil {
			log.Fatal(err)
		}
		if msg.Result != nil {
			if err := msg.Result.Err(); err != nil {
				log.Fatal(err)
			}
			fmt.Println(msg.Result.Result)
		}
	}
}
