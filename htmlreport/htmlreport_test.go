package htmlreport

import (
	"strings"
	"testing"
	"time"

	"github.com/maximich83-ops/sea-waves-analyzer/dataset"
)

var generated = time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)

// render будує звіт для набору heights і назви subject через типовий шаблон.
func render(t *testing.T, subject string, heights []float64, opts Options) string {
	t.Helper()
	seed := int64(42)
	acquired := time.Date(2026, 12, 10, 10, 0, 0, 0, time.FixedZone("EET", 2*60*60))
	f := dataset.New(subject, heights, &seed, acquired)
	series, err := f.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if opts.Mode == "" {
		opts.Mode = ModeOffline
	}
	opts.GeneratedAt = generated
	v, err := Build(f, series.Analyze(), series, opts)
	if err != nil {
		t.Fatal(err)
	}
	html, err := Render(DefaultTemplate, v)
	if err != nil {
		t.Fatal(err)
	}
	return string(html)
}

func mustContain(t *testing.T, html string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(html, p) {
			t.Errorf("у HTML немає %q", p)
		}
	}
}

// TestReportContent — числа, порядок значень, категорії й метадані збігаються з аналізом.
func TestReportContent(t *testing.T) {
	limit := 2.0
	html := render(t, "Чорне море", []float64{0.4, 1.2, 3.0, 6.0, 1.2}, Options{Limit: &limit})
	mustContain(t, html,
		`lang="uk"`, `charset="utf-8"`,
		"Варіант 5", "Морські хвилі", "Акваторія: Чорне море",
		"навчальний генератор waves", "offline",
		`datetime="2026-12-10T10:00:00&#43;02:00"`, `datetime="2026-12-10T12:30:00Z"`,
		"<strong>5</strong>", "<strong>11.80</strong>", "<strong>0.40</strong>", "<strong>6.00</strong>", "<strong>2.36</strong>",
		"1.2</td><td class=\"num\">2</td><td class=\"num\">1</td>", // повтор 1.2 ×2, 1 пара
		"Перша хвиля, вища за 2.0 м, має номер 3",
		"Хвиль понад 5 м: <strong>1</strong> із 5",
	)
	// Значення у порядку отримання.
	order := []string{">0.4<", ">1.2<", ">3.0<", ">6.0<"}
	last := -1
	for _, s := range order {
		i := strings.Index(html[strings.Index(html, "h-values"):], s)
		if i <= last {
			t.Errorf("порядок значень порушено на %s", s)
		}
		last = i
	}
	if strings.Contains(html, "<script") {
		t.Error("у звіті не має бути скриптів")
	}
}

// TestNoRepeatsAndZeroCategory — немає повторів, нульова категорія, довга назва.
func TestNoRepeatsAndZeroCategory(t *testing.T) {
	long := strings.Repeat("Північно-західна частина Чорного моря ", 2)
	html := render(t, long, []float64{0.6, 1.0, 1.5, 2.0, 0.9}, Options{})
	mustContain(t, html,
		"Повторів немає",
		"Небезпечних хвиль (понад 5 м) не виявлено",
		"<td>небезпечні</td><td class=\"nowrap\">понад 5 м</td><td class=\"num\">0</td>",
		"<td>спокійно</td><td class=\"nowrap\">до 0,5 м</td><td class=\"num\">0</td>",
		strings.TrimSpace(long),
	)
}

// TestUntrustedTextIsEscaped — предметний текст стає текстом, а не розміткою.
func TestUntrustedTextIsEscaped(t *testing.T) {
	for _, subject := range []string{
		`<script>document.title='НЕБЕЗПЕЧНО'</script>`,
		`<b>Тест</b> & "дані"`,
	} {
		html := render(t, subject, []float64{1, 2, 3, 4, 5}, Options{})
		if strings.Contains(html, subject) {
			t.Errorf("недовірений текст вставлено без екранування: %s", subject)
		}
		if strings.Contains(html, "<script") || strings.Contains(html, "<b>") {
			t.Errorf("з'явився новий елемент розмітки для %q", subject)
		}
	}
	html := render(t, `<script>document.title='НЕБЕЗПЕЧНО'</script>`, []float64{1, 2, 3, 4, 5}, Options{})
	mustContain(t, html, "&lt;script&gt;document.title=&#39;НЕБЕЗПЕЧНО&#39;&lt;/script&gt;")
	html = render(t, `<b>Тест</b> & "дані"`, []float64{1, 2, 3, 4, 5}, Options{})
	mustContain(t, html, "&lt;b&gt;Тест&lt;/b&gt; &amp; &#34;дані&#34;")
}

// TestBrokenTemplate — помилка розбору чи невідоме поле дають помилку без частини HTML.
func TestBrokenTemplate(t *testing.T) {
	for _, src := range []string{"{{", "<p>{{.UnknownField}}</p>"} {
		out, err := Render(src, View{})
		if err == nil {
			t.Errorf("помилку шаблону %q пропущено", src)
		}
		if out != nil {
			t.Errorf("при помилці повернуто частковий HTML: %q", out)
		}
	}
}

func TestUnknownMode(t *testing.T) {
	seed := int64(1)
	f := dataset.New("A", []float64{1, 2, 3, 4, 5}, &seed, generated)
	s, _ := f.Validate()
	if _, err := Build(f, s.Analyze(), s, Options{Mode: "cloud", GeneratedAt: generated}); err == nil {
		t.Error("невідомий режим прийнято")
	}
}
