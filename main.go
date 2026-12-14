// sea-waves-analyzer — CLI-утиліта аналізу висот морських хвиль
// (варіант 5 «Морські хвилі»).
//
// main.go відповідає лише за: вибір підкоманди, читання прапорців,
// виклик генератора й предметного пакета, виведення та код завершення.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/waves"
	"github.com/maximich83-ops/sea-waves-analyzer/analyzer"
	"github.com/maximich83-ops/sea-waves-analyzer/dataset"
	"github.com/maximich83-ops/sea-waves-analyzer/fileio"
	"github.com/maximich83-ops/sea-waves-analyzer/htmlreport"
)

const (
	programName = "sea-waves-analyzer"
	version     = "0.4.0"
	variantInfo = "Варіант 5 «Морські хвилі»"
)

// Коди завершення утиліти.
const (
	exitOK    = 0 // успіх
	exitData  = 1 // помилка генератора, читання, даних, шаблону або запису
	exitUsage = 2 // помилка виклику або аргументів
)

// waveSource — мале джерело даних. У програмі це пакет waves,
// у тестах — статична реалізація без випадковості.
type waveSource interface {
	Generate(count int, seaArea string) ([]float64, error)
	GenerateWithSeed(count int, seaArea string, seed int64) ([]float64, error)
}

// wavesPackage адаптує функції пакета waves до інтерфейсу waveSource.
type wavesPackage struct{}

func (wavesPackage) Generate(count int, seaArea string) ([]float64, error) {
	return waves.Generate(count, seaArea)
}

func (wavesPackage) GenerateWithSeed(count int, seaArea string, seed int64) ([]float64, error) {
	return waves.GenerateWithSeed(count, seaArea, seed)
}

// env — зовнішні залежності запуску: джерело даних і годинник.
// У тестах їх замінюють статичною реалізацією та фіксованим часом.
type env struct {
	src waveSource
	now func() time.Time
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, env{src: wavesPackage{}, now: time.Now}))
}

// run виконує програму й повертає код завершення.
// Потоки та залежності передаються ззовні, тому run можна тестувати.
func run(args []string, stdout, stderr io.Writer, e env) int {
	// go run . -- analyze ... передає "--" програмі; зібраний файл — ні.
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "помилка: не вказано підкоманду")
		printUsage(stderr)
		return exitUsage
	}

	switch args[0] {
	case "analyze":
		return runAnalyze(args[1:], stdout, stderr, e)
	case "repack":
		return runRepack(args[1:], stdout, stderr)
	case "help", "-h", "-help", "--help":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "помилка: help не приймає аргументів: %q\n", args[1:])
			return exitUsage
		}
		printUsage(stdout)
		return exitOK
	case "version":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "помилка: version не приймає аргументів: %q\n", args[1:])
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s %s (%s)\n", programName, version, variantInfo)
		return exitOK
	default:
		fmt.Fprintf(stderr, "помилка: невідома підкоманда %q\n", args[0])
		printUsage(stderr)
		return exitUsage
	}
}

// Режими джерела даних.
const (
	modeOnline     = htmlreport.ModeOnline
	modeOffline    = htmlreport.ModeOffline
	defaultDataset = "dataset.json"
)

// analyzeOptions — перевірені параметри підкоманди analyze.
type analyzeOptions struct {
	mode     string
	count    int
	seaArea  string
	seed     int64
	useSeed  bool
	limit    float64
	useLimit bool
	gt       float64
	useGT    bool
	save     string // шлях нового JSON-файла ("" — не зберігати)
	input    string // шлях вхідного JSON (лише offline)
	report   string // шлях нового HTML-файла ("" — не створювати)
}

// Прапорці, заборонені в кожному режимі: перевіряється сам факт передавання.
var forbiddenFlags = map[string][]string{
	modeOnline:  {"input"},
	modeOffline: {"count", "subject", "seed", "save"},
}

