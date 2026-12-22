package main

import (
	"net"
	"os"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLTEngineHTTP(t *testing.T) {
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	e := newLTEngine(ltConfig{
		Proto: ltHTTP, Target: srv.URL, Method: "GET",
		Concurrency: 4, Total: 40, Timeout: 3000,
	})
	e.begin()
	e.waitDone()
	r := e.result()
	if r.Total != 40 || r.OK != 40 || r.Fail != 0 {
		t.Fatalf("total=%d ok=%d fail=%d", r.Total, r.OK, r.Fail)
	}
	if r.AvgMS <= 0 || r.MinMS <= 0 || r.P99 < r.P50 {
		t.Fatalf("latency min=%v avg=%v p50=%v p99=%v", r.MinMS, r.AvgMS, r.P50, r.P99)
	}
	if r.SuccessRate() != 100 {
		t.Fatalf("success rate %v", r.SuccessRate())
	}
}

func TestLTEngineHTTPFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	e := newLTEngine(ltConfig{Proto: ltHTTP, Target: srv.URL, Method: "GET",
		Concurrency: 2, Total: 10, Timeout: 2000})
	e.begin()
	e.waitDone()
	r := e.result()
	if r.Fail != 10 || r.OK != 0 {
		t.Fatalf("ok=%d fail=%d, a 500 is a failure", r.OK, r.Fail)
	}
	if len(r.Errors) == 0 {
		t.Fatal("no error sample")
	}
}

func TestLTEngineTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				buf := make([]byte, 128)
				n, _ := c.Read(buf)
				if n > 0 {
					_, _ = c.Write([]byte("pong"))
				}
				_ = c.Close()
			}()
		}
	}()
	e := newLTEngine(ltConfig{Proto: ltTCP, Target: ln.Addr().String(),
		Body: "ping", Concurrency: 3, Total: 15, Timeout: 2000, WaitReply: true})
	e.begin()
	e.waitDone()
	r := e.result()
	if r.Total != 15 || r.OK != 15 {
		t.Fatalf("total=%d ok=%d fail=%d errs=%v", r.Total, r.OK, r.Fail, r.Errors)
	}
}

func TestLTEngineRate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	e := newLTEngine(ltConfig{Proto: ltHTTP, Target: srv.URL, Method: "GET",
		Concurrency: 8, Duration: 2, Rate: 20, Timeout: 2000})
	e.begin()
	e.waitDone()
	r := e.result()
	// 20 a second for two seconds, with room for the loop's timing
	if r.Total < 25 || r.Total > 45 {
		t.Fatalf("rate-limited run sent %d requests", r.Total)
	}
}

func TestLTStore(t *testing.T) {
	db, err := openSSHStoreAt(filepath.Join(t.TempDir(), "lt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()

	id, err := db.ltSaveConfig(ltConfig{Name: "run", Proto: ltTCP, Target: "127.0.0.1:9",
		Concurrency: 5, Duration: 3, Timeout: 1000, WaitReply: true})
	if err != nil {
		t.Fatal(err)
	}
	got := db.ltConfigs()
	if len(got) != 1 || got[0].Concurrency != 5 || !got[0].WaitReply {
		t.Fatalf("configs = %+v", got)
	}

	res := ltResult{Total: 10, OK: 9, Fail: 1, RPS: 12.5, P50: 3, P99: 40,
		Status: map[string]int{"200": 9, "error": 1}, Errors: []string{"boom"},
		Timeline: []ltSecond{{Count: 5}, {Count: 5}}, StartedAt: time.Now(), Duration: time.Second}
	runID, err := db.ltSaveRun(id, "run", ltTCP, res)
	if err != nil {
		t.Fatal(err)
	}
	runs := db.ltRuns(id, 10)
	if len(runs) != 1 || runs[0].Result.OK != 9 || len(runs[0].Result.Timeline) != 2 {
		t.Fatalf("runs = %+v", runs)
	}
	one, ok := db.ltRunByID(runID)
	if !ok || one.Result.Status["200"] != 9 {
		t.Fatalf("run by id = %+v ok=%v", one, ok)
	}

	// deleting the configuration takes its runs along
	if err := db.ltDeleteConfig(id); err != nil {
		t.Fatal(err)
	}
	if len(db.ltConfigs()) != 0 {
		t.Fatal("configuration stayed")
	}
	if len(db.ltRuns(id, 10)) != 0 {
		t.Fatal("runs stayed after the configuration went")
	}
}

func TestLTExport(t *testing.T) {
	dir := t.TempDir()
	res := ltResult{Total: 10, OK: 8, Fail: 2, RPS: 4.5, MinMS: 1, AvgMS: 3, P50: 2,
		P90: 5, P99: 9, MaxMS: 12, BytesIn: 100, BytesOut: 50,
		Status: map[string]int{"200": 8, "500": 2}, Errors: []string{"HTTP 500"},
		Timeline: []ltSecond{{Count: 5}, {Count: 5}}, StartedAt: time.Now(), Duration: time.Second}
	for _, tc := range []struct {
		format int
		ext    string
		want   string
	}{
		{ltExportJSON, ".json", `"rps": 4.5`},
		{ltExportCSV, ".csv", "p99_ms,9"},
		{ltExportHTML, ".html", "压测报告"},
	} {
		path := filepath.Join(dir, "report"+tc.ext)
		if err := exportReport(path, tc.format, "demo", "HTTP", res); err != nil {
			t.Fatalf("%s: %v", tc.ext, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), tc.want) {
			t.Fatalf("%s lacks %q: %s", tc.ext, tc.want, string(data)[:min(len(data), 200)])
		}
	}
}

func TestLTStoreEditors(t *testing.T) {
	db, err := openSSHStoreAt(filepath.Join(t.TempDir(), "lt2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()

	cfg := ltConfig{Name: "kv", Proto: ltHTTP, Target: "http://x/", Method: "PUT",
		Concurrency: 2, Duration: 1, Timeout: 1000, BodyMode: ltBodyKV,
		HeaderKV: []kvPair{{K: "X-Token", V: "abc"}},
		BodyKV:   []kvPair{{K: "a", V: "1"}, {K: "b", V: "2"}}}
	id, err := db.ltSaveConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := db.ltConfigs()
	if len(got) != 1 {
		t.Fatalf("configs = %d", len(got))
	}
	g := got[0]
	if g.Method != "PUT" || g.BodyMode != ltBodyKV {
		t.Fatalf("method=%q mode=%d", g.Method, g.BodyMode)
	}
	if len(g.HeaderKV) != 1 || g.HeaderKV[0].K != "X-Token" {
		t.Fatalf("headers = %+v", g.HeaderKV)
	}
	if len(g.BodyKV) != 2 || g.BodyKV[1].V != "2" {
		t.Fatalf("body = %+v", g.BodyKV)
	}
	if p := g.payload(); p != "a=1&b=2" {
		t.Fatalf("payload = %q", p)
	}
	_ = id
}
