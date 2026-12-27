package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/prompt"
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
	// API picks which OpenAI API yy talks: "chat" (Chat Completions, the
	// default) or "responses" (the Responses API). Both use BaseURL, APIKey
	// and Model.
	API     string `json:"api,omitempty"`
	BaseURL string `json:"baseURL"`
	// APIKey is the model endpoint's secret. It is kept in auth.json, not in
	// config.json, so the config can be read or shared without it.
	APIKey string `json:"-"`
	Model  string `json:"model"`
	// ContextWindow overrides the model's context window in tokens for the
	// meter and automatic compaction; zero uses the price table's window
	// (or the 128K fallback when the model is not listed).
	ContextWindow int `json:"context_window,omitempty"`
	// ReasoningEffort is how hard a reasoning model thinks before it
	// answers: none, minimal, low, medium, high, xhigh or max; empty sends
	// no reasoning_effort and leaves the choice to the model.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	// RetryModel, when set, is the model one failed request is retried with
	// after a transport error or a 5xx answer; the main model stays the
	// model for every other request and the next turns.
	RetryModel string `json:"retry_model,omitempty"`
	// Models are the configured model endpoints: each keeps its own address,
	// API style, model and key, so models behind different endpoints can be
	// switched between. ActiveModel is the ID of the one in use; the fields
	// above mirror the active entry.
	Models      []modelEntry `json:"models,omitempty"`
	ActiveModel string       `json:"active_model,omitempty"`
	// SideModel is the model new side chats use, apart from the active model.
	SideModel string `json:"side_model,omitempty"`
	// Theme is "system", "light" or "dark".
	Theme string `json:"theme"`
	// Language is the interface language: "en" (default) or "zh".
	Language string `json:"language,omitempty"`
	// ReplyStyle is how yy talks in its replies: "cute", "lively" or
	// "strict"; empty (or anything unknown) is yy's default tone.
	ReplyStyle string `json:"reply_style,omitempty"`
	// Persona is the person's own tone and behaviour instructions, added
	// to the system prompt; empty adds nothing.
	Persona string `json:"persona,omitempty"`
	// FollowUps asks the model to end a reply with 2-3 suggested next
	// steps that the window shows as buttons under it. Off unless set, so
	// the default prompt stays as it was.
	FollowUps *bool `json:"follow_ups,omitempty"`
	// ShowFileEdits shows file-changing steps in a reply's step list; unset
	// means on.
	ShowFileEdits *bool `json:"show_file_edits,omitempty"`
	// Minimap shows a minimap beside the editor and the diff viewer in
	// place of their scroll bars; unset means off, so the scroll bars show.
	Minimap *bool `json:"minimap,omitempty"`
	// Window is the layout the window remembers between runs: the widths
	// of the chat list and the panel, the tool the panel shows, and
	// whether each was open. Where the window sat and how big it was is
	// kept by mygo in window-state.json.
	Window windowConfig `json:"window"`
	// Approval is when yy asks before it runs a tool: "auto" or "ask". The
	// default is "ask": writes, commands and network calls ask first, while
	// read-only local tools run on their own. "unsafe" is a session-only
	// switch and is never saved; a config that names it (or anything
	// unknown) starts in the default mode. The older names "network" and
	// "always" both read as "ask".
	Approval string `json:"approval"`
	// Sandbox is the file sandbox of the workspace: "off", "workspace_write"
	// or "danger_full_access". Unsafe mode always turns it off.
	Sandbox string `json:"sandbox,omitempty"`
	// SandboxNetwork is the network of sandboxed shell commands: "allow"
	// (the default) or "block" (a proxy-based soft block, see sandboxnet.go).
	SandboxNetwork string `json:"sandbox_network,omitempty"`
	// PIIGuard asks before a call would send high-confidence personal data
	// (an ID card number, a bank card number, a phone number) to a network
	// target; unset means on, so only false turns the guard off.
	PIIGuard *bool `json:"pii_guard,omitempty"`
	// Bash holds the shell tool's behaviour switches.
	Bash bashConfig `json:"bash,omitempty"`
	// Projects are the folders yy keeps chats under, in the order of the
	// list.
	Projects []projectConfig `json:"projects"`
	// Tools switches optional tools on or off.
	Tools toolConfig `json:"tools"`
	// Roles overrides the delegated subagent roles (researcher, verifier,
	// synthesizer): the model a role runs on and a narrower tool list. An
	// override can only narrow a role's read-only tools, never widen them.
	Roles map[string]roleConfig `json:"roles,omitempty"`
	// Compensations declares undo actions for side-effecting tools outside
	// the orchestrator: when a declared tool succeeds and a later
	// side-effecting call in the same turn fails, its compensating tool runs
	// with arguments rendered from the original call, newest first.
	Compensations map[string]compensationSpec `json:"compensations,omitempty"`
	// toolsTrimmed is set for the run that moved a pre-group config to the
	// trimmed default surface, so the app says so once. It is never saved.
	toolsTrimmed bool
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
	// PerChatWorkspace gives each chat without a project its own working
	// folder under %USERPROFILE%\.yy\chatspace; unset means on, so only
	// false puts new chats back in the shared workspace root.
	PerChatWorkspace *bool `json:"per_chat_workspace,omitempty"`
	// RecordModelTraces writes every model request and response of a chat
	// (including tool results) to model-traces.jsonl in its session folder,
	// capped in size; off unless true.
	RecordModelTraces *bool `json:"record_model_traces,omitempty"`
	// CheckUpdates looks for a newer version when yy starts; unset means
	// on.
	CheckUpdates *bool `json:"checkUpdates,omitempty"`
	// OpenAtLogin starts yy when the user logs in; unset means off.
	OpenAtLogin *bool `json:"openAtLogin,omitempty"`
	// Notify raises desktop notifications; unset means on.
	Notify *bool `json:"notify,omitempty"`
	// Sound plays the notification sound; unset means on.
	Sound *bool `json:"sound,omitempty"`
	// Glass draws the floating glass blur on controls; unset means on.
	Glass *bool `json:"glass,omitempty"`
	// SSH is the last SSH terminal the person opened, so the dialog starts
	// with the host and identity filled in.
	SSH sshTerminalConfig `json:"ssh,omitempty"`
	// Memory is yy's long-term memory: notes the model keeps between chats
	// in %USERPROFILE%\.yy\memories. On unless turned off.
	Memory memoryConfig `json:"memory,omitempty"`
	// Cost caps what one user turn may spend; unset means no cap.
	Cost costConfig `json:"cost,omitempty"`
	// Snapshot is how many turn snapshots each chat keeps; unset means 20.
	Snapshot snapshotConfig `json:"snapshot,omitempty"`
	// Remote is the remote-control surface (plan A: this window process is
	// the host). Off unless enabled; see docs/_archive/implemented/remote-control-plan.md.
	Remote remoteConfig `json:"remote,omitempty"`
}

