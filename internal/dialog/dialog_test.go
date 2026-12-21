package dialog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "测试 01.m4a")
	if err := os.WriteFile(path, []byte{}, 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := validate(path, false); s != path || err != nil {
		t.Fatalf("audio %s %v", s, err)
	}
	if s, err := validate(dir, true); s != dir || err != nil {
		t.Fatalf("directory %s %v", s, err)
	}
	if _, err := validate(path, true); err == nil {
		t.Fatal("file treated as directory")
	}
	if _, err := validate(dir, false); err == nil {
		t.Fatal("directory treated as file")
	}
	if _, err := validate(".", true); err == nil {
		t.Fatal("relative path accepted")
	}
	if pathFromOutput(path+"\r\n") != path {
		t.Fatal("CRLF")
	}
	if pathFromOutput("\n") != "" {
		t.Fatal("cancel")
	}
}
