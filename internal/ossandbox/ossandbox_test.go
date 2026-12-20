package ossandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestCheckWritableRefusesProtectedFolders checks the guard refuses volume
// roots and folders that contain the home folder or yy's own folders, while
// the default workspace and an ordinary project folder pass.
func TestCheckWritableRefusesProtectedFolders(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home folder")
	}
	refused := []string{
		home,
		filepath.Join(home, ".yy"),
		filepath.Dir(home),
		filepath.VolumeName(home) + string(filepath.Separator),
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		refused = append(refused, local, filepath.Join(local, "yy"))
	}
	for _, dir := range refused {
		if err := checkWritable([]string{dir}); !errors.Is(err, ErrProtectedWritable) {
			t.Errorf("checkWritable(%s) = %v, want ErrProtectedWritable", dir, err)
		}
	}
	allowed := []string{
		filepath.Join(home, ".yy", "workspace"),
		filepath.Join(home, "projects", "app"),
		t.TempDir(),
	}
	for _, dir := range allowed {
		if err := checkWritable([]string{dir}); err != nil {
			t.Errorf("checkWritable(%s) = %v, want nil", dir, err)
		}
	}
}
