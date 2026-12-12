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

	// FailIfUnavailable makes the CLI exit with an error at startup when Enabled is true but the sandbox
	// cannot start. Otherwise commands run unsandboxed with a warning.
	FailIfUnavailable *bool `json:"failIfUnavailable,omitempty"`
	// Filesystem is what sandboxed commands may read and write.
	Filesystem *SandboxFilesystemConfig `json:"filesystem,omitempty"`
	// Credentials are files and environment variables hidden from sandboxed commands.
	Credentials *SandboxCredentialsConfig `json:"credentials,omitempty"`
	// EnableWeakerNetworkIsolation (macOS only) allows access to the trustd service, which some tools
	// need to check TLS certificates through a custom proxy. It reduces security.
	EnableWeakerNetworkIsolation *bool `json:"enableWeakerNetworkIsolation,omitempty"`
	// AllowAppleEvents (macOS only) lets sandboxed commands send Apple Events, and so launch other
	// applications outside the sandbox.
	AllowAppleEvents *bool `json:"allowAppleEvents,omitempty"`
	// Ripgrep is a custom ripgrep command.
	Ripgrep *SandboxRipgrepConfig `json:"ripgrep,omitempty"`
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

	// StrictAllowlist denies a host that is not in AllowedDomains instead of prompting. It applies to
	// sandboxed commands only.
	StrictAllowlist *bool `json:"strictAllowlist,omitempty"`
	// TLSTerminate (experimental) lets the sandbox's proxy see HTTPS request bodies, using the given CA.
	TLSTerminate *SandboxTLSTerminateConfig `json:"tlsTerminate,omitempty"`
}

// SandboxTLSTerminateConfig is SandboxNetworkConfig.TLSTerminate. Leave both paths empty to have the
// sandbox generate a certificate for the session.
type SandboxTLSTerminateConfig struct {
	CACertPath string `json:"caCertPath,omitempty"`
	CAKeyPath  string `json:"caKeyPath,omitempty"`
}

// SandboxFilesystemConfig is SandboxSettings.Filesystem: access for sandboxed commands.
type SandboxFilesystemConfig struct {
	// AllowWrite are extra paths they may write, combined with the paths of Edit allow rules.
	AllowWrite []string `json:"allowWrite,omitempty"`
	// DenyWrite are paths they may not write, combined with the paths of Edit deny rules.
	DenyWrite []string `json:"denyWrite,omitempty"`
	// DenyRead are paths they may not read, combined with the paths of Read deny rules.
	DenyRead []string `json:"denyRead,omitempty"`
	// AllowRead are paths inside DenyRead that may be read again.
	AllowRead []string `json:"allowRead,omitempty"`
	// AllowManagedReadPathsOnly, in managed settings, uses only the managed AllowRead paths.
	AllowManagedReadPathsOnly *bool `json:"allowManagedReadPathsOnly,omitempty"`
	// Disabled (macOS and Linux) turns filesystem isolation off and keeps network isolation, which also
	// drops DenyRead, the credential files' deny entries and the mask entries Claude Code denies because
	// it cannot mask them.
	Disabled *bool `json:"disabled,omitempty"`
}

// SandboxCredentialsConfig is SandboxSettings.Credentials: what to hide from sandboxed commands.
type SandboxCredentialsConfig struct {
	// Files are credential files or directories to protect.
	Files []SandboxCredentialFileEntry `json:"files,omitempty"`
	// EnvVars are environment variables to protect.
	EnvVars []SandboxCredentialEnvVarEntry `json:"envVars,omitempty"`
	// AllowPlaintextInject allows the real value to be sent over plain HTTP.
	AllowPlaintextInject *bool `json:"allowPlaintextInject,omitempty"`
	// AWSPairs are masked variables that together hold one AWS credential, for variable names other
	// than the standard AWS ones.
	AWSPairs []SandboxAWSPair `json:"awsPairs,omitempty"`
	// SigV4 says how to handle AWS requests the proxy cannot re-sign.
	SigV4 *SandboxSigV4Config `json:"sigv4,omitempty"`
}