// memoryConfig switches yy's long-term memory on or off.
type memoryConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
}

// bashConfig holds the shell tool's behaviour switches.
type bashConfig struct {
	// CwdTracking makes a `cd` in one bash command carry over to the next
	// command of the same turn, as long as the directory stays inside the
	// workspace; a cd that leaves the workspace refuses the command and
	// leaves the working directory alone. Off unless set.
	CwdTracking *bool `json:"cwd_tracking,omitempty"`
}

// cwdTracking reports whether the bash tool carries cd between commands; it
// is off unless set.
func (c bashConfig) cwdTracking() bool { return c.CwdTracking != nil && *c.CwdTracking }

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

// DefaultMCPGatewayThreshold is the tool count above which one MCP server is
// mounted through its gateway tools instead of one function tool per schema.
const DefaultMCPGatewayThreshold = 15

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

// replyStyle is the configured reply style, normalized: an empty or unknown
// value is yy's default tone.
func (c config) replyStyle() string { return prompt.NormalizeStyle(c.ReplyStyle) }

// personaText is the person's own persona and instructions, trimmed.
func (c config) personaText() string { return strings.TrimSpace(c.Persona) }

// followUpsOn reports whether replies may end with suggested follow-ups; it
// is off unless turned on.
func (c config) followUpsOn() bool { return c.FollowUps != nil && *c.FollowUps }

// showFileEdits reports whether file-changing steps show in a reply's step
// list; unset means on.
func (c config) showFileEdits() bool { return c.ShowFileEdits == nil || *c.ShowFileEdits }

// minimapOn reports whether the editor and the diff viewer show a minimap
// in place of their scroll bars; it is off unless turned on.
func (c config) minimapOn() bool { return c.Minimap != nil && *c.Minimap }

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

// perChatWorkspaceOn reports whether a chat without a project gets its own
// working folder under workspaces/; unset means on, so only an explicit
// false puts new chats back in the shared workspace root.
func (c config) perChatWorkspaceOn() bool {
	return c.PerChatWorkspace == nil || *c.PerChatWorkspace
}

// recordModelTraces reports whether full model requests and responses are
// written to each chat's session folder; off unless explicitly on.
func (c config) recordModelTraces() bool {
	return c.RecordModelTraces != nil && *c.RecordModelTraces
}

// checkUpdates reports whether yy looks for updates when it starts.
func (c config) checkUpdates() bool { return c.CheckUpdates == nil || *c.CheckUpdates }

// outputMaxChars is how much shell output the model sees before the middle is
// dropped.
func (c config) outputMaxChars() int {
	if c.ToolOutputMaxChars != nil && *c.ToolOutputMaxChars > 0 {
		return *c.ToolOutputMaxChars
	}
	return tools.DefaultOutputMaxChars
}

// projectConfig is a project as the config keeps it: a name, the folder it
// stands for, and whether the person trusts that folder (nil when never
// asked).
type projectConfig struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Trusted *bool  `json:"trusted,omitempty"`
}

// piiGuard reports whether the PII egress guard is on: unset means on, so
// only an explicit false in config.json turns it off.
func (c config) piiGuard() bool { return c.PIIGuard == nil || *c.PIIGuard }

