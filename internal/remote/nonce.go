package remote

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

const nonceBucketLimit = 20000

// checkDeviceReplay validates the timestamp and nonce headers against one
// device's own nonce bucket, so one noisy device cannot exhaust another
// device's replay window.
func (s *Server) checkDeviceReplay(r *http.Request, devID string) bool {
	ts := strings.TrimSpace(r.Header.Get("X-YY-Time"))
	nonce := strings.TrimSpace(r.Header.Get("X-YY-Nonce"))
	if ts == "" || nonce == "" || len(nonce) > 128 {
		return false
	}
	var unix int64
	if _, err := fmt.Sscanf(ts, "%d", &unix); err != nil {
		return false
	}
	now := s.opts.Now()
	delta := now.Sub(time.Unix(unix, 0))
	if delta < -60*time.Second || delta > 60*time.Second {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Sub(s.nonceSweep) >= time.Minute {
		for id, bucket := range s.nonces {
			for k, exp := range bucket {
				if now.After(exp) {
					delete(bucket, k)
				}
			}
			if len(bucket) == 0 {
				delete(s.nonces, id)
			}
		}
		s.nonceSweep = now
	}
	bucket := s.nonces[devID]
	if bucket == nil {
		bucket = make(map[string]time.Time)
		s.nonces[devID] = bucket
	}
	if _, seen := bucket[nonce]; seen {
		return false
	}
	if len(bucket) >= nonceBucketLimit {
		return false
	}
	bucket[nonce] = now.Add(2 * time.Minute)
	return true
}
