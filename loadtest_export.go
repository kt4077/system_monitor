package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The reports a run makes can leave the tool as JSON, CSV or HTML.

const (
	ltExportJSON = iota
	ltExportCSV
	ltExportHTML
)

// exportReport writes a report to path in the chosen format.
func exportReport(path string, format int, name string, proto string, r ltResult) error {
	switch format {
	case ltExportCSV:
		return exportCSV(path, r)
	case ltExportHTML:
		return exportHTML(path, name, proto, r)
	}
	return exportJSON(path, name, proto, r)
}

func exportJSON(path, name, proto string, r ltResult) error {
	doc := map[string]any{
		"name":         name,
		"protocol":     proto,
		"started_at":   r.StartedAt.Format(time.RFC3339),
		"duration_ms":  r.Duration.Milliseconds(),
		"total":        r.Total,
		"ok":           r.OK,
		"fail":         r.Fail,
		"success_rate": r.SuccessRate(),
		"rps":          r.RPS,
		"latency_ms": map[string]float64{
			"min": r.MinMS, "avg": r.AvgMS, "p50": r.P50,
			"p90": r.P90, "p99": r.P99, "max": r.MaxMS,
		},
		"bytes_in":  r.BytesIn,
		"bytes_out": r.BytesOut,
		"status":    r.Status,
		"errors":    r.Errors,
		"timeline":  r.Timeline,
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func exportCSV(path string, r ltResult) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	row := func(k, v string) { _ = w.Write([]string{k, v}) }
	row("started_at", r.StartedAt.Format(time.RFC3339))
	row("duration_ms", strconv.FormatInt(r.Duration.Milliseconds(), 10))
	row("total", strconv.FormatInt(r.Total, 10))
	row("ok", strconv.FormatInt(r.OK, 10))
	row("fail", strconv.FormatInt(r.Fail, 10))
	row("success_rate", fmt.Sprintf("%.2f", r.SuccessRate()))
	row("rps", fmt.Sprintf("%.2f", r.RPS))
	row("min_ms", fmt.Sprintf("%.0f", r.MinMS))
	row("avg_ms", fmt.Sprintf("%.2f", r.AvgMS))
	row("p50_ms", fmt.Sprintf("%.0f", r.P50))
	row("p90_ms", fmt.Sprintf("%.0f", r.P90))
	row("p99_ms", fmt.Sprintf("%.0f", r.P99))
	row("max_ms", fmt.Sprintf("%.0f", r.MaxMS))
	row("bytes_in", strconv.FormatInt(r.BytesIn, 10))
	row("bytes_out", strconv.FormatInt(r.BytesOut, 10))
	_ = w.Write(nil)
	_ = w.Write([]string{"second", "requests", "errors"})
	for i, s := range r.Timeline {
		_ = w.Write([]string{strconv.Itoa(i + 1), strconv.FormatInt(s.Count, 10), strconv.FormatInt(s.Errors, 10)})
	}
	_ = w.Write(nil)
	_ = w.Write([]string{"status", "count"})
	for k, v := range r.Status {
		_ = w.Write([]string{k, strconv.Itoa(v)})
	}
	return nil
}

func exportHTML(path, name, proto string, r ltResult) error {
	var b strings.Builder
	row := func(k, v string) {
		fmt.Fprintf(&b, "<tr><th>%s</th><td>%s</td></tr>\n", html.EscapeString(k), html.EscapeString(v))
	}
	status := make([]string, 0, len(r.Status))
	for k, v := range r.Status {
		status = append(status, fmt.Sprintf("%s × %d", k, v))
	}
	errs := "—"
	if len(r.Errors) > 0 {
		errs = strings.Join(r.Errors, "<br>")
	}
	b.WriteString(`<!DOCTYPE html><html lang="` + language() + `"><meta charset="utf-8">`)
	fmt.Fprintf(&b, `<title>%s · %s</title>`, html.EscapeString(name), T("LT Report Title"))
	b.WriteString(`<style>
body{font:14px -apple-system,"PingFang SC",sans-serif;margin:40px auto;max-width:820px;color:#1d1d1f}
h1{font-size:22px;margin:0 0 4px}.sub{color:#86868b;margin-bottom:24px}
table{border-collapse:collapse;width:100%;margin:16px 0}
th{text-align:left;font-weight:500;color:#86868b;width:180px;padding:8px 0;border-bottom:1px solid #eee}
td{padding:8px 0;border-bottom:1px solid #eee;font-variant-numeric:tabular-nums}
.big{display:flex;gap:32px;margin:20px 0}
.big div{flex:1}.big b{display:block;font-size:26px}.big span{color:#86868b;font-size:12px}
</style><body>`)
	fmt.Fprintf(&b, "<h1>%s</h1><div class=\"sub\">%s · %s</div>",
		html.EscapeString(name), html.EscapeString(proto),
		r.StartedAt.Format("2006-01-02 15:04:05"))
	b.WriteString(`<div class="big">`)
	fmt.Fprintf(&b, "<div><b>%.0f</b><span>RPS</span></div>", r.RPS)
	fmt.Fprintf(&b, "<div><b>%.1f%%</b><span>%s</span></div>", r.SuccessRate(), T("LT Report Success Rate"))
	fmt.Fprintf(&b, "<div><b>%.0f ms</b><span>%s</span></div>", r.P99, T("LT Report P99"))
	b.WriteString(`</div><table>`)
	row(T("LT Report Total"), strconv.FormatInt(r.Total, 10))
	row(T("LT Report OKFail"), fmt.Sprintf("%d / %d", r.OK, r.Fail))
	row(T("LT Report Duration"), r.Duration.Round(time.Millisecond).String())
	row(T("LT Report Latency"),
		fmt.Sprintf("%.0f / %.1f / %.0f / %.0f / %.0f / %.0f ms",
			r.MinMS, r.AvgMS, r.P50, r.P90, r.P99, r.MaxMS))
	row(T("LT Report Traffic"), fmt.Sprintf("%s / %s", bytesText(uint64(r.BytesOut)), bytesText(uint64(r.BytesIn))))
	row(T("LT Report Status"), strings.Join(status, " · "))
	row(T("LT Report Errors"), errs)
	b.WriteString("</table></body></html>")
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// exportName is the file name a report takes by default.
func exportName(name string, format int) string {
	ext := ".json"
	switch format {
	case ltExportCSV:
		ext = ".csv"
	case ltExportHTML:
		ext = ".html"
	}
	base := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	if base == "" {
		base = "loadtest"
	}
	return filepath.Join(homeDir(), "Desktop", base+"-"+time.Now().Format("20060102-150405")+ext)
}