// defaultConfig is the config of a first run: the environment's endpoint, key
// and model, and the system's appearance.
func defaultConfig() config {
	return config{
		Provider:       "openai",
		BaseURL:        cmp.Or(os.Getenv("OPENAI_BASE_URL"), "https://api.openai.com/v1"),
		APIKey:         os.Getenv("OPENAI_API_KEY"),
		Model:          cmp.Or(os.Getenv("OPENAI_MODEL"), "gpt-4.1-mini"),
		Theme:          "system",
		Approval:       approval.Default.String(),
		Sandbox:        "workspace_write",
		SandboxNetwork: "allow",
	}
}

// loadConfig reads the config, or the defaults when there is none yet. A
// config still at the old <user config dir>/yy/config.json is moved over
// first.
func loadConfig() config {
	cfg := defaultConfig()
	// The keys live in auth.json. A key left in config.json by an older
	// version is moved there on first read.
	authKey, sttKey := loadAuthSecrets()
	modelKeys := loadModelKeys()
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
	if stored.API != "" {
		cfg.API = normalizeAPI(stored.API)
	}
	if stored.BaseURL != "" {
		cfg.BaseURL = stored.BaseURL
	}
	rewrite := false
	if legacyKey := strings.TrimSpace(stored.APIKey); legacyKey != "" {
		if authKey == "" {
			cfg.APIKey = legacyKey
			if err := saveAuthKey(legacyKey); err != nil {
				applog.Printf("could not move the API key to auth.json: %v", err)
			}
		}
		// Write config.json again so the key is no longer in it.
		rewrite = true
	}
	if stored.Model != "" {
		cfg.Model = stored.Model
	}
	cfg.ContextWindow = normalizeContextWindow(stored.ContextWindow)
	cfg.ReasoningEffort = normalizeEffort(stored.ReasoningEffort)
	cfg.RetryModel = stored.RetryModel
	// The model list: each entry takes its sealed key from auth.json.
	if cfg.adoptStoredModels(stored.Models, stored.ActiveModel, modelKeys) {
		rewrite = true
	}
	cfg.SideModel = strings.TrimSpace(stored.SideModel)
	if cfg.modelIndex(cfg.SideModel) < 0 { // unset or gone: pin the active entry
		cfg.SideModel, rewrite = cfg.ActiveModel, true
	}
	if stored.Theme != "" {
		cfg.Theme = stored.Theme
	}
	if stored.Language != "" {
		cfg.Language = stored.Language
	}
	cfg.ReplyStyle = prompt.NormalizeStyle(stored.ReplyStyle)
	cfg.Persona = strings.TrimSpace(stored.Persona)
	cfg.FollowUps = stored.FollowUps
	cfg.ShowFileEdits = stored.ShowFileEdits
	cfg.Minimap = stored.Minimap
	cfg.PerChatWorkspace = stored.PerChatWorkspace
	cfg.RecordModelTraces = stored.RecordModelTraces
	cfg.Window = stored.Window
	if stored.Approval != "" {
		cfg.Approval = approval.ParseStored(stored.Approval).String()
	}
	if stored.Sandbox != "" {
		cfg.Sandbox = sandbox.ParseMode(stored.Sandbox).String()
	}
	cfg.SandboxNetwork = sandboxNetworkName(stored.SandboxNetwork)
	cfg.PIIGuard = stored.PIIGuard
	cfg.Projects = stored.Projects
	if stored.Tools != nil {
		cfg.Tools = *stored.Tools
	}
	cfg.Roles = stored.Roles
	cfg.Compensations = normalizeCompensations(stored.Compensations)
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
	cfg.OpenAtLogin = stored.OpenAtLogin
	cfg.Notify = stored.Notify
	cfg.Sound = stored.Sound
	cfg.Glass = stored.Glass
	cfg.Memory = stored.Memory
	cfg.Cost = stored.Cost
	cfg.Snapshot = stored.Snapshot
	cfg.Remote = stored.Remote
	rewrite = migrateRemoteListen(&cfg, rewrite)
	// The relay token lives in auth.json; one left in config.json is moved
	// there once and config.json is rewritten without it.
	cfg.Remote.RelayToken, rewrite = adoptRelayToken(stored.Remote.RelayToken, rewrite)
	// Hooks still in config.json from an older version are moved over once,
	// then config.json is rewritten without them.
	if stored.Hooks != nil && !stored.Hooks.Empty() {
		if cfg.Hooks.Empty() {
			cfg.Hooks = *stored.Hooks
			if err := hooks.Save(cfg.Hooks); err != nil {
				applog.Printf("could not move hooks to hooks.json: %v", err)
			}
		}
		rewrite = true
	}
	// A config from before the tool groups has no tools.migrated marker: it
	// moves to the trimmed default surface once, and yy says so once.
	if stored.Tools == nil || !stored.Tools.Migrated {
		cfg.Tools.Migrated = true
		cfg.toolsTrimmed = true
		rewrite = true
	}
	if rewrite {
		if err := cfg.save(); err != nil {
			applog.Printf("could not rewrite config.json: %v", err)
		}
	}
	return cfg
}
