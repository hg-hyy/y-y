package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const usageText = `Usage:
  yy mcp                                           list configured servers
  yy mcp add <name> -- <command> [args...]         add a stdio server
        [--env KEY=VALUE]... [--persistent] [--idle-timeout <seconds>] [--timeout <seconds>]
  yy mcp add <name> --url <url>                    add a streamable HTTP server
        [--header "Name: value"]... [--timeout <seconds>]
  yy mcp remove <name>                             remove a server
  yy mcp enable <name>                             mount a server's tools again
  yy mcp disable <name>                            stop mounting a server's tools
  yy mcp tools <server> [tool]                     list a server's tools, or one tool's schema
  yy mcp call <server> <tool> ['<json>']           call a tool (arguments default to {})
  yy mcp serve [--workspace <dir>] [--allow-bash]  serve yy's tools and chats to MCP clients (stdio)

Servers are stored under mcp_servers in the user's config.json; a folder's own
files can never add one.

yy mcp serve exposes one project folder over stdio: the workspace may not be
your home folder or a drive root, chats are limited to that workspace, and
yy_bash is only offered with --allow-bash. Every call is written to the audit
trail.
`

// RunCLI runs the `yy mcp` subcommands and returns the process exit code.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return cmdList(nil, stdout, stderr)
	}
	switch args[0] {
	case "list", "ls":
		return cmdList(args[1:], stdout, stderr)
	case "add":
		return cmdAdd(args[1:], stdout, stderr)
	case "remove", "rm":
		return cmdRemove(args[1:], stdout, stderr)
	case "enable":
		return cmdSetEnabled(args[1:], true, stdout, stderr)
	case "disable":
		return cmdSetEnabled(args[1:], false, stdout, stderr)
	case "tools":
		return cmdTools(args[1:], stdout, stderr)
	case "call":
		return cmdCall(args[1:], stdout, stderr)
	case "serve":
		return cmdServe(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return 0
	}
	fmt.Fprintf(stderr, "yy mcp: unknown command %q\n\n%s", args[0], usageText)
	return 2
}

func usageErr(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "yy mcp: "+format+"\n\n%s", append(args, usageText)...)
	return 2
}

func cmdList(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		return usageErr(stderr, "list takes no arguments")
	}
	servers, err := LoadServers()
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	if len(servers) == 0 {
		fmt.Fprintln(stdout, "No MCP servers configured.")
		return 0
	}
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		s := servers[name]
		suffix := ""
		if !s.EnabledOn() {
			suffix = "\t(disabled)"
		}
		if s.isHTTP() {
			fmt.Fprintf(stdout, "%s\thttp\t%s%s\n", name, s.URL, suffix)
			continue
		}
		line := append([]string{s.Command}, s.Args...)
		fmt.Fprintf(stdout, "%s\tstdio\t%s%s\n", name, strings.Join(line, " "), suffix)
	}
	return 0
}

