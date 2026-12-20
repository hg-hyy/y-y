package platform

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// Speech is a reading aloud in progress: the speech process and a channel
// closed when it ends.
type Speech struct {
	cmd  *exec.Cmd
	done chan struct{}
	once sync.Once
}

// Speak starts reading text aloud with the system's speech engine and
// returns a handle to it. On Windows it uses System.Speech through
// PowerShell, with the text on stdin so no quoting touches it; on macOS
// `say`; on Linux `spd-say` or `espeak`.
func Speak(text string) (*Speech, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("there is nothing to read aloud")
	}
	name, args, stdin := speakCommand(text)
	if name == "" {
		return nil, errors.New("no speech command is available on this computer")
	}
	cmd := exec.Command(name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	sp := &Speech{cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(sp.done)
	}()
	return sp, nil
}

// Done is closed when the reading ends or is stopped.
func (s *Speech) Done() <-chan struct{} { return s.done }

// Stop ends the reading now; it is safe to call more than once.
func (s *Speech) Stop() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
	})
}

// SpeakFunc starts reading text aloud and returns a function that stops it
// and a channel closed when the reading ends, for the window's speaker.
func SpeakFunc(text string) (func(), <-chan struct{}, error) {
	sp, err := Speak(text)
	if err != nil {
		return nil, nil, err
	}
	return sp.Stop, sp.Done(), nil
}

// speakCommand is the command that reads text aloud on this system: the
// program, its arguments, and what to write to its stdin (empty when the
// text is passed as an argument).
func speakCommand(text string) (name string, args []string, stdin string) {
	switch runtime.GOOS {
	case "windows":
		// The text arrives on stdin as UTF-8. [Console]::In would decode it
		// with the console's ANSI code page (GBK on a Chinese Windows), which
		// turns Chinese into mojibake the speech engine reads as gibberish;
		// reading the raw stream and decoding UTF-8 ourselves keeps it
		// intact. A Chinese text picks an installed zh voice and anything
		// else an en voice, falling back to the default voice.
		const script = `Add-Type -AssemblyName System.Speech; ` +
			`$ms = New-Object System.IO.MemoryStream; ` +
			`[Console]::OpenStandardInput().CopyTo($ms); ` +
			`$t = [System.Text.Encoding]::UTF8.GetString($ms.ToArray()); ` +
			`$s = New-Object System.Speech.Synthesis.SpeechSynthesizer; ` +
			`$want = if ($t -match '[\u3400-\u9fff]') { 'zh' } else { 'en' }; ` +
			`foreach ($v in $s.GetInstalledVoices()) { if ($v.Enabled -and $v.VoiceInfo.Culture.Name.ToLower().StartsWith($want)) { try { $s.SelectVoice($v.VoiceInfo.Name); break } catch {} } }; ` +
			`$s.Speak($t)`
		return "powershell", []string{"-NoProfile", "-NonInteractive", "-Command", script}, text
	case "darwin":
		return "say", []string{text}, ""
	default:
		if p, err := exec.LookPath("spd-say"); err == nil {
			return p, []string{"--wait", text}, ""
		}
		if p, err := exec.LookPath("espeak-ng"); err == nil {
			return p, []string{"--stdin"}, text
		}
		if p, err := exec.LookPath("espeak"); err == nil {
			return p, []string{"--stdin"}, text
		}
		return "", nil, ""
	}
}
