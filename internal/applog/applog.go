// Package applog writes yy's runtime log: %USERPROFILE%\.yy\logs\yy.log.
// It keeps what the window cannot show once it is closed — a crash, a failed
// start, a turn the model refused, a setting that did not save — so a problem
// can be looked at afterwards. It never holds prompts or message text.
package applog

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"yy/internal/yyhome"
)

const (
	// FileName is the log file's name under logs/.
	FileName = "yy.log"
	// defaultMaxBytes is the size yy.log may reach before it is moved to
	// yy.log.1 and a fresh file is started.
	defaultMaxBytes = 1 << 20
)

var (
	mu       sync.Mutex
	file     *os.File
	size     int64
	path     string
	maxBytes = int64(defaultMaxBytes)
)

// Init opens the log file under the person's yy folder, creating logs/ when
// missing. Calling it again keeps the file already open. On error the log
// stays off: Printf drops lines rather than failing the app.
func Init() error {
	dir, err := yyhome.ResolveDir("logs")
	if err != nil {
		return err
	}
	p := filepath.Join(dir, FileName)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	var sz int64
	if info, err := f.Stat(); err == nil {
		sz = info.Size()
	}
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = f.Close()
		return nil
	}
	file, size, path = f, sz, p
	return nil
}

// Close closes the log file. A later Printf is dropped.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Close()
		file = nil
	}
}

// Printf writes one timestamped line. A call before Init or after Close is
// dropped.
func Printf(format string, args ...any) {
	line := time.Now().Format("2006-01-02 15:04:05.000") + " " + fmt.Sprintf(format, args...) + "\n"
	mu.Lock()
	defer mu.Unlock()
	if file == nil {
		return
	}
	if size+int64(len(line)) > maxBytes {
		rotateLocked()
		if file == nil {
			return
		}
	}
	n, _ := file.WriteString(line)
	size += int64(n)
}

// rotateLocked moves yy.log to yy.log.1 and opens a fresh yy.log. When the
// old file cannot be moved it keeps being appended to: a full log beats no
// log.
func rotateLocked() {
	_ = file.Close()
	file = nil
	backup := path + ".1"
	_ = os.Remove(backup)
	if err := os.Rename(path, backup); err == nil {
		size = 0
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	file = f
}
