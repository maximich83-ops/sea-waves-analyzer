package dataset

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/maximich83-ops/sea-waves-analyzer/analyzer"
)

func fixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/valid.json")
	if err != nil {
		t.Fatal(err)
	}
	// Git у Windows може зберегти файл із CRLF; контракт порівнюємо з LF.
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

func load(raw string) (analyzer.WaveSeries, error) {
	f, err := Decode(strings.NewReader(raw))
	if err != nil {
		return analyzer.WaveSeries{}, err
	}
	return f.Validate()
}

// TestRoundTrip — збереження й повторне читання не змінюють значення,
// порядок, повтори, метадані та результат аналізу.
func TestRoundTrip(t *testing.T) {
	heights := []float64{0.4, 1.2, 3.0, 6.0, 1.2}
	seed := int64(42)
	acquired := time.Date(2026, 12, 10, 10, 0, 0, 0, time.FixedZone("EET", 2*60*60))
	orig := New("Чорне море", heights, &seed, acquired)

	data, err := Encode(orig)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, []byte(fixture(t))) {
		t.Errorf("JSON не збігається з testdata/valid.json:\n%s", data)
	}
	got, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, orig) {
		t.Errorf("метадані або значення змінилися:\n got %+v\nwant %+v", got, orig)
	}
	series, err := got.Validate()
	if err != nil {
		t.Fatal(err)
	}
	direct, _ := analyzer.NewWaveSeries("Чорне море", heights)
	if !reflect.DeepEqual(series.Analyze(), direct.Analyze()) {
		t.Errorf("результат аналізу після читання відрізняється")
	}
}

// TestSeedAbsentVsZero — відсутній seed і seed 0 розрізняються.
func TestSeedAbsentVsZero(t *testing.T) {
	heights := []float64{1, 2, 3, 4, 5}
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	noSeed, _ := Encode(New("A", heights, nil, now))
	if bytes.Contains(noSeed, []byte(`"seed"`)) {
		t.Errorf("без seed поле seed не має з'являтися:\n%s", noSeed)
	}
	zero := int64(0)
	zeroSeed, _ := Encode(New("A", heights, &zero, now))
	f, err := Decode(bytes.NewReader(zeroSeed))
	if err != nil {
		t.Fatal(err)
	}
	if f.Source.Seed == nil || *f.Source.Seed != 0 {
		t.Errorf("seed 0 втрачено: %+v", f.Source.Seed)
	}
}

// TestCountBounds — 5 і 100 значень приймаються, 4 і 101 відхиляються.
func TestCountBounds(t *testing.T) {
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		n      int
		wantOK bool
	}{{4, false}, {5, true}, {100, true}, {101, false}} {
		data, _ := Encode(New("A", make([]float64, tt.n), nil, now))
		_, err := load(string(data))
		if (err == nil) != tt.wantOK {
			t.Errorf("%d значень: err = %v, want ok=%v", tt.n, err, tt.wantOK)
		}
	}
}

// TestInvalid — пошкоджені й некоректні набори відхиляються до аналізу.
func TestInvalid(t *testing.T) {
	valid := fixture(t)
	repl := func(old, new string) string {
		if !strings.Contains(valid, old) {
			t.Fatalf("у фікстурі немає %q", old)
		}
		return strings.Replace(valid, old, new, 1)
	}
	tests := []struct {
		name    string
		raw     string
		wantErr error // nil — достатньо будь-якої помилки
	}{
		{"empty file", "", nil},
		{"broken json", "{", nil},
		{"null document", "null", ErrSchema},
		{"second document", valid + "{}", ErrExtraData},
		{"trailing text", valid + "кінець", ErrExtraData},
		{"unknown field", repl(`"unit": "m",`, `"unit": "m", "extra": 1,`), nil},
		{"too large", strings.Repeat(" ", MaxBytes+1), ErrTooLarge},
		{"wrong value type", repl(`0.4,`, `"0.4",`), nil},
		{"null value", repl(`0.4,`, `null,`), ErrValueMissing},
		{"unsupported schema", repl(`"schemaVersion": 1`, `"schemaVersion": 2`), ErrSchema},
		{"other variant", repl(`"id": 5`, `"id": 4`), ErrVariant},
		{"other unit", repl(`"unit": "m"`, `"unit": "cm"`), ErrUnit},
		{"unknown source", repl(`"type": "generator"`, `"type": "http"`), ErrSource},
		{"bad time", repl(`2026-12-10T10:00:00+02:00`, `учора`), ErrAcquiredAt},
		{"time without zone", repl(`2026-12-10T10:00:00+02:00`, `2026-12-10T10:00:00`), ErrAcquiredAt},
		{"missing count", repl(`"count": 5,`, ``), ErrCountMissing},
		{"count mismatch", repl(`"count": 5`, `"count": 6`), ErrCountMismatch},
		{"blank subject", repl(`"Чорне море"`, `"   "`), analyzer.ErrEmptySeaArea},
		{"height above range", repl(`6,`, `12.5,`), analyzer.ErrHeightOutOfRange},
		{"negative height", repl(`3,`, `-0.1,`), analyzer.ErrHeightOutOfRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(tt.raw)
			if err == nil {
				t.Fatal("некоректний набір прийнято")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// TestTrailingWhitespaceAllowed — пробіли після документа дозволені.
func TestTrailingWhitespaceAllowed(t *testing.T) {
	if _, err := load(fixture(t) + "\n \t\n"); err != nil {
		t.Errorf("пробіли після документа мають прийматися: %v", err)
	}
}
