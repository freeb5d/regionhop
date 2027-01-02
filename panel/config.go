package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Lives under data/, not panel/: panel/ is root-owned so root-run commands
// (the installer, sudo'd scripts) can't be tricked into trusting something
// the unprivileged panel process wrote — see install.sh's
// fix_prefix_ownership for the full reasoning. data/ is where the panel
// legitimately writes at runtime.
var extraConfigPath = dataDir + "/extra-config.json"

// psiphonCreds holds the user-supplied Psiphon config, applied to every new
// location. It's a raw JSON object pasted in from the user's own legitimate
// Psiphon deployment config (PropagationChannelId, SponsorId,
// RemoteServerListUrl, signature public keys, NetworkID, whatever else they
// have) — regionhop doesn't supply, validate the authenticity of, or know
// the meaning of any of it. It's merged into the generated config, but
// protected fields in writeTunnelConfig are applied after the merge and
// always win: no pasted JSON can move a SOCKS port off loopback or off the
// port allocator's assignment.
type psiphonCreds struct {
	ConfigJSON       string
	UpstreamProxyURL string
}

func credsFromEnv() psiphonCreds {
	return psiphonCreds{ConfigJSON: loadExtraConfigJSON(), UpstreamProxyURL: loadUpstream().effectiveProxyURL()}
}

// validateUpstreamProxyURL accepts "" (disabled) or a scheme://[user:pass@]host:port
// URL in one of the schemes psiphon-tunnel-core's UpstreamProxyUrl supports.
func validateUpstreamProxyURL(s string) error {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	switch u.Scheme {
	case "socks5", "socks4a", "http":
	default:
		return fmt.Errorf("scheme must be socks5://, socks4a:// or http://")
	}
	if u.Hostname() == "" || u.Port() == "" {
		return fmt.Errorf("must include host and port, e.g. socks5://127.0.0.1:1080")
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" {
		return fmt.Errorf("must not include a path or query")
	}
	return nil
}

func loadExtraConfigJSON() string {
	b, err := os.ReadFile(extraConfigPath)
	if err != nil {
		return ""
	}
	return string(b)
}

func saveExtraConfigJSON(s string) error {
	if strings.TrimSpace(s) == "" {
		os.Remove(extraConfigPath)
		return nil
	}
	tmp := extraConfigPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(s), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, extraConfigPath)
}

// validateExtraConfigJSON requires either an empty string or a JSON object
// (not an array/scalar) so it can be merged as key/value pairs.
func validateExtraConfigJSON(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return fmt.Errorf("must be a JSON object: %w", err)
	}
	return nil
}

// writeTunnelConfig renders the Psiphon JSON config for one tunnel instance:
// the user's pasted config JSON merged with regionhop's own required and
// protected fields. Protected fields are applied last and always win, so
// pasted JSON can never move a SOCKS port off 127.0.0.1 or override the
// port allocator's assignment — that guarantee doesn't depend on the
// content of ConfigJSON at all.
func writeTunnelConfig(configsDir, dataDir string, t Tunnel, creds psiphonCreds) error {
	dir := filepath.Join(dataDir, t.Name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	cfg := map[string]any{}
	if strings.TrimSpace(creds.ConfigJSON) != "" {
		if err := json.Unmarshal([]byte(creds.ConfigJSON), &cfg); err != nil {
			return fmt.Errorf("invalid config JSON: %w", err)
		}
	}

	// Sane defaults — only if the user's JSON didn't already set them.
	setDefault(cfg, "DisableLocalHTTPProxy", true)
	setDefault(cfg, "EmitDiagnosticNotices", true)
	setDefault(cfg, "UseIndistinguishableTLS", true)
	// Psiphon gives up establishing a tunnel after 300s by default; 0 means keep
	// trying until it connects.
	setDefault(cfg, "EstablishTunnelTimeoutSeconds", 0)

	// The panel's own upstream setting wins over one in the pasted JSON;
	// when unset, whatever the pasted JSON says (if anything) stands.
	if creds.UpstreamProxyURL != "" {
		cfg["UpstreamProxyUrl"] = creds.UpstreamProxyURL
	}
	setUpstreamRetry(cfg)

	// Protected: never overridable by pasted JSON.
	cfg["EgressRegion"] = t.Region
	cfg["LocalSocksProxyPort"] = t.SocksPort
	cfg["ListenInterface"] = "" // 127.0.0.1; an interface name ("lo") does not exist on Windows
	cfg["DisableLocalSocksProxy"] = false
	cfg["DataRootDirectory"] = dir

	body, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(configsDir, t.Name+".json")
	return os.WriteFile(path, body, 0o600)
}

// setUpstreamRetry shortens Psiphon's 30 s pause between attempts to fetch its
// server list, which a new location needs before it can connect, when that goes
// through an upstream: one that answers only now and then is caught sooner. It
// reports whether it changed cfg.
func setUpstreamRetry(cfg map[string]any) bool {
	const key = "FetchRemoteServerListRetryPeriodMilliseconds"
	if u, _ := cfg["UpstreamProxyUrl"].(string); u == "" {
		return false
	}
	if _, ok := cfg[key]; ok {
		return false
	}
	cfg[key] = 3000
	return true
}

func setDefault(m map[string]any, key string, val any) {
	if _, ok := m[key]; !ok {
		m[key] = val
	}
}

func removeTunnelConfig(configsDir string, name string) error {
	return os.Remove(filepath.Join(configsDir, name+".json"))
}

// ensureRetrySettings adds EstablishTunnelTimeoutSeconds=0 and the upstream
// retry pause to saved location configs written before regionhop set them, so
// they too keep trying instead of giving up after Psiphon's 300s default. A value the user set is
// left alone. Takes effect the next time each location restarts.
func ensureRetrySettings(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		cfg := map[string]any{}
		if json.Unmarshal(b, &cfg) != nil {
			continue
		}
		changed := setUpstreamRetry(cfg)
		if _, ok := cfg["EstablishTunnelTimeoutSeconds"]; !ok {
			cfg["EstablishTunnelTimeoutSeconds"] = 0
			changed = true
		}
		if !changed {
			continue
		}
		if out, err := json.MarshalIndent(cfg, "", "  "); err == nil {
			os.WriteFile(f, out, 0o600)
		}
	}
}
