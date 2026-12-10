package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var staticHeights = []float64{0.4, 1.2, 3.0, 6.0, 1.2}

// runIn запускає утиліту в каталозі dir і повертає код та обидва потоки.
func runIn(t *testing.T, dir string, src *fakeSource, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr, testEnv(src))
	return code, stdout.String(), stderr.String()
}

// statsPart вирізає з консольного виводу частину з результатами аналізу,
// щоб порівнювати її незалежно від режиму та рядків про файли.
func statsPart(out string) string {
	start := strings.Index(out, "Висоти хвиль")
	end := strings.Index(out, "\nJSON-набір")
	if end < 0 {
		end = len(out)
	}
	return out[start:end]
}

// TestOnlineSaveThenOffline — основний сценарій: згенерувати → зберегти →
// новий запуск offline читає типовий dataset.json без виклику генератора.
func TestOnlineSaveThenOffline(t *testing.T) {
	dir := t.TempDir()
	gen := &fakeSource{heights: staticHeights}
	code, online, stderr := runIn(t, dir, gen, "analyze", "--count", "5", "--subject", "Чорне море", "--seed", "42", "--save", "dataset.json")
	if code != exitOK {
		t.Fatalf("online: код %d, stderr: %s", code, stderr)
	}
	if gen.calls != 1 {
		t.Fatalf("online: генератор викликано %d разів", gen.calls)
	}

	offlineSrc := &fakeSource{}
	code, offline, stderr := runIn(t, dir, offlineSrc, "analyze", "--mode", "offline")
	if code != exitOK {
		t.Fatalf("offline: код %d, stderr: %s", code, stderr)
	}
	if offlineSrc.calls != 0 {
		t.Errorf("offline викликав генератор %d разів", offlineSrc.calls)
	}
	if statsPart(online) != statsPart(offline) {
		t.Errorf("результати відрізняються:\nonline:\n%s\noffline:\n%s", statsPart(online), statsPart(offline))
	}
	for _, s := range []string{"Режим: offline (набір dataset.json)", "Seed: 42", "Отримано: 2026-12-10T10:00:00+02:00"} {
		if !strings.Contains(offline, s) {
			t.Errorf("offline-вивід не містить %q", s)
		}
	}
}

// TestOfflineExplicitInputAndReport — явний вхідний файл і HTML-звіт.
func TestOfflineExplicitInputAndReport(t *testing.T) {
	dir := t.TempDir()
	runIn(t, dir, &fakeSource{heights: staticHeights}, "analyze", "--count", "5", "--subject", "A", "--save", "my set.json")
	src := &fakeSource{}
	code, out, stderr := runIn(t, dir, src, "analyze", "--mode", "offline", "--input", "my set.json", "--report", "report-offline.html")
	if code != exitOK || src.calls != 0 {
		t.Fatalf("код %d, викликів %d, stderr: %s", code, src.calls, stderr)
	}
	if !strings.Contains(out, "HTML-звіт створено: report-offline.html") {
		t.Errorf("немає повідомлення про звіт:\n%s", out)
	}
	html, err := os.ReadFile(filepath.Join(dir, "report-offline.html"))
	if err != nil || !bytes.Contains(html, []byte("<strong>11.80</strong>")) {
		t.Errorf("звіт не створено або без фактичних даних: %v", err)
	}
}

// TestOnlineSaveAndReport — обидва файли в одному запуску.
func TestOnlineSaveAndReport(t *testing.T) {
	dir := t.TempDir()
	code, out, stderr := runIn(t, dir, &fakeSource{heights: staticHeights},
		"analyze", "--mode", "online", "--count", "5", "--subject", "A", "--save", "d.json", "--report", "r.html")
	if code != exitOK {
		t.Fatalf("код %d: %s", code, stderr)
	}
	if strings.Index(out, "JSON-набір збережено") > strings.Index(out, "HTML-звіт створено") {
		t.Error("JSON має записуватися першим")
	}
	for _, name := range []string{"d.json", "r.html"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("файл %s не створено", name)
		}
	}
}