func cmdAdd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageErr(stderr, "add needs a server name")
	}
	name := args[0]
	rest := args[1:]
	srv := Server{}
	headers := map[string]string{}
	env := map[string]string{}
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if a == "--" {
			if i+1 >= len(rest) {
				return usageErr(stderr, "add %s: nothing follows --", name)
			}
			srv.Command = rest[i+1]
			srv.Args = append([]string(nil), rest[i+2:]...)
			break
		}
		switch {
		case a == "--url" || strings.HasPrefix(a, "--url="):
			v, ni, ok := takeValue(rest, i, a, "--url")
			if !ok {
				return usageErr(stderr, "add %s: --url needs a value", name)
			}
			i = ni
			srv.URL = v
		case a == "--header" || strings.HasPrefix(a, "--header="):
			v, ni, ok := takeValue(rest, i, a, "--header")
			if !ok {
				return usageErr(stderr, "add %s: --header needs \"Name: value\"", name)
			}
			i = ni
			k, val, found := strings.Cut(v, ":")
			k = strings.TrimSpace(k)
			if !found || k == "" {
				return usageErr(stderr, "add %s: --header %q is not \"Name: value\"", name, v)
			}
			headers[k] = strings.TrimSpace(val)
		case a == "--env" || strings.HasPrefix(a, "--env="):
			v, ni, ok := takeValue(rest, i, a, "--env")
			if !ok {
				return usageErr(stderr, "add %s: --env needs KEY=VALUE", name)
			}
			i = ni
			k, val, found := strings.Cut(v, "=")
			k = strings.TrimSpace(k)
			if !found || k == "" {
				return usageErr(stderr, "add %s: --env %q is not KEY=VALUE", name, v)
			}
			env[k] = val
		case a == "--persistent":
			srv.Persistent = true
		case a == "--idle-timeout" || strings.HasPrefix(a, "--idle-timeout="):
			v, ni, ok := takeValue(rest, i, a, "--idle-timeout")
			if !ok {
				return usageErr(stderr, "add %s: --idle-timeout needs seconds", name)
			}
			i = ni
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return usageErr(stderr, "add %s: --idle-timeout %q is not a number of seconds", name, v)
			}
			srv.IdleTimeoutS = n
		case a == "--timeout" || strings.HasPrefix(a, "--timeout="):
			v, ni, ok := takeValue(rest, i, a, "--timeout")
			if !ok {
				return usageErr(stderr, "add %s: --timeout needs seconds", name)
			}
			i = ni
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return usageErr(stderr, "add %s: --timeout %q is not a number of seconds", name, v)
			}
			srv.TimeoutS = n
		default:
			return usageErr(stderr, "add %s: unexpected argument %q (put the command after --)", name, a)
		}
	}
	if len(headers) > 0 {
		srv.Headers = headers
	}
	if len(env) > 0 {
		srv.Env = env
	}
	if err := Validate(name, srv); err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	servers, err := LoadServers()
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	_, existed := servers[name]
	servers[name] = srv
	if err := SaveServers(servers); err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	if existed {
		fmt.Fprintf(stdout, "Updated MCP server %q.\n", name)
	} else {
		fmt.Fprintf(stdout, "Added MCP server %q.\n", name)
	}
	return 0
}

func cmdRemove(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return usageErr(stderr, "remove needs one server name")
	}
	name := args[0]
	servers, err := LoadServers()
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	if _, ok := servers[name]; !ok {
		fmt.Fprintf(stderr, "yy mcp: unknown MCP server %q\n", name)
		return 1
	}
	delete(servers, name)
	if err := SaveServers(servers); err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Removed MCP server %q.\n", name)
	return 0
}

// cmdSetEnabled turns one server's tools on or off without touching its
// settings: disabled keeps the config and only stops the tools being mounted.
func cmdSetEnabled(args []string, on bool, stdout, stderr io.Writer) int {
	verb := "disable"
	if on {
		verb = "enable"
	}
	if len(args) != 1 {
		return usageErr(stderr, "%s needs one server name", verb)
	}
	name := args[0]
	servers, err := LoadServers()
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	srv, ok := servers[name]
	if !ok {
		fmt.Fprintf(stderr, "yy mcp: unknown MCP server %q\n", name)
		return 1
	}
	if on {
		// A missing field means enabled, so enabling clears it again.
		srv.Enabled = nil
	} else {
		off := false
		srv.Enabled = &off
	}
	servers[name] = srv
	if err := SaveServers(servers); err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	if on {
		fmt.Fprintf(stdout, "Enabled MCP server %q.\n", name)
	} else {
		fmt.Fprintf(stdout, "Disabled MCP server %q.\n", name)
	}
	return 0
}

