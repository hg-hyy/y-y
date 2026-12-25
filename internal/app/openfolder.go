// Opening a folder in the system's file manager: a folder link clicked in a
// reply or an artifact card's Open folder menu pops the system's file manager
// window at that folder.
package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// openFolderInOS opens dir in the system's file manager: Explorer on
// Windows, Finder on macOS, the desktop's default on other systems. The
// command is started and left to its own window; a launcher that cannot
// start is reported as an error.
func openFolderInOS(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// The window belongs to the system's file manager: yy neither waits
	// for it nor keeps the process handle.
	_ = cmd.Process.Release()
	return nil
}

// openFolderExternally pops the system's file manager window at dir, or
// says why it cannot: only an existing folder opens. The launcher is a hook
// so a test sees which folder was handed over without opening a window.
func (a *app) openFolderExternally(dir string) {
	dir = filepath.Clean(dir)
	if dir == "" || dir == "." {
		return
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		if a.c != nil {
			a.c.Toast(tr("Could not open the folder: ", "无法打开文件夹：") + dir)
		}
		return
	}
	open := a.openFolder
	if open == nil {
		open = openFolderInOS
	}
	if err := open(dir); err != nil && a.c != nil {
		a.c.Toast(tr("Could not open the folder: ", "无法打开文件夹：") + err.Error())
	}
}
