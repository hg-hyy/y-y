package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"sync"
	"time"

	"golang.org/x/image/draw"

	"yy/internal/desktop"
	"yy/internal/remote"
)

// screenCaptureTimeout bounds one desktop capture from yy_screen: a locked
// desktop or a stuck GDI call must fail the request instead of holding the
// phone's tool call open.
const screenCaptureTimeout = 10 * time.Second

// screenCapMu keeps one capture in flight: if a capture is stuck, the next
// yy_screen fails fast rather than piling up more blocked calls.
var screenCapMu sync.Mutex

// Screen captures the desktop for yy_screen: the whole virtual screen as a
// PNG of at most 200 KB, scaled down when needed. Width/Height are the PNG's
// size and OrigWidth/OrigHeight the screen's, so the caller can map a point
// in the picture back to screen pixels. The capture runs under a timeout so
// a locked or hung desktop answers an error instead of hanging the caller.
func (h *appRemoteHost) Screen(ctx context.Context) (remote.ScreenResult, error) {
	if err := desktopReady(); err != nil {
		return remote.ScreenResult{}, err
	}
	if !screenCapMu.TryLock() {
		return remote.ScreenResult{}, errors.New("another desktop capture is still running")
	}
	type shot struct {
		data []byte
		w, h int
		err  error
	}
	done := make(chan shot, 1)
	// The goroutine owns the guard until the capture really returns, so a
	// timed-out capture that is still stuck blocks later calls instead of
	// piling up more of them.
	go func() {
		defer screenCapMu.Unlock()
		data, w, hh, err := desktop.Screenshot(ctx)
		done <- shot{data, w, hh, err}
	}()
	var r shot
	select {
	case r = <-done:
	case <-time.After(screenCaptureTimeout):
		return remote.ScreenResult{}, errors.New("the desktop did not answer within 10 s (is the screen locked or on the secure desktop?)")
	case <-ctx.Done():
		return remote.ScreenResult{}, ctx.Err()
	}
	if r.err != nil {
		return remote.ScreenResult{}, fmt.Errorf("could not take a desktop screenshot: %w", r.err)
	}
	ow, oh := r.w, r.h
	data, w, hh, err := fitScreenPNG(r.data, r.w, r.h, remoteScreenMaxBytes)
	if err != nil {
		return remote.ScreenResult{}, err
	}
	return remote.ScreenResult{PNG: data, Width: w, Height: hh, OrigWidth: ow, OrigHeight: oh}, nil
}

// remoteScreenMaxEdge is the longest side of a yy_screen picture: a phone
// shows it at a fraction of that, and keeping the PNG small makes the
// capture fast even on very large desktops.
const remoteScreenMaxEdge = 1280

// fitScreenPNG returns PNG data of at most maxBytes, scaling the picture down
// when it is larger; w and h are the returned picture's size. The first try
// scales to the edge cap (and, for a very large PNG, by the byte ratio), so
// a 4K desktop finishes in a couple of encodes instead of many.
func fitScreenPNG(data []byte, w, h, maxBytes int) ([]byte, int, int, error) {
	if len(data) == 0 {
		return nil, 0, 0, errors.New("the desktop returned an empty screenshot")
	}
	if maxBytes <= 0 {
		maxBytes = remoteScreenMaxBytes
	}
	if len(data) <= maxBytes && w <= remoteScreenMaxEdge && h <= remoteScreenMaxEdge {
		return data, w, h, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	ow, oh := b.Dx(), b.Dy()
	scale := 1.0
	if edge := max(ow, oh); edge > remoteScreenMaxEdge {
		scale = float64(remoteScreenMaxEdge) / float64(edge)
	}
	if len(data) > maxBytes {
		if s := math.Sqrt(float64(maxBytes) / float64(len(data))); s < scale {
			scale = s
		}
	}
	if scale >= 1 {
		scale = 0.9
	}
	for i := 0; i < 8; i++ {
		nw, nh := int(float64(ow)*scale), int(float64(oh)*scale)
		if nw < 160 || nh < 120 {
			break
		}
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			return nil, 0, 0, err
		}
		if buf.Len() <= maxBytes {
			return buf.Bytes(), nw, nh, nil
		}
		scale *= 0.8
	}
	return nil, 0, 0, fmt.Errorf("the screenshot is larger than %d KB even after scaling down", maxBytes/1024)
}