// parseAnalyzeArgs читає й перевіряє прапорці analyze.
// Повертає flag.ErrHelp, якщо користувач запросив довідку.
func parseAnalyzeArgs(args []string) (analyzeOptions, error) {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // повідомлення формуємо самі
	mode := fs.String("mode", modeOnline, "джерело даних: online або offline")
	count := fs.Int("count", 0, "кількість значень (5–100), обов'язковий в online")
	subject := fs.String("subject", "", "назва морської акваторії, обов'язковий в online")
	seed := fs.Int64("seed", 0, "фіксований seed для відтворюваної генерації")
	limit := fs.Float64("limit", 0, "порогова висота для пошуку першої вищої хвилі, м")
	gt := fs.Float64("gt", 0, "мінімальна висота для фільтрації хвиль, м")
	save := fs.String("save", "", "шлях нового JSON-файла (online)")
	input := fs.String("input", defaultDataset, "шлях JSON-набору (offline)")
	report := fs.String("report", "", "шлях нового HTML-звіту")

	if err := fs.Parse(args); err != nil {
		return analyzeOptions{}, err
	}
	if fs.NArg() > 0 {
		return analyzeOptions{}, fmt.Errorf("зайві аргументи: %q", fs.Args())
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	if *mode != modeOnline && *mode != modeOffline {
		return analyzeOptions{}, fmt.Errorf("невідомий режим %q (дозволено online або offline)", *mode)
	}
	var forbidden []string
	for _, name := range forbiddenFlags[*mode] {
		if set[name] {
			forbidden = append(forbidden, "--"+name)
		}
	}
	if len(forbidden) > 0 {
		return analyzeOptions{}, fmt.Errorf("у режимі %s заборонено: %s", *mode, strings.Join(forbidden, ", "))
	}
	for _, name := range []string{"save", "input", "report"} {
		if set[name] && strings.TrimSpace(fs.Lookup(name).Value.String()) == "" {
			return analyzeOptions{}, fmt.Errorf("шлях --%s не може бути порожнім", name)
		}
	}

	opts := analyzeOptions{
		mode: *mode, seed: *seed, useSeed: set["seed"],
		limit: *limit, useLimit: set["limit"],
		gt: *gt, useGT: set["gt"],
		save: *save, report: *report,
	}
	if set["limit"] {
		if err := analyzer.ValidateLimit(*limit); err != nil {
			return analyzeOptions{}, err
		}
	}

	if *mode == modeOffline {
		opts.input = *input
		if opts.report != "" && samePath(opts.input, opts.report) {
			return analyzeOptions{}, errors.New("--report не може збігатися з --input")
		}
		return opts, nil
	}

	var missing []string
	for _, name := range []string{"count", "subject"} {
		if !set[name] {
			missing = append(missing, "--"+name)
		}
	}
	if len(missing) > 0 {
		return analyzeOptions{}, fmt.Errorf("відсутні обов'язкові прапорці: %s", strings.Join(missing, ", "))
	}
	if err := analyzer.ValidateCount(*count); err != nil {
		return analyzeOptions{}, err
	}
	area, err := analyzer.NormalizeSeaArea(*subject)
	if err != nil {
		return analyzeOptions{}, err
	}
	opts.count, opts.seaArea = *count, area
	if opts.save != "" && opts.report != "" && samePath(opts.save, opts.report) {
		return analyzeOptions{}, errors.New("--save і --report не можуть вказувати на той самий файл")
	}
	return opts, nil
}

// parseRepackArgs читає й перевіряє прапорці repack: обидва шляхи обов'язкові,
// непорожні й різні. Повертає flag.ErrHelp, якщо запрошено довідку.
func parseRepackArgs(args []string) (input, output string, err error) {
	fs := flag.NewFlagSet("repack", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	in := fs.String("input", "", "наявний JSON-набір (обов'язковий)")
	out := fs.String("output", "", "новий JSON-файл з відступом у два пробіли (обов'язковий)")
	if err := fs.Parse(args); err != nil {
		return "", "", err
	}
	if fs.NArg() > 0 {
		return "", "", fmt.Errorf("зайві аргументи: %q", fs.Args())
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	var missing []string
	for _, name := range []string{"input", "output"} {
		if !set[name] {
			missing = append(missing, "--"+name)
		}
	}
	if len(missing) > 0 {
		return "", "", fmt.Errorf("відсутні обов'язкові прапорці: %s", strings.Join(missing, ", "))
	}
	for name, v := range map[string]string{"input": *in, "output": *out} {
		if strings.TrimSpace(v) == "" {
			return "", "", fmt.Errorf("шлях --%s не може бути порожнім", name)
		}
	}
	if samePath(*in, *out) {
		return "", "", errors.New("--output не може збігатися з --input")
	}
	return *in, *out, nil
}

// runRepack завантажує набір, перевіряє його за чинною схемою й записує
// у новий файл з відступом у два пробіли. Усі поля (час отримання, seed,
// походження, порядок і повтори значень) переносяться без змін.
func runRepack(args []string, stdout, stderr io.Writer) int {
	input, output, err := parseRepackArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		printRepackUsage(stdout)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "помилка: %v\n", err)
		fmt.Fprintf(stderr, "Довідка: %s repack -h\n", programName)
		return exitUsage
	}
	file, err := fileio.ReadDataset(input)
	if err != nil {
		fmt.Fprintf(stderr, "помилка читання набору: %v\n", err)
		return exitData
	}
	if _, err := file.Validate(); err != nil {
		fmt.Fprintf(stderr, "помилка даних: %v\n", err)
		return exitData
	}
	data, err := dataset.Encode(file)
	if err != nil {
		fmt.Fprintf(stderr, "помилка JSON: %v\n", err)
		return exitData
	}
	if err := fileio.WriteNew(output, data); err != nil {
		fmt.Fprintf(stderr, "помилка запису JSON: %v\n", err)
		return exitData
	}
	fmt.Fprintf(stdout, "Набір перепаковано: %s → %s (%d значень)\n", input, output, len(file.Values))
	return exitOK
}

func printRepackUsage(w io.Writer) {
	fmt.Fprintf(w, `Використання:
  %s repack --input JSON --output JSON

Завантажує набір, перевіряє його за чинною схемою й записує в новий файл
з відступом у два пробіли. Усі поля, зокрема час отримання й seed, зберігаються.
Наявний файл --output не перезаписується.
`, programName)
}

// samePath порівнює шляхи після приведення до абсолютного вигляду.
// У Windows регістр літер у шляхах не має значення.
func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(absA, absB)
	}
	return absA == absB
}

