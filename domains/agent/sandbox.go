package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// SandboxSettings configures how the CLI sandboxes Bash commands (macOS and Linux). It is sent
// as the "sandbox" key of the --settings value. Every field is optional: a nil pointer or an empty
// slice is left out so the CLI's own default applies, which is how "false" is told apart from "unset".
//
// Filesystem and network limits for the tools themselves are permission rules, not sandbox
// settings; Network here configures the sandbox's own isolation of Bash commands.
type SandboxSettings struct {
	Enabled                   *bool                    `json:"enabled,omitempty"`
	AutoAllowBashIfSandboxed  *bool                    `json:"autoAllowBashIfSandboxed,omitempty"`
	ExcludedCommands          []string                 `json:"excludedCommands,omitempty"`
	AllowUnsandboxedCommands  *bool                    `json:"allowUnsandboxedCommands,omitempty"`
	Network                   *SandboxNetworkConfig    `json:"network,omitempty"`
	IgnoreViolations          *SandboxIgnoreViolations `json:"ignoreViolations,omitempty"`
	EnableWeakerNestedSandbox *bool                    `json:"enableWeakerNestedSandbox,omitempty"`
}

// SandboxNetworkConfig is SandboxSettings.Network.
type SandboxNetworkConfig struct {
	AllowedDomains          []string `json:"allowedDomains,omitempty"`
	DeniedDomains           []string `json:"deniedDomains,omitempty"`
	AllowManagedDomainsOnly *bool    `json:"allowManagedDomainsOnly,omitempty"`
	AllowUnixSockets        []string `json:"allowUnixSockets,omitempty"`
	AllowAllUnixSockets     *bool    `json:"allowAllUnixSockets,omitempty"`
	AllowLocalBinding       *bool    `json:"allowLocalBinding,omitempty"`
	AllowMachLookup         []string `json:"allowMachLookup,omitempty"`
	HTTPProxyPort           *int     `json:"httpProxyPort,omitempty"`
	SocksProxyPort          *int     `json:"socksProxyPort,omitempty"`
}

// SandboxIgnoreViolations lists violations the sandbox should not report.
type SandboxIgnoreViolations struct {
	File    []string `json:"file,omitempty"`
	Network []string `json:"network,omitempty"`
}

// mergedSettings is the value of --settings: opts.Settings untouched when there is no sandbox,
// otherwise a JSON object holding opts.Settings (a JSON object or the path of a JSON file) with
// the sandbox option merged into its sandbox key (see mergeSandbox). A Settings value that cannot be read or parsed is an error rather than
// silently dropped, since the caller's settings would otherwise vanish.
func mergedSettings(opts Options) (string, error) {
	if opts.Sandbox == nil {
		return opts.Settings, nil
	}
	obj := map[string]json.RawMessage{}
	if s := strings.TrimSpace(opts.Settings); s != "" {
		raw := []byte(s)
		if !strings.HasPrefix(s, "{") {
			b, err := os.ReadFile(s)
			if err != nil {
				return "", fmt.Errorf("reading Options.Settings to merge the sandbox into it: %w", err)
			}
			raw = b
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			return "", fmt.Errorf("Options.Settings is not a JSON object, so the sandbox cannot be merged into it: %w", err)
		}
	}
	option, err := json.Marshal(opts.Sandbox)
	if err != nil {
		return "", err
	}
	var chosen map[string]any
	if err := json.Unmarshal(option, &chosen); err != nil {
		return "", err
	}
	var base any
	if raw, ok := obj["sandbox"]; ok {
		_ = json.Unmarshal(raw, &base) // a sandbox that is not an object counts as empty
	}
	merged, err := json.Marshal(mergeSandbox(base, chosen, ""))
	if err != nil {
		return "", err
	}
	obj["sandbox"] = merged
	out, err := json.Marshal(obj)
	return string(out), err
}

// sandboxCombinedLists are the lists, by dotted path, that the Sandbox option adds to instead of
// replacing: the settings' entries come first, then the option's, repeats dropped. Every other
// list is the option's alone, since combining an allow-list, the excluded commands or an
// ignoreViolations list would allow, exempt or hide more than the option chose. These are the
// merge rules of claude-agent-sdk-python (#1500).
var sandboxCombinedLists = map[string]bool{
	"filesystem.denyRead": true, "filesystem.denyWrite": true, "network.deniedDomains": true,
	"credentials.files": true, "credentials.envVars": true,
}

// sandboxReplacedWhole are the nested objects the option replaces whole: each is one ripgrep
// command or one certificate and key pair, and halves from two places would not belong together.
var sandboxReplacedWhole = map[string]bool{"ripgrep": true, "network.tlsTerminate": true}

// mergeSandbox merges the Sandbox option over the sandbox block of Settings. Keys the option
// leaves out keep the settings' value.
func mergeSandbox(base any, option map[string]any, path string) map[string]any {
	merged := map[string]any{}
	if b, ok := base.(map[string]any); ok {
		for k, v := range b {
			merged[k] = v
		}
	}
	for key, value := range option {
		keyPath := key
		if path != "" {
			keyPath = path + "." + key
		}
		existing := merged[key]
		switch value := value.(type) {
		case []any:
			if old, ok := existing.([]any); ok && sandboxCombinedLists[keyPath] {
				merged[key] = combineLists(old, value)
			} else {
				merged[key] = value
			}
		case map[string]any:
			if _, ok := existing.(map[string]any); ok && !sandboxReplacedWhole[keyPath] {
				merged[key] = mergeSandbox(existing, value, keyPath)
			} else {
				merged[key] = value
			}
		default:
			merged[key] = value
		}
	}
	return merged
}

// combineLists is base then extra, with a repeated string left out; other entries are all kept.
func combineLists(base, extra []any) []any {
	out := make([]any, 0, len(base)+len(extra))
	seen := map[string]bool{}
	for _, entry := range append(append([]any{}, base...), extra...) {
		if str, ok := entry.(string); ok {
			if seen[str] {
				continue
			}
			seen[str] = true
		}
		out = append(out, entry)
	}
	return out
}

// validateOptions reports Options that cannot be turned into a CLI invocation, before one starts.
func validateOptions(opts Options) error {
	if _, err := sdkServers(opts); err != nil {
		return err
	}
	_, err := mergedSettings(opts)
	return err
}
