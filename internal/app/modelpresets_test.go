package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestModelPresetsAreUsable checks every provider preset names an
// http(s) endpoint, speaks a known API style and has a unique name.
func TestModelPresetsAreUsable(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range modelPresets {
		if !validModelBaseURL(p.Base) {
			t.Errorf("preset %q has an invalid base URL %q", p.Name, p.Base)
		}
		if p.API != "chat" && p.API != "responses" {
			t.Errorf("preset %q has an unknown API style %q", p.Name, p.API)
		}
		if p.Name == "" || seen[p.Name] {
			t.Errorf("preset name %q is empty or repeated", p.Name)
		}
		seen[p.Name] = true
	}
}

// TestProbeModelEndpoint checks the connection test: a 200 model list is
// reported with its count, an error answer names the status and a masked
// message (never the key it echoed), and an empty or non-http address is
// refused before any request.
func TestProbeModelEndpoint(t *testing.T) {
	isolateProfile(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-live" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key sk-abcdefgh12345678"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"a"},{"id":"b"}]}`))
	}))
	defer srv.Close()
	if got := probeModelEndpoint(context.Background(), srv.URL, "sk-live"); !strings.Contains(got, "Connection OK") || !strings.Contains(got, "2") {
		t.Fatalf("ok probe = %q, want a 2-model success line", got)
	}
	if got := probeModelEndpoint(context.Background(), srv.URL, "wrong"); !strings.Contains(got, "HTTP 401") ||
		!strings.Contains(got, "bad key") || strings.Contains(got, "sk-abcdefgh") {
		t.Fatalf("401 probe = %q, want the masked 401 message", got)
	}
	if got := probeModelEndpoint(context.Background(), "", "k"); !strings.Contains(got, "Enter the endpoint address") {
		t.Fatalf("empty base = %q, want the address hint", got)
	}
	if got := probeModelEndpoint(context.Background(), "ftp://example.com", "k"); !strings.Contains(got, "Enter the endpoint address") {
		t.Fatalf("bad scheme = %q, want the address hint", got)
	}
}

// TestModelEditorPresetAndConnection checks a preset chip fills the address
// and API style of the editor, and Test connection reports the endpoint's
// model list on the editor's status line.
func TestModelEditorPresetAndConnection(t *testing.T) {
	a, tt := modelSettingsApp(t)
	st := a.settingsState()
	if err := tt.Click("Add model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("DeepSeek"); err != nil {
		t.Fatalf("no DeepSeek preset chip in the editor: %q", tt.Texts())
	}
	tt.Frame()
	if got := st.eBase.Peek(); got != "https://api.deepseek.com/v1" {
		t.Fatalf("preset filled base = %q, want the DeepSeek address", got)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"a"},{"id":"b"},{"id":"c"}]}`))
	}))
	defer srv.Close()
	st.eBase.Set(srv.URL)
	st.eKey.Set("sk-live")
	tt.Frame()
	if err := tt.Click("Test connection"); err != nil {
		t.Fatalf("no Test connection button: %q", tt.Texts())
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if strings.Contains(st.eTest.Peek(), "Connection OK") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no connection result on the editor: %q", st.eTest.Peek())
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !tt.HasText("Connection OK") {
		t.Fatalf("the editor does not show the connection result: %q", tt.Texts())
	}
}
