package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"yy/internal/remote"
)

// The phone app (mobile/) follows the approved prototype: the session list
// with search, filter chips and day groups, the chat dock with the model
// pill left of send, the model sheet, and the four-tab settings dialog.
// mobile/ui_proto_test.go drives those screens with the mygo tester; these
// fast gates keep the contract from drifting even when only the root module
// is tested, and keep the phone free of literal colours and of remote
// approvals that remember an allow.

func mobileGoFiles(t *testing.T, root string, includeTests bool) map[string]string {
	t.Helper()
	dir := filepath.Join(root, "mobile")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read mobile/: %v", err)
	}
	out := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		if !includeTests && strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read mobile/%s: %v", name, err)
		}
		out[name] = string(b)
	}
	if len(out) == 0 {
		t.Fatal("mobile/ has no Go files")
	}
	return out
}

// TestMobileUIStyleUsesPaletteOnly rejects literal colours in the phone's
// production code: every colour must come from the shared kit palette so
// light and dark stay a pure palette swap.
func TestMobileUIStyleUsesPaletteOnly(t *testing.T) {
	root := repoRoot(t)
	files := mobileGoFiles(t, root, false)
	hexRe := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`)
	funcRe := regexp.MustCompile(`rgba?\(|hsla?\(`)
	for name, src := range files {
		if m := hexRe.FindString(src); m != "" {
			t.Errorf("mobile/%s uses a literal colour %q; read the kit palette instead", name, m)
		}
		if m := funcRe.FindString(src); m != "" {
			t.Errorf("mobile/%s uses a literal colour function %q; read the kit palette instead", name, m)
		}
	}
}

// TestMobilePrototypeContract pins the prototype's phone screens and red
// lines in the production sources: the session list (search, chips, badges,
// device card), the chat dock (model pill left of send), the model sheet and
// the four settings tabs with their read-only security and usage panes.
func TestMobilePrototypeContract(t *testing.T) {
	root := repoRoot(t)
	files := mobileGoFiles(t, root, false)
	all := map[string]string{}
	for name, src := range files {
		all[name] = src
	}
	joined := ""
	for _, src := range all {
		joined += src + "\n"
	}
	need := map[string][]string{
		"sessionlist.go": {
			`"会话"`, `"打开设置"`, `"搜索会话标题…"`, `"清除搜索"`, `"新对话"`,
			`"全部"`, `"运行中"`, `"待处理"`, `"没有匹配的会话"`, `"匹配 "`,
			`"消息内容命中 "`, `"全文检索"`, `contentHitCard`, `spanHighlight`,
			`"已连接 · 远程工作区"`, `"设备设置"`, `"待批准"`, `"移除本设备"`,
			`" 失败"`, `item.Preview`, `item.Failed`,
		},
		"view_chat.go": {
			`"返回会话"`, `"看桌面"`, `"桌面"`, `modelPill`, `"发送"`, `"停止"`,
			`canStopTurn`, `stopTurn`, `kit.StopIcon`, `"请在桌面端添加附件"`,
		},
		"view.go": {
			`"选择模型"`, `"仅影响当前会话 · 从下一回合生效"`,
			`"其他模型…（在桌面端 设置 › 模型 添加）"`, `密钥不会下发到手机`,
		},
		"settings.go": {
			`"通用"`, `"模型"`, `"安全"`, `"用量"`,
			`"审批模式由桌面端决定，手机端不能修改。"`, `"远程审批没有「记住允许」"`,
			`"远程工作区 · 只读"`, `"远程用量统计尚未接入，手机端不显示估算数字。"`,
			`"端点与密钥只在桌面端，不会下发到手机。"`,
			`部分模型未配置价格`, `"不是 git 仓库"`, `"顶层目录"`,
			`"远程工作区还没有可统计的用量。"`, `"yy_usage"`, `"yy_ws_tree"`, `"yy_ws_git"`,
		},
	}
	for file, wants := range need {
		src, ok := files[file]
		if !ok {
			t.Errorf("mobile/%s is missing", file)
			continue
		}
		for _, w := range wants {
			if !strings.Contains(src, w) {
				t.Errorf("mobile/%s is missing the prototype contract %s", file, w)
			}
		}
	}
	checkMobileToolWhitelist(t, files["settings.go"])
	for _, bad := range []string{"总是允许", "始终允许", "允许并记住"} {
		if strings.Contains(joined, bad) {
			t.Errorf("mobile/ offers %q; remote approvals never remember an allow", bad)
		}
	}
	// B5b option B: the remote protocol has no upload channel, so the phone
	// composer shows a desktop-only note instead of a plus button.
	if strings.Contains(joined, "plus-btn") {
		t.Error("mobile/ still carries plus-btn; attachments are desktop-only")
	}
}

// mobileToolWhitelistNames reads the literal remoteToolWhitelist slice from
// mobile/settings.go; the archtest stays in the root module while mobile is
// its own module, so the table is compared from source.
func mobileToolWhitelistNames(t *testing.T, src string) []string {
	t.Helper()
	i := strings.Index(src, "var remoteToolWhitelist = []string{")
	if i < 0 {
		t.Fatal("mobile/settings.go has no remoteToolWhitelist table")
	}
	rest := src[i:]
	j := strings.Index(rest, "}")
	if j < 0 {
		t.Fatal("mobile/settings.go remoteToolWhitelist table is not closed")
	}
	var out []string
	for _, m := range regexp.MustCompile(`"([a-z0-9_]+)"`).FindAllStringSubmatch(rest[:j], -1) {
		out = append(out, m[1])
	}
	return out
}

// checkMobileToolWhitelist keeps the phone's security-tab whitelist equal to
// remote.ToolScopes(): a tool added on the desktop without updating the phone
// fails here, and a stale phone entry fails too.
func checkMobileToolWhitelist(t *testing.T, settingsSrc string) {
	t.Helper()
	names := mobileToolWhitelistNames(t, settingsSrc)
	have := map[string]bool{}
	for _, n := range names {
		if have[n] {
			t.Errorf("mobile remoteToolWhitelist repeats %q", n)
		}
		have[n] = true
	}
	scopes := remote.ToolScopes()
	for name := range scopes {
		if !have[name] {
			t.Errorf("mobile/ security settings do not list whitelisted remote tool %q", name)
		}
	}
	for name := range have {
		if _, ok := scopes[name]; !ok {
			t.Errorf("mobile remoteToolWhitelist lists %q, which is not in remote.ToolScopes()", name)
		}
	}
}

// TestMobilePrototypeTestsPresent keeps the behavioural prototype suite in
// place: deleting the tester-driven tests must fail a fast gate too.
func TestMobilePrototypeTestsPresent(t *testing.T) {
	root := repoRoot(t)
	files := mobileGoFiles(t, root, true)
	src, ok := files["ui_proto_test.go"]
	if !ok {
		t.Fatal("mobile/ui_proto_test.go is missing; the prototype contract tests were removed")
	}
	for _, fn := range []string{
		"TestProtoSessionList", "TestProtoSessionSearch", "TestProtoChatDockModelPill",
		"TestProtoModelSheet", "TestProtoSettingsTabs", "TestSplitHighlight",
		"TestProtoSettingsUsage", "TestProtoSettingsWorkspace",
	} {
		if !strings.Contains(src, "func "+fn+"(") {
			t.Errorf("mobile/ui_proto_test.go is missing %s", fn)
		}
	}
}