// acquire отримує набір із вибраного джерела. Обидва режими далі
// проходять спільну перевірку dataset.File.Validate.
func acquire(opts analyzeOptions, e env) (dataset.File, error) {
	if opts.mode == modeOffline {
		f, err := fileio.ReadDataset(opts.input)
		if err != nil {
			return dataset.File{}, fmt.Errorf("помилка читання набору: %w", err)
		}
		return f, nil
	}
	var heights []float64
	var err error
	var seed *int64
	if opts.useSeed {
		s := opts.seed
		seed = &s
		heights, err = e.src.GenerateWithSeed(opts.count, opts.seaArea, opts.seed)
	} else {
		heights, err = e.src.Generate(opts.count, opts.seaArea)
	}
	if err != nil {
		return dataset.File{}, fmt.Errorf("помилка генератора: %w", err)
	}
	if len(heights) != opts.count {
		return dataset.File{}, fmt.Errorf("помилка даних: генератор повернув %d значень замість %d", len(heights), opts.count)
	}
	return dataset.New(opts.seaArea, heights, seed, e.now()), nil
}

func runAnalyze(args []string, stdout, stderr io.Writer, e env) int {
	opts, err := parseAnalyzeArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		printAnalyzeUsage(stdout)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "помилка: %v\n", err)
		fmt.Fprintf(stderr, "Довідка: %s analyze -h\n", programName)
		return exitUsage
	}

	// 1. Отримання даних.
	file, err := acquire(opts, e)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitData
	}
	// 2. Спільна валідація для обох режимів.
	series, err := file.Validate()
	if err != nil {
		fmt.Fprintf(stderr, "помилка даних: %v\n", err)
		return exitData
	}
	// 3. Аналіз і консольне представлення.
	rep := series.Analyze()
	printReport(stdout, rep, file, opts)
	if opts.useLimit {
		if pos, ok := series.FirstAbove(opts.limit); ok {
			fmt.Fprintf(stdout, "\nПерша хвиля вища за %.1f м: №%d\n", opts.limit, pos)
		} else {
			fmt.Fprintf(stdout, "\nХвиль, вищих за %.1f м, немає\n", opts.limit)
		}
	}
	if opts.useGT {
		above := analyzer.GreaterThan(series.Heights(), opts.gt)
		fmt.Fprintf(stdout, "\nХвилі вищі за %.1f м (%d): %v\n", opts.gt, len(above), above)
	}

	// 4. Підготовка вихідних файлів у пам'яті до будь-якого запису.
	var jsonData, htmlData []byte
	if opts.save != "" {
		if jsonData, err = dataset.Encode(file); err != nil {
			fmt.Fprintf(stderr, "помилка JSON: %v\n", err)
			return exitData
		}
	}
	if opts.report != "" {
		var limit *float64
		if opts.useLimit {
			limit = &opts.limit
		}
		view, err := htmlreport.Build(file, rep, series, htmlreport.Options{Mode: opts.mode, GeneratedAt: e.now(), Limit: limit})
		if err == nil {
			htmlData, err = htmlreport.Render(htmlreport.DefaultTemplate, view)
		}
		if err != nil {
			fmt.Fprintf(stderr, "помилка HTML-звіту: %v\n", err)
			return exitData
		}
	}

	// 5. Запис: JSON першим, потім HTML. Наявні файли не замінюються.
	if jsonData != nil {
		if err := fileio.WriteNew(opts.save, jsonData); err != nil {
			fmt.Fprintf(stderr, "помилка запису JSON: %v\n", err)
			return exitData
		}
		fmt.Fprintf(stdout, "\nJSON-набір збережено: %s\n", opts.save)
	}
	if htmlData != nil {
		if err := fileio.WriteNew(opts.report, htmlData); err != nil {
			fmt.Fprintf(stderr, "помилка запису HTML: %v\n", err)
			if jsonData != nil {
				fmt.Fprintf(stderr, "увага: JSON-набір уже створено (%s), але HTML-звіт не збережено\n", opts.save)
			}
			return exitData
		}
		fmt.Fprintf(stdout, "\nHTML-звіт створено: %s\n", opts.report)
	}
	return exitOK
}

