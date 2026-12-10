// Package dataset описує JSON-контракт збереженого набору висот хвиль,
// його кодування, строге читання та перевірку перед аналізом.
// Пакет не працює з файловою системою напряму й не завершує процес.
package dataset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/maximich83-ops/sea-waves-analyzer/analyzer"
)

// Значення контракту, які перевіряє завантажувач.
const (
	SchemaVersion = 1               // підтримувана версія схеми
	VariantID     = 5               // номер наскрізного варіанта
	VariantName   = "Морські хвилі" // назва варіанта
	Unit          = "m"             // одиниця вимірювання висот
	SourceType    = "generator"     // походження: навчальний генератор
	SourcePackage = "waves"         // пакет-генератор
	MaxBytes      = 1 << 20         // межа читання: 1 MiB
)

// Помилки контракту. Їх можна розпізнати через errors.Is.
var (
	ErrTooLarge      = errors.New("набір перевищує 1 MiB")
	ErrExtraData     = errors.New("після JSON-документа дозволено лише пробіли")
	ErrSchema        = errors.New("непідтримувана версія схеми")
	ErrVariant       = errors.New("набір належить іншому варіанту")
	ErrUnit          = errors.New("непідтримувана одиниця вимірювання")
	ErrSource        = errors.New("невідоме походження набору")
	ErrAcquiredAt    = errors.New("час отримання має відповідати RFC 3339 із часовим поясом")
	ErrCountMissing  = errors.New("поле count обов'язкове")
	ErrCountMismatch = errors.New("count не збігається з кількістю значень")
	ErrValueMissing  = errors.New("значення висоти відсутнє або null")
)

// Variant — ідентифікатор наскрізного варіанта.
type Variant struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Source — походження набору. Seed — вказівник, щоб розрізнити
// відсутній seed і явно використане значення 0.
type Source struct {
	Type    string `json:"type"`
	Package string `json:"package"`
	Seed    *int64 `json:"seed,omitempty"`
}

// File — JSON-документ із первинними даними. Обчислені показники
// навмисно не зберігаються: після читання їх рахують заново.
type File struct {
	SchemaVersion int        `json:"schemaVersion"`
	Variant       Variant    `json:"variant"`
	Subject       string     `json:"subject"`
	Unit          string     `json:"unit"`
	Source        Source     `json:"source"`
	AcquiredAt    string     `json:"acquiredAt"`
	Count         *int       `json:"count"`
	Values        []*float64 `json:"values"`
}

// New створює документ для щойно згенерованого набору.
// acquiredAt — момент отримання даних від генератора.
func New(subject string, heights []float64, seed *int64, acquiredAt time.Time) File {
	values := make([]*float64, len(heights))
	for i := range heights {
		v := heights[i]
		values[i] = &v
	}
	count := len(heights)
	var seedCopy *int64
	if seed != nil {
		s := *seed
		seedCopy = &s
	}
	return File{
		SchemaVersion: SchemaVersion,
		Variant:       Variant{ID: VariantID, Name: VariantName},
		Subject:       subject,
		Unit:          Unit,
		Source:        Source{Type: SourceType, Package: SourcePackage, Seed: seedCopy},
		AcquiredAt:    acquiredAt.Format(time.RFC3339),
		Count:         &count,
		Values:        values,
	}
}

// Encode повертає JSON із відступами та завершальним переведенням рядка.
func Encode(f File) ([]byte, error) {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("кодування JSON: %w", err)
	}
	return append(data, '\n'), nil
}

// Decode читає рівно один JSON-документ не більше MaxBytes байтів.
// Невідомі поля, другий документ і сторонній текст відхиляються.
// Предметну перевірку виконує Validate.
func Decode(r io.Reader) (File, error) {
	var f File
	raw, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return f, fmt.Errorf("читання: %w", err)
	}
	if len(raw) > MaxBytes {
		return f, ErrTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return File{}, fmt.Errorf("декодування JSON: %w", err)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return File{}, ErrExtraData
	}
	return f, nil
}

// Validate перевіряє метадані контракту й застосовує ті самі предметні
// правила, що й до даних генератора (analyzer.NewWaveSeries).
func (f File) Validate() (analyzer.WaveSeries, error) {
	if f.SchemaVersion != SchemaVersion {
		return analyzer.WaveSeries{}, fmt.Errorf("%w: %d (очікується %d)", ErrSchema, f.SchemaVersion, SchemaVersion)
	}
	if f.Variant.ID != VariantID {
		return analyzer.WaveSeries{}, fmt.Errorf("%w: %d (очікується %d)", ErrVariant, f.Variant.ID, VariantID)
	}
	if f.Unit != Unit {
		return analyzer.WaveSeries{}, fmt.Errorf("%w: %q (очікується %q)", ErrUnit, f.Unit, Unit)
	}
	if f.Source.Type != SourceType || f.Source.Package != SourcePackage {
		return analyzer.WaveSeries{}, fmt.Errorf("%w: %q/%q", ErrSource, f.Source.Type, f.Source.Package)
	}
	if _, err := f.AcquiredTime(); err != nil {
		return analyzer.WaveSeries{}, err
	}
	if f.Count == nil {
		return analyzer.WaveSeries{}, ErrCountMissing
	}
	if *f.Count != len(f.Values) {
		return analyzer.WaveSeries{}, fmt.Errorf("%w: count=%d, значень %d", ErrCountMismatch, *f.Count, len(f.Values))
	}
	heights := make([]float64, len(f.Values))
	for i, v := range f.Values {
		if v == nil {
			return analyzer.WaveSeries{}, fmt.Errorf("%w: позиція %d", ErrValueMissing, i+1)
		}
		heights[i] = *v
	}
	return analyzer.NewWaveSeries(f.Subject, heights)
}

// AcquiredTime повертає розібраний час отримання набору.
func (f File) AcquiredTime() (time.Time, error) {
	t, err := time.Parse(time.RFC3339, f.AcquiredAt)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %q", ErrAcquiredAt, f.AcquiredAt)
	}
	return t, nil
}
