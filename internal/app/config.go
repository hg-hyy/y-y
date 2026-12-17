package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/sandbox"
	"yy/internal/seal"
	"yy/internal/tools"
	"yy/internal/yyhome"
)

// config is what the app remembers between runs: the model it asks, and how
// the window looks.
type config struct {
	// Provider names the endpoint kind. yy talks the OpenAI-compatible API;
	// the name is kept with the config so a later provider can be chosen.
	Provider string `json:"provider,omitempty"`
	BaseURL  string `json:"baseURL"`
	// APIKey is the model endpoint's secret. It is kept in auth.json, not in
	// config.json, so the config can be read or shared without it.
	APIKey string `json:"-"`
	Model  string `json:"model"`
	// Theme is "system", "light" or "dark".
	Theme string `json:"theme"`
	// Language is the interface language: "en" (default) or "zh".
	Language string `json:"language,omitempty"`
	// Window is the layout the window remembers between runs: the widths
	// of the chat list and the panel, the tool the panel shows, and
	// whether each was open. Where the window sat and how big it was is
	// kept by mygo in window-state.json.
	Window windowConfig `json:"window"`
	// Approval is when yy asks before it runs a tool: "auto", "network" or
	// "always". The default is "network": writes inside the workspace run
	// without asking, while network calls and external tools ask first.
	// "unsafe" is a session-only switch and is never saved; a config that
	// names it (or anything unknown) starts in the default mode.
	Approval string `json:"approval"`
	// Sandbox is the file sandbox of the workspace: "off", "workspace_write"
	// or "danger_full_access". Unsafe mode always turns it off.
	Sandbox string `json:"sandbox,omitempty"`
	// Projects are the folders yy keeps chats under, in the order of the
	// list.
	Projects []projectConfig `json:"projects"`
	// Tools switches optional tools on or off.
	Tools toolConfig `json:"tools"`
	// MCPServers are the MCP servers the person configured, by name. The
	// `yy mcp` commands write them; a folder's own files never add one.
	MCPServers map[string]mcp.Server `json:"mcp_servers,omitempty"`
	// MCP switches how MCP tools reach the model.
	MCP mcpConfig `json:"mcp"`
	// Skills switches how skills reach the model.
	Skills skillsConfig `json:"skills"`
	// ToolOutputMaxChars bounds the text a shell command returns to the
	// model, keeping its head and tail; unset means tools.DefaultOutputMaxChars.
	ToolOutputMaxChars *int `json:"tool_output_max_chars,omitempty"`
	// Hooks are the person's lifecycle shell commands, read from
	// %USERPROFILE%\.yy\hooks.json (hooks.Config). Only this user's file
	// defines them; a project folder cannot add hooks, and config.json no
	// longer carries them.
	Hooks hooks.Config `json:"-"`
	// Compaction summarizes older history when the context nears the model's
	// window. Off unless enabled.
	Compaction compactionConfig `json:"compaction"`
	// Shortcuts are the keyboard shortcuts of the composer: which key sends
	// and which one starts voice input.
	Shortcuts shortcutConfig `json:"shortcuts,omitempty"`
	// STT configures speech-to-text for voice input: an OpenAI-compatible
	// audio/transcriptions endpoint. Empty base URL uses the model endpoint,
	// empty model uses "whisper-1".
	STT sttConfig `json:"stt,omitempty"`
	// Extensions switch the optional framework providers on. All off unless
	// set.
	Extensions extensionConfig `json:"extensions"`
	// TrashSessions keeps a deleted chat in the sessions trash folder; unset
	// means on, so only false removes a chat outright.
	TrashSessions *bool `json:"trashSessions,omitempty"`
	// SSH is the last SSH terminal the person opened, so the dialog starts
	// with the host and identity filled in.
	SSH sshTerminalConfig `json:"ssh,omitempty"`
}

// sshTerminalConfig is the SSH terminal dialog's remembered fields: the
// target (user@host, host:port or an ~/.ssh/config alias) and the optional
// identity file.
type sshTerminalConfig struct {
	Host     string `json:"host,omitempty"`
	Identity string `json:"identity,omitempty"`
}

// sttConfig is the speech-to-text endpoint of voice input.
type sttConfig struct {
	// BaseURL is an OpenAI-compatible API root (…/v1); empty uses BaseURL.
	BaseURL string `json:"baseURL,omitempty"`
	// Model is the transcription model; empty uses "whisper-1".
	Model string `json:"model,omitempty"`
	// APIKey is the separate speech-to-text key. It lives sealed in
	// auth.json, never in config.json, and is empty unless set in settings.
	APIKey string `json:"-"`
	// ConfirmedURL is the custom STT endpoint the person confirmed; audio
	// is only sent to a changed custom endpoint after a new confirmation.
	ConfirmedURL string `json:"confirmedURL,omitempty"`
}

