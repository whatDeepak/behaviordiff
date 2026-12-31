package sandbox

import (
	"path"
	"testing"
)

// A project is never directly under the root on a real machine, and tools that look at the folder
// above it can behave differently there: shx's pwd leaves out its newline for "/".
func TestTheFolderAboveTheProjectIsNotTheRoot(t *testing.T) {
	if path.Dir(WorkDir) == "/" {
		t.Errorf("WorkDir %s is directly under the root", WorkDir)
	}
}