func cmdTools(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 || len(args) > 2 {
		return usageErr(stderr, "tools needs a server, and optionally a tool")
	}
	server := args[0]
	servers, err := LoadServers()
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	srv, ok := servers[server]
	if !ok {
		fmt.Fprintf(stderr, "yy mcp: unknown MCP server %q\n", server)
		return 1
	}
	client := NewClient(map[string]Server{server: srv})
	defer client.Close()
	tools, err := client.ListTools(context.Background(), server)
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	if len(args) == 2 {
		want := args[1]
		for _, t := range tools {
			if t.Name != want {
				continue
			}
			fmt.Fprintf(stdout, "%s", t.Name)
			if t.Description != "" {
				fmt.Fprintf(stdout, " — %s", oneLine(t.Description))
			}
			fmt.Fprintln(stdout)
			schema, err := json.MarshalIndent(t.InputSchema, "", "  ")
			if err != nil || t.InputSchema == nil {
				schema = []byte("{}")
			}
			fmt.Fprintln(stdout, string(schema))
			return 0
		}
		fmt.Fprintf(stderr, "yy mcp: unknown tool %q on server %q\n", want, server)
		return 1
	}
	if len(tools) == 0 {
		fmt.Fprintf(stdout, "No tools on %s.\n", server)
		return 0
	}
	for _, t := range tools {
		if t.Description != "" {
			fmt.Fprintf(stdout, "%s — %s\n", t.Name, oneLine(t.Description))
		} else {
			fmt.Fprintln(stdout, t.Name)
		}
	}
	return 0
}

func cmdCall(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		return usageErr(stderr, "call needs a server and a tool")
	}
	server, tool := args[0], args[1]
	argsJSON := "{}"
	if len(args) > 2 {
		argsJSON = strings.Join(args[2:], " ")
	}
	if !json.Valid([]byte(argsJSON)) {
		return usageErr(stderr, "call %s %s: arguments are not valid JSON: %s", server, tool, argsJSON)
	}
	servers, err := LoadServers()
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	srv, ok := servers[server]
	if !ok {
		fmt.Fprintf(stderr, "yy mcp: unknown MCP server %q\n", server)
		return 1
	}
	client := NewClient(map[string]Server{server: srv})
	defer client.Close()
	res, err := client.Call(context.Background(), server, tool, json.RawMessage(argsJSON))
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp: %v\n", err)
		return 1
	}
	if res.IsError {
		if res.Text != "" {
			fmt.Fprintln(stderr, "Error: "+res.Text)
		} else {
			fmt.Fprintln(stderr, "Error: the tool failed")
		}
		return 1
	}
	if res.Text != "" {
		fmt.Fprintln(stdout, res.Text)
	}
	return 0
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// takeValue reads the value of a flag, either as the next argument or after
// an equals sign, and returns the index of the last argument it consumed.
func takeValue(rest []string, i int, a, flag string) (string, int, bool) {
	if a == flag {
		if i+1 >= len(rest) {
			return "", i, false
		}
		return rest[i+1], i + 1, true
	}
	if strings.HasPrefix(a, flag+"=") {
		return strings.TrimPrefix(a, flag+"="), i, true
	}
	return "", i, false
}

// cmdServe runs yy's own MCP server over stdio for another MCP client. The
// workspace defaults to the current folder. Nothing but the protocol may be
// written to stdout, so messages go to stderr.
func cmdServe(args []string, stdout, stderr io.Writer) int {
	root := ""
	allowBash := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--workspace" || strings.HasPrefix(a, "--workspace="):
			v, ni, ok := takeValue(args, i, a, "--workspace")
			if !ok {
				return usageErr(stderr, "serve: --workspace needs a folder")
			}
			i = ni
			root = v
		case a == "--allow-bash":
			allowBash = true
		case a == "-h" || a == "--help":
			fmt.Fprint(stderr, usageText)
			return 0
		default:
			return usageErr(stderr, "serve: unknown argument %q", a)
		}
	}
	if root == "" {
		if wd, err := os.Getwd(); err == nil {
			root = wd
		}
	}
	root, err := workspaceRoot(root)
	if err != nil {
		fmt.Fprintf(stderr, "yy mcp serve: %v\n", err)
		return 2
	}
	srv := NewToolServer(root, allowBash)
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintf(stderr, "yy mcp serve: %v\n", err)
		return 1
	}
	return 0
}
