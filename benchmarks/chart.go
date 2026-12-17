package main

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The brand's Terminal nook palette.
const (
	charcoal = "#15171C"
	ink      = "#F2F1EC"
	muted    = "#9097A3"
	hairline = "#2C3039"

	cardWidth  = 900
	labelWidth = 210
	plotWidth  = 570
	barHeight  = 11
	topMargin  = 96
)

// series are the tools each card compares, in the order their bars stack.
var series = []struct{ name, color string }{
	{"Mailnook in memory", "#FF6B4A"},
	{"Mailnook on disk", "#C6F432"},
	{"Mailpit", "#7C8494"},
}

// row is one measurement, with each tool's median.
type row struct {
	label  string
	values map[string]float64
}

// chart reads every run pattern matches and writes throughput.svg,
// delay.svg and footprint.svg to dir from each measurement's median.
func chart(pattern, dir string) error {
	runs, err := readRuns(pattern)
	if err != nil {
		return err
	}
	first := runs[0]
	note := fmt.Sprintf("Median of %d runs. %d CPUs, %s. Mailnook %s, Mailpit %s, which stores on disk.",
		len(runs), first.CPUs, first.Platform, first.Versions["Mailnook"], first.Versions["Mailpit"])
	pick := func(label string, value func(Result) float64) row {
		r := row{label: label, values: map[string]float64{}}
		for _, s := range series {
			var all []float64
			for _, run := range runs {
				if result, ok := run.Results[resultName(s.name)]; ok {
					all = append(all, value(result))
				}
			}
			r.values[s.name] = median(all)
		}
		return r
	}

	var throughput []row
	for _, senders := range Concurrency {
		label := fmt.Sprintf("%d senders", senders)
		if senders == 1 {
			label = "1 sender"
		}
		throughput = append(throughput, pick(label, func(r Result) float64 { return r.Throughput[senders] }))
	}
	cards := map[string]string{
		"throughput.svg": card("SMTP messages per second, higher is better", note, throughput,
			func(v float64) string { return fmt.Sprintf("%.0f/s", v) }),
		"delay.svg": card("From SMTP accept to newest in the API list, lower is better", note,
			[]row{pick("delivery delay", func(r Result) float64 { return r.DelayMS })},
			func(v float64) string { return fmt.Sprintf("%.1f ms", v) }),
		"footprint.svg": card("Start time, memory and size, lower is better", note, []row{
			pick("start (ms)", func(r Result) float64 { return r.StartMS }),
			pick("memory idle (MB)", func(r Result) float64 { return r.IdleMB }),
			pick("memory, 10k mail (MB)", func(r Result) float64 { return r.LoadedMB }),
			pick("binary (MB)", func(r Result) float64 { return r.SizeMB }),
		}, func(v float64) string { return fmt.Sprintf("%.0f", v) }),
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // The caller names the folder.
		return err
	}
	for name, content := range cards {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil { //nolint:gosec // The caller names the folder.
			return err
		}
	}

	return nil
}

// resultName is the name run stores a series under: the default Mailnook
// run keeps mail in memory.
func resultName(series string) string {
	if series == "Mailnook in memory" {
		return "Mailnook"
	}

	return series
}

func readRuns(pattern string) ([]Run, error) {
	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no run matches %s: run the benchmark first", pattern)
	}
	slices.Sort(files)
	runs := make([]Run, 0, len(files))
	for _, file := range files {
		data, err := os.ReadFile(file) //nolint:gosec // The caller names the runs.
		if err != nil {
			return nil, err
		}
		var r Run
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		runs = append(runs, r)
	}

	return runs, nil
}

// card draws one bar per tool for each row, every row on its own scale so
// each measurement reads on its own.
func card(title, note string, rows []row, format func(float64) string) string {
	rowHeight := len(series)*(barHeight+3) + 14
	var body strings.Builder
	x := labelWidth
	for _, s := range series {
		fmt.Fprintf(&body, `<rect x="%d" y="62" width="12" height="12" rx="2" fill="%s"/><text x="%d" y="72">%s</text>`,
			x, s.color, x+18, html.EscapeString(s.name))
		x += 18 + 8*len(s.name) + 28
	}
	for i, r := range rows {
		y := topMargin + i*rowHeight
		most := 0.0
		for _, v := range r.values {
			most = math.Max(most, v)
		}
		fmt.Fprintf(&body, `<text x="%d" y="%d" text-anchor="end" dominant-baseline="middle">%s</text>`,
			labelWidth-14, y+rowHeight/2-4, html.EscapeString(r.label))
		for j, s := range series {
			width := 2.0
			if most > 0 {
				width = math.Max(r.values[s.name]/most*plotWidth, 2)
			}
			by := y + j*(barHeight+3)
			fmt.Fprintf(&body, `<rect x="%d" y="%d" width="%.1f" height="%d" rx="2" fill="%s"/><text x="%.1f" y="%d" font-size="11" fill="%s">%s</text>`,
				labelWidth, by, width, barHeight, s.color, float64(labelWidth)+width+6, by+barHeight-1, muted, format(r.values[s.name]))
		}
		if i < len(rows)-1 {
			fmt.Fprintf(&body, `<line x1="24" y1="%d" x2="%d" y2="%d" stroke="%s"/>`, y+rowHeight-6, cardWidth-24, y+rowHeight-6, hairline)
		}
	}
	height := topMargin + len(rows)*rowHeight + 10

	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" `+
		`font-family="ui-monospace, SFMono-Regular, Menlo, Consolas, monospace" font-size="13" fill="%s">`+
		`<rect width="100%%" height="100%%" rx="12" fill="%s" stroke="%s"/>`+
		`<rect x="1" y="1" width="%d" height="%d" rx="11" fill="%s"/>`+
		`<text x="24" y="30" font-size="15" font-weight="700" fill="#FF6B4A">mailnook</text><text x="110" y="30" font-size="15" fill="%s">vs mailpit</text>`+
		`<text x="%d" y="30" font-size="15" font-weight="600" text-anchor="end">%s</text>`+
		`<text x="24" y="50" font-size="11" fill="%s">%s</text>%s</svg>
`, cardWidth, height, cardWidth, height, ink, charcoal, hairline, cardWidth-2, height-2, charcoal,
		muted, cardWidth-24, html.EscapeString(title), muted, html.EscapeString(note), body.String())
}