// mcpConfig is how MCP servers are offered to the model: by name in the
// first message only, or also mounted as function tools.
type mcpConfig struct {
	// MountTools mounts every MCP server's tools as function tools named
	// mcp__<server>__<tool>, each marked approval-required. Unset means off.
	MountTools *bool `json:"mount_tools,omitempty"`
}

// mountTools reports whether MCP tools are mounted as function tools.
func (m mcpConfig) mountTools() bool { return m.MountTools != nil && *m.MountTools }

// skillsConfig is how skills are offered to the model.
type skillsConfig struct {
	// Provider turns on the framework's skills provider: the model gets
	// load_skill, read_skill_resource and run_skill_script, and the skills
	// are listed in the instructions. Unset means off.
	Provider *bool `json:"provider,omitempty"`
}

// provider reports whether the native skills provider is on.
func (s skillsConfig) provider() bool { return s.Provider != nil && *s.Provider }

// The interface languages, as config.json spells them.
const (
	languageEnglish = "en"
	languageChinese = "zh"
)

// language is the configured interface language: "zh" when chosen, else
// "en".
func (c config) language() string {
	switch strings.ToLower(strings.TrimSpace(c.Language)) {
	case languageChinese, "zh-cn", "zh-hans", "chinese", "中文":
		return languageChinese
	}
	return languageEnglish
}

// provider is the endpoint kind, "openai" when unset.
func (c config) provider() string {
	if strings.TrimSpace(c.Provider) == "" {
		return "openai"
	}
	return strings.TrimSpace(c.Provider)
}

// sandboxMode is the configured file sandbox; unset means workspace_write.
func (c config) sandboxMode() sandbox.Mode {
	return sandbox.ParseMode(c.Sandbox)
}

// trashSessions reports whether deleting a chat moves it to the trash folder.
func (c config) trashSessions() bool { return c.TrashSessions == nil || *c.TrashSessions }

// outputMaxChars is how much shell output the model sees before the middle is
// dropped.
func (c config) outputMaxChars() int {
	if c.ToolOutputMaxChars != nil && *c.ToolOutputMaxChars > 0 {
		return *c.ToolOutputMaxChars
	}
	return tools.DefaultOutputMaxChars
}

// DefaultCompactPercent is the share of the context window at which automatic
// compaction runs when the config names none: the point the default reserve
// of 16384 tokens leaves on a 128K window.
const DefaultCompactPercent = 87

// compactionConfig is the fallback summary: off unless enabled, with the
// window taken from the model table when Window is zero.
type compactionConfig struct {
	Enabled          *bool `json:"enabled,omitempty"`
	Percent          int   `json:"percent,omitempty"`
	Window           int   `json:"window,omitempty"`
	ReserveTokens    int   `json:"reserve_tokens,omitempty"`
	KeepRecentTokens int   `json:"keep_recent_tokens,omitempty"`
}

// enabled reports whether automatic compaction is on.
func (c compactionConfig) enabled() bool { return c.Enabled != nil && *c.Enabled }

// threshold is the share of the window, in percent, at which automatic
// compaction runs: Percent when it is between 50 and 95, else
// DefaultCompactPercent.
func (c compactionConfig) threshold() int { return clampCompactPercent(c.Percent) }

// clampCompactPercent keeps a threshold in the range the config accepts,
// 50 to 95, else DefaultCompactPercent.
func clampCompactPercent(p int) int {
	if p >= 50 && p <= 95 {
		return p
	}
	return DefaultCompactPercent
}

// reserveFor is the room left for the next answer on a window: the
// configured ReserveTokens when set, else the room Percent leaves; zero
// keeps the compact package's default reserve.
func (c compactionConfig) reserveFor(window int) int {
	if c.ReserveTokens > 0 {
		return c.ReserveTokens
	}
	if c.Percent >= 50 && c.Percent <= 95 && window > 0 {
		return window * (100 - c.Percent) / 100
	}
	return 0
}

// The shortcut choices, as config.json spells them.
const (
	shortcutSendEnter     = "enter"
	shortcutSendCtrlEnter = "ctrl+enter"
	shortcutVoiceDefault  = "ctrl+shift+space"
	shortcutVoiceCtrlAltV = "ctrl+alt+v"
	shortcutVoiceF9       = "f9"
	// The system-wide keys that work while yy is in the background.
	shortcutToggleDefault  = "ctrl+alt+space"
	shortcutNewChatDefault = "ctrl+alt+n"
)

