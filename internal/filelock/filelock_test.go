package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// TestTryRefusesHeldLock checks a second handle cannot take a lock that is
// already held, and can once the first lets go.
func TestTryRefusesHeldLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	a, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := Lock(a); err != nil {
		t.Fatalf("Lock(a): %v", err)
	}
	if err := Try(b); !errors.Is(err, ErrLocked) {
		t.Fatalf("Try(b) = %v, want ErrLocked", err)
	}
	if err := Unlock(a); err != nil {
		t.Fatalf("Unlock(a): %v", err)
	}
	if err := Try(b); err != nil {
		t.Fatalf("Try(b) after unlock: %v", err)
	}
	if err := Unlock(b); err != nil {
		t.Fatalf("Unlock(b): %v", err)
	}
}

// TestWithSerializesGoroutines checks With keeps concurrent callers from
// overlapping inside the critical section.
func TestWithSerializesGoroutines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dir", "x.lock")
	var mu sync.Mutex
	inside := 0
	overlap := false
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := With(path, func() error {
				mu.Lock()
				inside++
				if inside > 1 {
					overlap = true
				}
				mu.Unlock()
				mu.Lock()
				inside--
				mu.Unlock()
				return nil
			}); err != nil {
				t.Errorf("With: %v", err)
			}
		}()
	}
	wg.Wait()
	if overlap {
		t.Errorf("With let two callers in at once")
	}
}