// TestCLIErrors — несумісні прапорці, порожні шляхи, невідомий режим: код 2 і жодних файлів.
func TestCLIErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown mode", []string{"--mode", "cloud"}, "невідомий режим"},
		{"offline with count", []string{"--mode", "offline", "--count", "5"}, "заборонено: --count"},
		{"offline with subject", []string{"--mode", "offline", "--subject", "A"}, "--subject"},
		{"offline with seed", []string{"--mode", "offline", "--seed", "42"}, "--seed"},
		{"offline with save", []string{"--mode", "offline", "--save", "x.json"}, "--save"},
		{"online with input", []string{"--count", "5", "--subject", "A", "--input", "x.json"}, "заборонено: --input"},
		{"empty save", []string{"--count", "5", "--subject", "A", "--save", ""}, "--save не може бути порожнім"},
		{"blank report", []string{"--count", "5", "--subject", "A", "--report", "  "}, "--report не може бути порожнім"},
		{"empty input", []string{"--mode", "offline", "--input", ""}, "--input не може бути порожнім"},
		{"same save and report", []string{"--count", "5", "--subject", "A", "--save", "a.out", "--report", "./a.out"}, "той самий файл"},
		{"report equals input", []string{"--mode", "offline", "--input", "d.json", "--report", "d.json"}, "--input"},
		{"positional argument", []string{"--mode", "offline", "extra"}, "зайві аргументи"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			src := &fakeSource{heights: staticHeights}
			code, out, stderr := runIn(t, dir, src, append([]string{"analyze"}, tt.args...)...)
			if code != exitUsage {
				t.Errorf("код %d, want %d", code, exitUsage)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr не містить %q:\n%s", tt.want, stderr)
			}
			if out != "" || src.calls != 0 {
				t.Errorf("stdout=%q, викликів генератора %d", out, src.calls)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("створено файли: %v", entries)
			}
		})
	}
}

// TestOfflineReadErrors — відсутній файл, каталог, пошкоджений JSON: код 1, генератор не викликається.
func TestOfflineReadErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "folder.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"", "absent.json", "folder.json", "broken.json"} {
		args := []string{"analyze", "--mode", "offline"}
		if input != "" {
			args = append(args, "--input", input)
		}
		src := &fakeSource{heights: staticHeights}
		code, out, stderr := runIn(t, dir, src, args...)
		if code != exitData || src.calls != 0 || out != "" {
			t.Errorf("input %q: код %d, викликів %d, stdout %q", input, code, src.calls, out)
		}
		if !strings.Contains(stderr, "помилка читання набору") {
			t.Errorf("input %q: незрозуміла помилка: %s", input, stderr)
		}
	}
}

// TestExistingOutputIsKept — наявний вихідний файл не змінюється, код 1.
func TestExistingOutputIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.html")
	if err := os.WriteFile(path, []byte("попередній вміст"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runIn(t, dir, &fakeSource{heights: staticHeights},
		"analyze", "--count", "5", "--subject", "A", "--report", "report.html")
	if code != exitData {
		t.Errorf("код %d, want %d", code, exitData)
	}
	if strings.Contains(out, "HTML-звіт створено") || !strings.Contains(stderr, "помилка запису HTML") {
		t.Errorf("неправильні повідомлення:\nstdout: %s\nstderr: %s", out, stderr)
	}
	if got, _ := os.ReadFile(path); string(got) != "попередній вміст" {
		t.Errorf("наявний файл змінено: %q", got)
	}
}

// TestJSONSavedButHTMLFailed — JSON збережено, HTML у відсутній каталог: код 1 і повідомлення.
func TestJSONSavedButHTMLFailed(t *testing.T) {
	dir := t.TempDir()
	code, out, stderr := runIn(t, dir, &fakeSource{heights: staticHeights},
		"analyze", "--count", "5", "--subject", "A", "--save", "d.json", "--report", filepath.Join("missing", "r.html"))
	if code != exitData {
		t.Errorf("код %d, want %d", code, exitData)
	}
	if !strings.Contains(out, "JSON-набір збережено: d.json") || !strings.Contains(stderr, "JSON-набір уже створено (d.json)") {
		t.Errorf("немає повідомлення про вже створений JSON:\nstdout: %s\nstderr: %s", out, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "d.json")); err != nil {
		t.Error("JSON не збережено")
	}
}