// SandboxCredentialFileEntry is one file or directory to protect. Mode "deny" blocks reads; "mask"
// shows sandboxed commands a placeholder that the proxy swaps for the real value on the way out (on
// macOS and Windows it works like "deny"). The fields after Mode apply to "mask" only.
type SandboxCredentialFileEntry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	// Extract is a regex whose first group marks each value to mask, instead of the whole file.
	Extract string `json:"extract,omitempty"`
	// OnExtractNoMatch is "warn" (the default: the file stays readable as it is), "deny" or "error".
	OnExtractNoMatch string `json:"onExtractNoMatch,omitempty"`
	// Decode "jwt" masks JSON Web Tokens.
	Decode string `json:"decode,omitempty"`
	// MaskClaims are token claims to mask instead of the whole token; it needs Decode.
	MaskClaims []string `json:"maskClaims,omitempty"`
	// MaskDuplicates also masks copies of each value found elsewhere in the file.
	MaskDuplicates *bool `json:"maskDuplicates,omitempty"`
	// InjectHosts are the hosts the real value is sent to.
	InjectHosts []string `json:"injectHosts,omitempty"`
}

// SandboxCredentialEnvVarEntry is one environment variable to protect. Mode "deny" unsets it; "mask"
// shows sandboxed commands a placeholder that the proxy swaps for the real value on the way out. The
// fields after Mode apply to "mask" only. With Decode, OnExtractNoMatch may only be "warn", and
// Extract cannot be used.
type SandboxCredentialEnvVarEntry struct {
	Name             string   `json:"name"`
	Mode             string   `json:"mode"`
	Extract          string   `json:"extract,omitempty"`
	OnExtractNoMatch string   `json:"onExtractNoMatch,omitempty"`
	Decode           string   `json:"decode,omitempty"`
	MaskClaims       []string `json:"maskClaims,omitempty"`
	InjectHosts      []string `json:"injectHosts,omitempty"`
}

// SandboxAWSPair names masked variables that together hold one AWS credential.
type SandboxAWSPair struct {
	AccessKeyIDVar     string `json:"accessKeyIdVar"`
	SecretAccessKeyVar string `json:"secretAccessKeyVar"`
	SessionTokenVar    string `json:"sessionTokenVar,omitempty"`
}

// SandboxSigV4Config says how to handle AWS requests the proxy cannot re-sign: "deny" refuses the
// request and "passthrough" forwards it without re-signing. Each defaults to "deny".
type SandboxSigV4Config struct {
	// Streaming is streaming uploads with per-chunk signatures.
	Streaming string `json:"streaming,omitempty"`
	// Presigned is presigned URLs.
	Presigned string `json:"presigned,omitempty"`
	// SigV4A is SigV4A asymmetric signatures.
	SigV4A string `json:"sigv4a,omitempty"`
}

// SandboxRipgrepConfig is a custom ripgrep command.
type SandboxRipgrepConfig struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

// SandboxIgnoreViolations lists violations the sandbox should not report.
//
// The CLI reads this setting as a map of command pattern to strings: a violation is left
// unreported when the command's text contains the pattern ("*" matches every command) and the
// violation's text contains one of the strings, both as plain substrings. Commands is that map.
// It only changes which violations are reported, not what the sandbox blocks.
//
// File and Network are older fields. They are sent as the patterns "file" and "network", so they
// apply to commands whose text contains those words, which is rarely what was meant; use Commands.
type SandboxIgnoreViolations struct {
	File     []string            `json:"file,omitempty"`
	Network  []string            `json:"network,omitempty"`
	Commands map[string][]string `json:"-"`
}

// MarshalJSON writes Commands as the object's keys, with File and Network beside them.
func (v SandboxIgnoreViolations) MarshalJSON() ([]byte, error) {
	out := make(map[string][]string, len(v.Commands)+2)
	for pattern, strs := range v.Commands {
		out[pattern] = strs
	}
	if len(v.File) > 0 {
		out["file"] = v.File
	}
	if len(v.Network) > 0 {
		out["network"] = v.Network
	}
	return json.Marshal(out)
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
