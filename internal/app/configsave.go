// Writing config.json: the list and the active projection stay in step,
// secrets stay out, and MCP servers come from the file on disk.
package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"yy/internal/mcp"
	"yy/internal/seal"
)

// save writes the config, readable by its owner alone. It holds no API key:
// that lives in auth.json (saveAuthKey).
func (c config) save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	// The active entry takes the top-level fields before they are written,
	// so a change made to them directly is kept in the list as well.
	c = c.synced()
	// Every config yy writes is one the migration has seen.
	c.Tools.Migrated = true
	// The relay token lives in auth.json, never in config.json.
	c.Remote.RelayToken = ""
	// MCP servers can be added or removed by `yy mcp add/remove` or the
	// mcp_add tool while yy is running. Take them from the file on disk so
	// saving another setting never writes back a server that was removed.
	if data, err := os.ReadFile(path); err == nil && seal.VerifyFile(path, data) {
		var onDisk struct {
			MCPServers map[string]mcp.Server `json:"mcp_servers"`
		}
		if err := json.Unmarshal(data, &onDisk); err == nil {
			// The settings dialog owns each server's enabled switch; the
			// file owns which servers exist.
			for name, cur := range c.MCPServers {
				if srv, ok := onDisk.MCPServers[name]; ok {
					srv.Enabled = cur.Enabled
					onDisk.MCPServers[name] = srv
				}
			}
			c.MCPServers = onDisk.MCPServers
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, data)
}
