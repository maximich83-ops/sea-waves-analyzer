package fileio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteNewCreatesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	if err := WriteNew(path, []byte("дані")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "дані" {
		t.Fatalf("вміст = %q, %v", got, err)
	}
}

// TestWriteNewKeepsExisting — наявний файл не замінюється, байти не змінюються.
func TestWriteNewKeepsExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.html")
	if err := os.WriteFile(path, []byte("попередній вміст"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteNew(path, []byte("новий")); err == nil {
		t.Fatal("перезапис дозволено")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "попередній вміст" {
		t.Errorf("файл пошкоджено: %q", got)
	}
}

// TestWriteNewMissingParent — відсутній каталог не створюється неявно.
func TestWriteNewMissingParent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing", "out.html")
	if err := WriteNew(path, []byte("x")); err == nil {
		t.Fatal("помилку шляху пропущено")
	}
	if _, err := os.Stat(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Error("батьківський каталог створено неявно")
	}
}

func TestReadDatasetErrors(t *testing.T) {
	dir := t.TempDir()
	tests := map[string]string{
		"missing file":      filepath.Join(dir, "absent.json"),
		"directory as file": dir,
	}
	for name, path := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadDataset(path); err == nil {
				t.Fatal("помилку читання пропущено")
			}
		})
	}
}