// shortcutConfig is the keyboard shortcuts of the composer and of the
// system: the keys that work while yy is in the background.
type shortcutConfig struct {
	// Send is "enter" (default) or "ctrl+enter": which key sends the message.
	Send string `json:"send,omitempty"`
	// Voice starts voice input: "ctrl+shift+space" (default), "ctrl+alt+v"
	// or "f9".
	Voice string `json:"voice,omitempty"`
	// ToggleWindow shows or hides the window from any program:
	// "ctrl+alt+space" unless set; "none" leaves the key unregistered.
	ToggleWindow string `json:"toggleWindow,omitempty"`
	// NewChat starts a chat from any program: "ctrl+alt+n" unless set;
	// "none" leaves the key unregistered.
	NewChat string `json:"newChat,omitempty"`
}

// sendKey is the configured send shortcut, defaulting to Enter.
func (s shortcutConfig) sendKey() string {
	if strings.TrimSpace(s.Send) == shortcutSendCtrlEnter {
		return shortcutSendCtrlEnter
	}
	return shortcutSendEnter
}

// voiceKey is the configured voice shortcut, defaulting to Ctrl+Shift+Space.
func (s shortcutConfig) voiceKey() string {
	switch strings.TrimSpace(s.Voice) {
	case shortcutVoiceCtrlAltV, shortcutVoiceF9:
		return strings.TrimSpace(s.Voice)
	}
	return shortcutVoiceDefault
}

// toggleWindowKey is the accelerator that shows and hides the window from
// anywhere, "" when it is turned off.
func (s shortcutConfig) toggleWindowKey() string {
	return shortcutOr(s.ToggleWindow, shortcutToggleDefault)
}

// newChatKey is the accelerator that starts a chat from anywhere, "" when
// it is turned off.
func (s shortcutConfig) newChatKey() string {
	return shortcutOr(s.NewChat, shortcutNewChatDefault)
}

// shortcutOr reads a system-wide shortcut: unset takes def, "none" (or
// "off", "disabled") turns the key off, and anything else is passed to mygo
// as written.
func shortcutOr(v, def string) string {
	v = strings.TrimSpace(v)
	switch strings.ToLower(v) {
	case "":
		return def
	case "none", "off", "disabled":
		return ""
	}
	return v
}

// extensionConfig switches the optional framework extensions on. Every switch
// is off by default.
type extensionConfig struct {
	Todo          *bool `json:"todo,omitempty"`
	Plan          *bool `json:"plan,omitempty"`
	FileMemory    *bool `json:"file_memory,omitempty"`
	LLMClassifier *bool `json:"llm_classifier,omitempty"`
	OTel          *bool `json:"otel,omitempty"`
}

func on(v *bool) bool { return v != nil && *v }

func (e extensionConfig) todo() bool          { return on(e.Todo) }
func (e extensionConfig) plan() bool          { return on(e.Plan) }
func (e extensionConfig) fileMemory() bool    { return on(e.FileMemory) }
func (e extensionConfig) llmClassifier() bool { return on(e.LLMClassifier) }
func (e extensionConfig) otel() bool          { return on(e.OTel) }

// toolConfig is which optional tools the model is given.
type toolConfig struct {
	// Web gives the model fetch_url; unset means on, so only false turns it
	// off.
	Web *bool `json:"web,omitempty"`
}

// web reports whether fetch_url is on.
func (t toolConfig) web() bool { return t.Web == nil || *t.Web }

// projectConfig is a project as the config keeps it: a name, the folder it
// stands for, and whether the person trusts that folder (nil when never
// asked).
type projectConfig struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Trusted *bool  `json:"trusted,omitempty"`
}

// defaultConfig is the config of a first run: the environment's endpoint, key
// and model, and the system's appearance.
func defaultConfig() config {
	return config{
		Provider: "openai",
		BaseURL:  cmp.Or(os.Getenv("OPENAI_BASE_URL"), "https://api.openai.com/v1"),
		APIKey:   os.Getenv("OPENAI_API_KEY"),
		Model:    cmp.Or(os.Getenv("OPENAI_MODEL"), "gpt-4.1-mini"),
		Theme:    "system",
		Approval: approval.Default.String(),
		Sandbox:  "workspace_write",
	}
}

// configPath is where the config lives: config.json in the person's yy
// folder, %USERPROFILE%\.yy\config.json.
func configPath() (string, error) {
	return yyhome.Path("config.json")
}