// printReport виводить звіт; округлення виконується лише тут, для відображення.
func printReport(w io.Writer, r analyzer.Report, f dataset.File, opts analyzeOptions) {
	if opts.mode == modeOffline {
		fmt.Fprintf(w, "Режим: offline (набір %s)\n", opts.input)
	} else {
		fmt.Fprintln(w, "Режим: online")
	}
	fmt.Fprintf(w, "Акваторія: %s\n", r.SeaArea)
	if f.Source.Seed != nil {
		fmt.Fprintf(w, "Seed: %d\n", *f.Source.Seed)
	}
	fmt.Fprintf(w, "Отримано: %s (джерело: генератор %s)\n", f.AcquiredAt, f.Source.Package)
	parts := make([]string, len(r.Heights))
	for i, h := range r.Heights {
		parts[i] = fmt.Sprintf("%.1f", h)
	}
	fmt.Fprintf(w, "Висоти хвиль, м (%d): %s\n\n", len(r.Heights), strings.Join(parts, " "))

	fmt.Fprintln(w, "Статистика:")
	fmt.Fprintf(w, "  кількість: %d\n", r.Stats.Count)
	fmt.Fprintf(w, "  сума:      %.2f м\n", r.Stats.Sum)
	fmt.Fprintf(w, "  мінімум:   %.2f м\n", r.Stats.Min)
	fmt.Fprintf(w, "  максимум:  %.2f м\n", r.Stats.Max)
	fmt.Fprintf(w, "  середнє:   %.2f м\n\n", r.Stats.Mean)

	fmt.Fprintln(w, "Категорії:")
	for _, cc := range r.Categories {
		fmt.Fprintf(w, "  %-15s %d\n", cc.Category.String()+":", cc.Count)
	}

	fmt.Fprintln(w, "\nПовтори:")
	if len(r.Repeats) == 0 {
		fmt.Fprintln(w, "  повторів немає")
	}
	for _, rep := range r.Repeats {
		fmt.Fprintf(w, "  %.1f м — %d раз(и), пар: %d\n", rep.Height, rep.Occurrences, rep.Pairs())
	}
	fmt.Fprintf(w, "  усього однакових пар: %d\n", r.TotalPairs())

	if r.HasDangerous() {
		fmt.Fprintln(w, "\n!!! ПОПЕРЕДЖЕННЯ: виявлено небезпечні хвилі понад 5 м !!!")
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `%s %s — аналізатор висот морських хвиль
%s

Використання:
  %s <підкоманда> [прапорці]

Підкоманди:
  analyze   проаналізувати висоти хвиль (online — генератор, offline — JSON-файл)
  repack    переписати JSON-набір з відступом у два пробіли
  help      показати цю довідку
  version   показати версію

Приклади:
  %s analyze --count 20 --subject "Чорне море" --seed 42
  %s analyze --count 20 --subject "Чорне море" --seed 42 --save dataset.json
  %s analyze --mode offline
  %s analyze --mode offline --input dataset.json --report report.html
  %s repack --input WAVES.json --output PRETTY.json
  %s analyze -h
`, programName, version, variantInfo, programName, programName, programName, programName, programName, programName, programName)
}

func printAnalyzeUsage(w io.Writer) {
	fmt.Fprintf(w, `Використання:
  %s analyze [--mode online] --count N --subject НАЗВА [--seed S] [--save JSON] [--report HTML] [--limit H] [--gt H]
  %s analyze --mode offline [--input JSON] [--report HTML] [--limit H] [--gt H]

Режими:
  online   (типовий) дані отримує навчальний генератор waves
  offline  дані читаються з JSON-файла; генератор не викликається

Прапорці:
  --mode M         online або offline
  --count N        кількість значень, від %d до %d (online, обов'язковий)
  --subject НАЗВА  назва морської акваторії, до %d символів (online, обов'язковий)
  --seed S         ціле число для відтворюваної генерації (online)
  --save JSON      шлях нового JSON-файла з набором (online)
  --input JSON     вхідний JSON (offline), типово %s у поточному каталозі
  --report HTML    шлях нового HTML-звіту (обидва режими)
  --limit H        порогова висота 0–12 м: номер першої вищої хвилі
  --gt H           вивести хвилі, вищі за H м

Наявні файли не перезаписуються: для --save і --report задавайте нове ім'я.
У режимі offline заборонено --count, --subject, --seed і --save; в online — --input.
Значення, що починається з "-", передавайте через "=":
  %s analyze --count 10 --subject=-Північ
`, programName, programName, analyzer.MinCount, analyzer.MaxCount, analyzer.MaxSeaAreaRunes, defaultDataset, programName)
}
