package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/maximich83-ops/sea-waves-analyzer/dataset"
)

// compactFixture повертає коректний набір одним рядком без відступів.
func compactFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("dataset", "testdata", "valid.json"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestRepackPreservesFields — repack переписує набір з відступом у 2 пробіли,
// а всі поля, порядок і повтори значень лишаються тими самими.
func TestRepackPreservesFields(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "WAVES.json")
	out := filepath.Join(dir, "PRETTY.json")
	if err := os.WriteFile(in, compactFixture(t), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"repack", "--input", in, "--output", out}, &stdout, &stderr, testEnv(&fakeSource{}))
	if code != exitOK {
		t.Fatalf("код %d, stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Набір перепаковано") {
		t.Errorf("немає повідомлення: %s", stdout.String())
	}

	pretty, _ := os.ReadFile(out)
	if !bytes.Contains(pretty, []byte("\n  \"schemaVersion\": 1,\n")) ||
		!bytes.Contains(pretty, []byte("\n    \"seed\": 42\n")) {
		t.Errorf("відступ не два пробіли:\n%s", pretty)
	}
	readBack := func(p string) dataset.File {
		raw, _ := os.ReadFile(p)
		f, err := dataset.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	if !reflect.DeepEqual(readBack(in), readBack(out)) {
		t.Error("поля після repack змінилися")
	}
	if !strings.Contains(string(pretty), `"acquiredAt": "2026-12-10T10:00:00+02:00"`) {
		t.Error("час отримання не збережено")
	}
}

// TestRepackErrors — помилки виклику (2) і даних/файлів (1); вихідний файл не створюється.
func TestRepackErrors(t *testing.T) {
	dir := t.TempDir()
	valid := filepath.Join(dir, "valid.json")
	broken := filepath.Join(dir, "broken.json")
	existing := filepath.Join(dir, "existing.json")
	for path, content := range map[string][]byte{
		valid:    compactFixture(t),
		broken:   []byte(`{"schemaVersion": 1`),
		existing: []byte("старий вміст"),
	} {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out.json")

	tests := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"missing both", nil, exitUsage, "--input, --output"},
		{"missing output", []string{"--input", valid}, exitUsage, "--output"},
		{"blank output", []string{"--input", valid, "--output", " "}, exitUsage, "порожнім"},
		{"same path", []string{"--input", valid, "--output", valid}, exitUsage, "збігатися"},
		{"extra argument", []string{"--input", valid, "--output", out, "x"}, exitUsage, "зайві"},
		{"missing input file", []string{"--input", filepath.Join(dir, "absent.json"), "--output", out}, exitData, "помилка читання"},
		{"broken json", []string{"--input", broken, "--output", out}, exitData, "помилка читання"},
		{"output exists", []string{"--input", valid, "--output", existing}, exitData, "помилка запису"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(append([]string{"repack"}, tt.args...), &stdout, &stderr, testEnv(&fakeSource{}))
			if code != tt.wantCode || !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("код %d (want %d), stderr: %s", code, tt.wantCode, stderr.String())
			}
			if _, err := os.Stat(out); err == nil {
				t.Error("вихідний файл створено попри помилку")
			}
		})
	}
	if got, _ := os.ReadFile(existing); string(got) != "старий вміст" {
		t.Error("наявний файл змінено")
	}
}
