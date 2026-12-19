// Package mcp talks to the MCP servers yy is configured with: stdio commands
// and streamable HTTP endpoints. A server is expanded for ${ENV}, started for
// each call (or kept running when it asks to be), and only its tools are
// requested: sampling, roots and elicitation are never used.
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"yy/internal/seal"
	"yy/internal/yyhome"
)

// Server is one configured MCP server, as config.json keeps it under
// mcp_servers. A stdio server sets Command (and maybe Args and Env); an HTTP
// server sets URL (and maybe Headers).
type Server struct {
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	// Persistent keeps a stdio server running between calls instead of
	// starting it for each one; IdleTimeoutS closes it after that many idle
	// seconds (default 300).
	Persistent   bool `json:"persistent,omitempty"`
	IdleTimeoutS int  `json:"idle_timeout_s,omitempty"`
	// TimeoutS bounds one connect, list or call (default 30).
	TimeoutS int `json:"timeout_s,omitempty"`
	// Enabled turns a server off without removing its settings: a disabled
	// server's tools are not mounted. A missing value means enabled.
	Enabled *bool `json:"enabled,omitempty"`
}

// EnabledOn reports whether the server is switched on: a server without an
// enabled field counts as on.
func (s Server) EnabledOn() bool { return s.Enabled == nil || *s.Enabled }

// isHTTP reports whether the server is reached over streamable HTTP.
func (s Server) isHTTP() bool { return strings.TrimSpace(s.URL) != "" }

var serverNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// Validate checks that name and server describe a usable MCP server. It does
// not expand ${ENV}; a missing variable is reported when the server is used.
func Validate(name string, s Server) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("the server needs a name")
	}
	if len(name) > 64 {
		return fmt.Errorf("server name %q is longer than 64 characters", name)
	}
	if !serverNameRE.MatchString(name) {
		return fmt.Errorf("server name %q may use only letters, digits, '.', '_' and '-'", name)
	}
	if s.TimeoutS < 0 {
		return fmt.Errorf("server %s: timeout_s cannot be negative", name)
	}
	if s.IdleTimeoutS < 0 {
		return fmt.Errorf("server %s: idle_timeout_s cannot be negative", name)
	}
	hasCmd := strings.TrimSpace(s.Command) != ""
	hasURL := strings.TrimSpace(s.URL) != ""
	switch {
	case hasCmd && hasURL:
		return fmt.Errorf("server %s has both a command and a url; choose one", name)
	case !hasCmd && !hasURL:
		return fmt.Errorf("server %s needs a command (stdio) or a url (streamable HTTP)", name)
	}
	if hasURL {
		u, err := url.Parse(s.URL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("server %s: url %q must be an http or https address", name, s.URL)
		}
		if len(s.Args) > 0 || len(s.Env) > 0 || s.Persistent {
			return fmt.Errorf("server %s: args, env and persistent apply to stdio servers only", name)
		}
		for k := range s.Headers {
			if strings.TrimSpace(k) == "" {
				return fmt.Errorf("server %s: a header needs a name", name)
			}
		}
		return nil
	}
	if len(s.Headers) > 0 {
		return fmt.Errorf("server %s: headers apply to HTTP servers only", name)
	}
	return nil
}

// expandEnv replaces ${NAME} in s with the value of the environment variable
// NAME. A variable that is not set is an error: a server configured with a
// credential must not start with an empty one.
func expandEnv(s string) (string, error) {
	if !strings.Contains(s, "${") {
		return s, nil
	}
	var b strings.Builder
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			b.WriteString(s)
			return b.String(), nil
		}
		b.WriteString(s[:i])
		rest := s[i+2:]
		j := strings.IndexByte(rest, '}')
		if j < 0 {
			return "", fmt.Errorf("unterminated ${ in %q", s)
		}
		name := rest[:j]
		if name == "" {
			return "", fmt.Errorf("empty ${} in %q", s)
		}
		value, ok := os.LookupEnv(name)
		if !ok {
			return "", fmt.Errorf("environment variable %s is not set", name)
		}
		b.WriteString(value)
		s = rest[j+1:]
	}
}

// Expand returns the server with ${ENV} expanded in its command, args,
// environment values, url and header values.
func Expand(s Server) (Server, error) {
	out := s
	var err error
	if s.Command != "" {
		if out.Command, err = expandEnv(s.Command); err != nil {
			return Server{}, err
		}
	}
	if len(s.Args) > 0 {
		out.Args = make([]string, len(s.Args))
		for i, a := range s.Args {
			if out.Args[i], err = expandEnv(a); err != nil {
				return Server{}, err
			}
		}
	}
	if len(s.Env) > 0 {
		out.Env = make(map[string]string, len(s.Env))
		for k, v := range s.Env {
			ev, err := expandEnv(v)
			if err != nil {
				return Server{}, fmt.Errorf("env %s: %w", k, err)
			}
			out.Env[k] = ev
		}
	}
	if s.URL != "" {
		if out.URL, err = expandEnv(s.URL); err != nil {
			return Server{}, err
		}
	}
	if len(s.Headers) > 0 {
		out.Headers = make(map[string]string, len(s.Headers))
		for k, v := range s.Headers {
			hv, err := expandEnv(v)
			if err != nil {
				return Server{}, fmt.Errorf("header %s: %w", k, err)
			}
			out.Headers[k] = hv
		}
	}
	return out, nil
}

// ConfigPath is the user's config.json: the only place MCP servers are read
// from and written to. A repository's own files are never consulted.
func ConfigPath() (string, error) {
	return yyhome.Path("config.json")
}

// LoadServers reads mcp_servers from the user's config.json. A missing file
// or key is an empty map.
func LoadServers() (map[string]Server, error) {
	path, err := yyhome.Resolve("config.json")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Server{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !seal.VerifyFile(path, data) {
		return nil, fmt.Errorf("%s is not signed by yy", path)
	}
	var stored struct {
		MCPServers map[string]Server `json:"mcp_servers"`
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if stored.MCPServers == nil {
		return map[string]Server{}, nil
	}
	return stored.MCPServers, nil
}

// AddServer validates srv and stores it under name in the user's config.json,
// replacing an existing server with the same name. It reports whether an older
// server with that name was replaced.
func AddServer(name string, srv Server) (replaced bool, err error) {
	if err := Validate(name, srv); err != nil {
		return false, err
	}
	servers, err := LoadServers()
	if err != nil {
		return false, err
	}
	_, replaced = servers[name]
	servers[name] = srv
	if err := SaveServers(servers); err != nil {
		return false, err
	}
	return replaced, nil
}

// SaveServers writes mcp_servers into the user's config.json, keeping every
// other key the file holds.
func SaveServers(servers map[string]Server) error {
	path, err := yyhome.Resolve("config.json")
	if err != nil {
		return err
	}
	raw := map[string]json.RawMessage{}
	if data, err := os.ReadFile(path); err == nil {
		if !seal.VerifyFile(path, data) {
			return fmt.Errorf("%s is not signed by yy", path)
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(servers) == 0 {
		delete(raw, "mcp_servers")
	} else {
		data, err := json.Marshal(servers)
		if err != nil {
			return err
		}
		raw["mcp_servers"] = data
	}
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	out = append(out, '\n')
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, out)
}
