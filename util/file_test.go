package util

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileFixes(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !FileExists(file) || !FileExists(dir) {
		t.Fatalf("FileExists failed")
	}
	if IsFile(dir) {
		t.Fatalf("IsFile(dir) must be false")
	}
	if !IsFile(file) {
		t.Fatalf("IsFile(file) must be true")
	}
	if size, err := FileSize(file); err != nil || size != 5 {
		t.Fatalf("FileSize = %d, %v", size, err)
	}
	if _, err := FileSize(filepath.Join(dir, "missing")); err == nil {
		t.Fatalf("FileSize(missing) should error")
	}
	if IsReadable(filepath.Join(dir, "missing")) {
		t.Fatalf("missing file should not be readable")
	}
	if !IsReadable(file) {
		t.Fatalf("existing file should be readable")
	}
	// IsWriteable 不应泄漏 fd：连续多次调用后仍可删除/重命名文件（Windows 下句柄未关闭会失败）。
	for i := 0; i < 20; i++ {
		if !IsWriteable(file) {
			t.Fatalf("existing file should be writable")
		}
	}

	dest := filepath.Join(dir, "dest.txt")
	if err := os.WriteFile(dest, []byte("long-existing-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "src.txt")
	if err := os.WriteFile(src, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := Copy(src, dest); !ok || err != nil {
		t.Fatalf("Copy = %v, %v", ok, err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "hi" {
		t.Fatalf("Copy did not truncate destination: %q", string(b))
	}

	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.Local)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	if ok, err := Touch(file); !ok || err != nil {
		t.Fatalf("Touch = %v, %v", ok, err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().After(old) {
		t.Fatalf("Touch did not update mtime: %v", info.ModTime())
	}
	newFile := filepath.Join(dir, "new.txt")
	if ok, err := Touch(newFile); !ok || err != nil {
		t.Fatalf("Touch new file = %v, %v", ok, err)
	}
	if !FileExists(newFile) {
		t.Fatalf("Touch did not create new file")
	}
	if err := SaveUploadedFile(nil, filepath.Join(dir, "x")); err == nil {
		t.Fatalf("SaveUploadedFile(nil) should error")
	}
}
