// Package htmlreport готує модель представлення й формує самодостатній
// HTML-звіт через html/template. Пакет нічого не обчислює з предметної
// статистики: він отримує готовий analyzer.Report і лише форматує значення.
package htmlreport

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"strconv"
	"time"

	"github.com/maximich83-ops/sea-waves-analyzer/analyzer"
	"github.com/maximich83-ops/sea-waves-analyzer/dataset"
)

// DefaultTemplate — довірений шаблон звіту, вбудований у виконуваний файл
// під час компіляції директивою go:embed із файла report.tmpl.html.
//
//go:embed report.tmpl.html
var DefaultTemplate string

// Режими поточного запуску.
const (
	ModeOnline  = "online"
	ModeOffline = "offline"
)

// View — модель представлення: лише готові до показу значення.
type View struct {
	Title       string
	VariantID   int
	VariantName string
	Subject     string
	Origin      string
	Seed        string
	Mode        string
	ModeNote    string
	AcquiredAt  Moment
	GeneratedAt Moment
	Unit        string

	Count int
	Sum   string
	Min   string
	Max   string
	Mean  string

	Categories     []CategoryRow
	Values         []ValueRow
	Repeats        []RepeatRow
	TotalPairs     int
	DangerousCount int

	Limit *LimitView
}

// Moment — час у машинному (RFC 3339) і зручному для людини вигляді.
type Moment struct {
	RFC3339 string
	Human   string
}

// CategoryRow — рядок таблиці категорій.
type CategoryRow struct {
	Name      string
	Range     string
	Count     int
	Dangerous bool
}

// ValueRow — одне вихідне значення з позицією та категорією.
type ValueRow struct {
	Position  int
	Height    string
	Category  string
	Dangerous bool
}

// RepeatRow — повторюване значення та його частота.
type RepeatRow struct {
	Height      string
	Occurrences int
	Pairs       int
}

// LimitView — результат спеціальної перевірки варіанта (--limit).
type LimitView struct {
	Value    string
	Found    bool
	Position int
}

// Options — параметри запуску, що впливають на представлення.
type Options struct {
	Mode        string
	GeneratedAt time.Time
	Limit       *float64
}

// Build створює модель представлення з первинного документа й результату аналізу.
// Округлення виконується тут і лише для показу: висоти — 1 знак, показники — 2 знаки,
// так само як у консольному виводі.
func Build(f dataset.File, r analyzer.Report, series analyzer.WaveSeries, opts Options) (View, error) {
	acquired, err := f.AcquiredTime()
	if err != nil {
		return View{}, err
	}
	v := View{
		Title:       "Аналіз висот морських хвиль",
		VariantID:   f.Variant.ID,
		VariantName: f.Variant.Name,
		Subject:     r.SeaArea,
		Origin:      "навчальний генератор " + f.Source.Package,
		Seed:        "не задано",
		Mode:        opts.Mode,
		AcquiredAt:  moment(acquired),
		GeneratedAt: moment(opts.GeneratedAt),
		Unit:        "м",
		Count:       r.Stats.Count,
		Sum:         fixed2(r.Stats.Sum),
		Min:         fixed2(r.Stats.Min),
		Max:         fixed2(r.Stats.Max),
		Mean:        fixed2(r.Stats.Mean),
		TotalPairs:  r.TotalPairs(),
	}
	if f.Source.Seed != nil {
		v.Seed = strconv.FormatInt(*f.Source.Seed, 10)
	}
	switch opts.Mode {
	case ModeOnline:
		v.ModeNote = "дані щойно отримано від генератора"
	case ModeOffline:
		v.ModeNote = "дані прочитано зі збереженого JSON-файла, генератор не викликався"
	default:
		return View{}, fmt.Errorf("невідомий режим %q", opts.Mode)
	}
	for _, cc := range r.Categories {
		row := CategoryRow{Name: cc.Category.String(), Range: cc.Category.Range(), Count: cc.Count,
			Dangerous: cc.Category == analyzer.Dangerous}
		if row.Dangerous {
			v.DangerousCount = cc.Count
		}
		v.Categories = append(v.Categories, row)
	}
	for i, h := range r.Heights {
		c := analyzer.Classify(h)
		v.Values = append(v.Values, ValueRow{Position: i + 1, Height: fixed1(h),
			Category: c.String(), Dangerous: c == analyzer.Dangerous})
	}
	for _, rep := range r.Repeats {
		v.Repeats = append(v.Repeats, RepeatRow{Height: fixed1(rep.Height),
			Occurrences: rep.Occurrences, Pairs: rep.Pairs()})
	}
	if opts.Limit != nil {
		pos, ok := series.FirstAbove(*opts.Limit)
		v.Limit = &LimitView{Value: fixed1(*opts.Limit), Found: ok, Position: pos}
	}
	return v, nil
}

// Render виконує шаблон source для моделі v і повертає готовий HTML.
// Результат формується в буфері: при помилці розбору чи виконання
// повертається nil, тож неповний документ не потрапляє у файл.
func Render(source string, v View) ([]byte, error) {
	tmpl, err := template.New("report").Option("missingkey=error").Parse(source)
	if err != nil {
		return nil, fmt.Errorf("розбір шаблону: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, v); err != nil {
		return nil, fmt.Errorf("виконання шаблону: %w", err)
	}
	return buf.Bytes(), nil
}

func fixed1(x float64) string { return strconv.FormatFloat(x, 'f', 1, 64) }
func fixed2(x float64) string { return strconv.FormatFloat(x, 'f', 2, 64) }

func moment(t time.Time) Moment {
	return Moment{RFC3339: t.Format(time.RFC3339), Human: t.Format("02.01.2006 15:04:05 (UTC-07:00)")}
}
