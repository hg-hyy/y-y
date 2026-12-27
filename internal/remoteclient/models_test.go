package remoteclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestModelsListAndPick checks yy_llm_list and yy_llm_pick reach the host
// and decode its answers.
func TestModelsListAndPick(t *testing.T) {
	s, _ := startServer(t, nil)
	c := pairTestClient(t, s)
	ctx := context.Background()
	list, err := c.ListModels(ctx, "s1")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if list.Current != "m1" || len(list.Models) != 2 || list.Models[0].Name != "Fast" || !list.Models[0].Active {
		t.Fatalf("models = %+v", list)
	}
	label, err := c.PickModel(ctx, "s1", "m2")
	if err != nil {
		t.Fatalf("PickModel: %v", err)
	}
	if label != "Smart" {
		t.Fatalf("PickModel label = %q, want Smart", label)
	}
	if _, err := c.PickModel(ctx, "s1", "nope"); err == nil {
		t.Fatal("PickModel accepted an unknown model")
	}
}

// TestPairErrorClassification checks the desktop's pairing failures map to
// the sentinel errors the phone explains to the person.
func TestPairErrorClassification(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{http.StatusTooManyRequests, `{"error":"too many wrong codes: pairing is locked for a while"}`, ErrPairLocked},
		{http.StatusConflict, `{"error":"another pairing is in progress"}`, ErrPairBusy},
		{http.StatusForbidden, `{"error":"wrong pairing code"}`, ErrPairBadCode},
		{http.StatusForbidden, `{"error":"the pairing code expired or was already used"}`, ErrPairExpired},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		c, err := New(Options{BaseURL: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		_, perr := c.Pair(context.Background(), "123456", "phone", "android")
		srv.Close()
		if !errors.Is(perr, tc.want) {
			t.Errorf("status %d body %s: err = %v, want %v", tc.status, tc.body, perr, tc.want)
		}
	}
	// A full device list is a conflict too, but not a pairing in progress.
	if err := pairError(http.StatusConflict, []byte(`{"error":"too many paired devices"}`)); errors.Is(err, ErrPairBusy) {
		t.Errorf("device limit classified as busy: %v", err)
	}
}