// loadConfig reads the config, or the defaults when there is none yet. A
// config still at the old <user config dir>/yy/config.json is moved over
// first.
func loadConfig() config {
	cfg := defaultConfig()
	// The keys live in auth.json. A key left in config.json by an older
	// version is moved there on first read.
	authKey, sttKey := loadAuthSecrets()
	if authKey != "" {
		cfg.APIKey = authKey
	}
	if sttKey != "" {
		cfg.STT.APIKey = sttKey
	}
	// Hooks come from their own file even when config.json does not exist.
	cfg.Hooks = hooks.Load()
	path, err := yyhome.Resolve("config.json")
	if err != nil {
		return cfg
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("config.json unreadable, using defaults: %v", err)
		}
		return cfg
	}
	// A config.json yy did not sign (rewritten by a shell, or left by an
	// older version) is not trusted: the defaults are used instead, so a
	// tampered approval mode, sandbox, trusted folder or MCP server never
	// takes effect.
	if !seal.VerifyFile(path, data) {
		applog.Printf("config.json is not signed by yy, using defaults: %s", path)
		return cfg
	}
	var stored struct {
		config
		Tools *toolConfig `json:"tools"`
		// APIKey is the legacy place the key used to be saved in.
		APIKey string `json:"apiKey"`
		// Hooks is the legacy place hooks used to be saved in; they live in
		// hooks.json now.
		Hooks *hooks.Config `json:"hooks"`
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		applog.Printf("config.json is not valid JSON, using defaults: %v", err)
		return cfg
	}
	if stored.Provider != "" {
		cfg.Provider = stored.Provider
	}
	if stored.BaseURL != "" {
		cfg.BaseURL = stored.BaseURL
	}
	if legacyKey := strings.TrimSpace(stored.APIKey); legacyKey != "" {
		if authKey == "" {
			cfg.APIKey = legacyKey
			if err := saveAuthKey(legacyKey); err != nil {
				applog.Printf("could not move the API key to auth.json: %v", err)
			}
		}
		// Write config.json again so the key is no longer in it.
		if err := cfg.save(); err != nil {
			applog.Printf("could not rewrite config.json without the API key: %v", err)
		}
	}
	if stored.Model != "" {
		cfg.Model = stored.Model
	}
	if stored.Theme != "" {
		cfg.Theme = stored.Theme
	}
	if stored.Language != "" {
		cfg.Language = stored.Language
	}
	cfg.Window = stored.Window
	if stored.Approval != "" {
		cfg.Approval = approval.ParseStored(stored.Approval).String()
	}
	if stored.Sandbox != "" {
		cfg.Sandbox = sandbox.ParseMode(stored.Sandbox).String()
	}
	cfg.Projects = stored.Projects
	if stored.Tools != nil {
		cfg.Tools = *stored.Tools
	}
	cfg.MCPServers = stored.MCPServers
	cfg.MCP = stored.MCP
	cfg.Skills = stored.Skills
	cfg.ToolOutputMaxChars = stored.ToolOutputMaxChars
	cfg.Compaction = stored.Compaction
	cfg.Shortcuts = stored.Shortcuts
	cfg.STT = stored.STT
	// The speech-to-text key is never in config.json; it comes from auth.json.
	cfg.STT.APIKey = sttKey
	cfg.Extensions = stored.Extensions
	cfg.SSH = stored.SSH
	// Hooks still in config.json from an older version are moved over once,
	// then config.json is rewritten without them.
	if stored.Hooks != nil && !stored.Hooks.Empty() {
		if cfg.Hooks.Empty() {
			cfg.Hooks = *stored.Hooks
			if err := hooks.Save(cfg.Hooks); err != nil {
				applog.Printf("could not move hooks to hooks.json: %v", err)
			}
		}
		if err := cfg.save(); err != nil {
			applog.Printf("could not rewrite config.json without hooks: %v", err)
		}
	}
	return cfg
}

// save writes the config, readable by its owner alone. It holds no API key:
// that lives in auth.json (saveAuthKey).
func (c config) save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	// MCP servers can be added or removed by `yy mcp add/remove` or the
	// mcp_add tool while yy is running. Take them from the file on disk so
	// saving another setting never writes back a server that was removed.
	if data, err := os.ReadFile(path); err == nil && seal.VerifyFile(path, data) {
		var onDisk struct {
			MCPServers map[string]mcp.Server `json:"mcp_servers"`
		}
		if err := json.Unmarshal(data, &onDisk); err == nil {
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
