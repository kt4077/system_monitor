package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The protocols the tool loads.
const (
	ltHTTP = iota
	ltTCP
	ltUDP
	ltWS
)

// kvPair is a header or a form field: a name and its value.
type kvPair struct {
	K string `json:"k"`
	V string `json:"v"`
}

// Body modes: none, a raw text, or fields.
const (
	ltBodyNone = iota
	ltBodyRaw
	ltBodyKV
)

// ltConfig is one saved load test.
type ltConfig struct {
	ID          int64
	Name        string
	Proto       int
	Target      string
	Method      string
	Headers     string
	Body        string
	Concurrency int
	Duration    int // seconds, when Total is 0
	Total       int // requests to send, 0 for a timed run
	Rate        int // requests a second, 0 for as fast as it can
	Timeout     int // milliseconds
	WaitReply   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time

	// The editors of the page: headers and body as fields.
	HeaderKV []kvPair
	BodyKV   []kvPair
	BodyMode int
}

func (c ltConfig) protoName() string {
	switch c.Proto {
	case ltTCP:
		return "TCP"
	case ltUDP:
		return "UDP"
	case ltWS:
		return "WS"
	}
	return "HTTP"
}

// ltSecond is one second of a run, for the timeline.
type ltSecond struct {
	Count  int64
	Errors int64
}

// ltResult is what a run reports, and what the history keeps.
type ltResult struct {
	Total     int64
	OK        int64
	Fail      int64
	RPS       float64
	MinMS     float64
	AvgMS     float64
	P50       float64
	P90       float64
	P99       float64
	MaxMS     float64
	BytesIn   int64
	BytesOut  int64
	Duration  time.Duration
	Status    map[string]int
	Errors    []string
	LogPath   string
	LogLines  int64
	Timeline  []ltSecond
	StartedAt time.Time
}

// SuccessRate is the share of requests that worked.
func (r ltResult) SuccessRate() float64 {
	if r.Total == 0 {
		return 0
	}
	return float64(r.OK) / float64(r.Total) * 100
}

// ltHistBuckets is a millisecond of latency each, the last one holding
// everything slower: the percentiles come from it in constant memory,
// however many requests a run makes.
const (
	ltHistBuckets = 5000
	ltMaxErrors   = 20
)

// ltEngine runs a load test: workers sending requests, their outcomes
// counted as they come.
type ltEngine struct {
	cfg    ltConfig
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	began  time.Time

	issued   atomic.Int64
	total    atomic.Int64
	ok       atomic.Int64
	fail     atomic.Int64
	bytesIn  atomic.Int64
	bytesOut atomic.Int64
	hist     [ltHistBuckets]int64
	// Exact timings, as buckets of a millisecond are too coarse for a
	// local target.
	sumMicros atomic.Int64
	minMicros atomic.Int64
	maxMicros atomic.Int64

	mu     sync.Mutex
	status map[string]int
	errs   []string

	perSec   []ltSecond
	perSecMu sync.Mutex

	log *ltLog

	done  chan struct{}
	ended atomic.Bool
}

func newLTEngine(cfg ltConfig) *ltEngine {
	if cfg.Concurrency < 1 {
		cfg.Concurrency = 1
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5000
	}
	return &ltEngine{
		cfg:    cfg,
		status: map[string]int{},
		done:   make(chan struct{}),
	}
}

// start begins the run and returns at once: the page reads its counters.
func (e *ltEngine) begin() {
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.began = time.Now()
	for i := 0; i < e.cfg.Concurrency; i++ {
		e.wg.Add(1)
		go e.worker()
	}
	go e.tick()
	go func() {
		if e.cfg.Total > 0 {
			e.wg.Wait()
			e.stop()
			return
		}
		select {
		case <-time.After(time.Duration(e.cfg.Duration) * time.Second):
			e.stop()
		case <-e.ctx.Done():
		}
	}()
}

// stop ends the run once.
func (e *ltEngine) stop() {
	if !e.ended.CompareAndSwap(false, true) {
		return
	}
	if e.cancel != nil {
		e.cancel()
	}
	e.wg.Wait()
	close(e.done)
}

// finished tells whether the run is over.
func (e *ltEngine) finished() bool {
	select {
	case <-e.done:
		return true
	default:
		return false
	}
}

// waitDone blocks until the run ends.
func (e *ltEngine) waitDone() { <-e.done }

// elapsed is how long the run has been going.
func (e *ltEngine) elapsed() time.Duration {
	if e.began.IsZero() {
		return 0
	}
	return time.Since(e.began)
}

// tick records a second of the timeline.
func (e *ltEngine) tick() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var lastTotal, lastFail int64
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-t.C:
			total, fail := e.total.Load(), e.fail.Load()
			e.perSecMu.Lock()
			e.perSec = append(e.perSec, ltSecond{Count: total - lastTotal, Errors: fail - lastFail})
			e.perSecMu.Unlock()
			lastTotal, lastFail = total, fail
		}
	}
}

// worker sends requests until the run ends.
func (e *ltEngine) worker() {
	defer e.wg.Done()
	client := e.newClient()
	for {
		select {
		case <-e.ctx.Done():
			return
		default:
		}
		if e.cfg.Total > 0 && e.issued.Load() >= int64(e.cfg.Total) {
			return
		}
		if !e.waitTurn() {
			return
		}
		if e.cfg.Total > 0 && e.issued.Add(1) > int64(e.cfg.Total) {
			return
		}
		e.send(client)
	}
}

// waitTurn holds a worker back to the rate the run asks for.
func (e *ltEngine) waitTurn() bool {
	if e.cfg.Rate <= 0 {
		return true
	}
	for {
		select {
		case <-e.ctx.Done():
			return false
		default:
		}
		want := int64(float64(e.cfg.Rate) * e.elapsed().Seconds())
		if e.issued.Load() < want {
			e.issued.Add(1)
			return true
		}
		time.Sleep(time.Millisecond)
	}
}

// newClient is the HTTP client of a worker, kept for the whole run so its
// connections are reused.
func (e *ltEngine) newClient() *http.Client {
	tr := &http.Transport{
		MaxIdleConns:        e.cfg.Concurrency * 2,
		MaxIdleConnsPerHost: e.cfg.Concurrency,
		MaxConnsPerHost:     e.cfg.Concurrency,
		IdleConnTimeout:     30 * time.Second,
		DisableCompression:  true,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
	}
	return &http.Client{Transport: tr, Timeout: time.Duration(e.cfg.Timeout) * time.Millisecond}
}

// send makes one request of the run's protocol and counts what came of it.
func (e *ltEngine) send(client *http.Client) {
	start := time.Now()
	var status string
	var in, out int64
	var err error
	switch e.cfg.Proto {
	case ltHTTP:
		status, in, out, err = e.httpOnce(client)
	case ltTCP:
		status, in, out, err = e.tcpOnce()
	case ltUDP:
		status, in, out, err = e.udpOnce()
	case ltWS:
		status, in, out, err = e.wsOnce()
	}
	took := time.Since(start)
	e.record(status, took, in, out, err)
}

func (e *ltEngine) record(status string, took time.Duration, in, out int64, err error) {
	if e.log != nil {
		method := e.cfg.protoName()
		if e.cfg.Proto == ltHTTP {
			method = e.cfg.Method
		}
		e.log.write(method, e.cfg.Target, status, float64(took.Microseconds())/1000, in, out, err)
	}
	e.total.Add(1)
	e.bytesIn.Add(in)
	e.bytesOut.Add(out)
	micros := took.Microseconds()
	e.sumMicros.Add(micros)
	for {
		cur := e.minMicros.Load()
		if cur != 0 && cur <= micros {
			break
		}
		if e.minMicros.CompareAndSwap(cur, micros) {
			break
		}
	}
	for {
		cur := e.maxMicros.Load()
		if cur >= micros {
			break
		}
		if e.maxMicros.CompareAndSwap(cur, micros) {
			break
		}
	}
	ms := took.Milliseconds()
	if ms < 0 {
		ms = 0
	}
	if ms >= ltHistBuckets {
		ms = ltHistBuckets - 1
	}
	atomic.AddInt64(&e.hist[ms], 1)
	if err != nil {
		e.fail.Add(1)
		e.note(status, err)
		return
	}
	e.ok.Add(1)
	e.mu.Lock()
	e.status[status]++
	e.mu.Unlock()
}

// note keeps the failures, and the first of each kind.
func (e *ltEngine) note(status string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.status[status]++
	if len(e.errs) < ltMaxErrors {
		msg := err.Error()
		if len(msg) > 200 {
			msg = msg[:200]
		}
		e.errs = append(e.errs, msg)
	}
}

// httpOnce makes one HTTP request.
func (e *ltEngine) httpOnce(client *http.Client) (string, int64, int64, error) {
	method := e.cfg.Method
	if method == "" {
		method = http.MethodGet
	}
	payload := e.cfg.payload()
	var body io.Reader
	if payload != "" && method != http.MethodGet && method != http.MethodHead {
		body = strings.NewReader(payload)
	}
	req, err := http.NewRequest(method, e.cfg.Target, body)
	if err != nil {
		return "bad request", 0, 0, err
	}
	for _, kv := range e.cfg.headerPairs() {
		if kv.K != "" {
			req.Header.Set(kv.K, kv.V)
		}
	}
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	}
	resp, err := client.Do(req)
	if err != nil {
		return "error", 0, 0, err
	}
	n, _ := io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	code := resp.StatusCode
	if code >= 400 {
		return fmt.Sprintf("%d", code), n, int64(len(payload)), fmt.Errorf("HTTP %d", code)
	}
	return fmt.Sprintf("%d", code), n, int64(len(payload)), nil
}

// tcpOnce connects, sends the payload, and reads a reply if the run waits
// for one.
func (e *ltEngine) tcpOnce() (string, int64, int64, error) {
	timeout := time.Duration(e.cfg.Timeout) * time.Millisecond
	conn, err := net.DialTimeout("tcp", e.cfg.Target, timeout)
	if err != nil {
		return "connect", 0, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	payload := []byte(e.cfg.payload())
	if len(payload) == 0 {
		payload = []byte("\n")
	}
	if _, err := conn.Write(payload); err != nil {
		return "write", 0, int64(len(payload)), err
	}
	if !e.cfg.WaitReply {
		return "sent", 0, int64(len(payload)), nil
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return "read", 0, int64(len(payload)), err
	}
	return "replied", int64(n), int64(len(payload)), nil
}

// udpOnce sends a datagram, and waits for its reply when asked to.
func (e *ltEngine) udpOnce() (string, int64, int64, error) {
	timeout := time.Duration(e.cfg.Timeout) * time.Millisecond
	conn, err := net.DialTimeout("udp", e.cfg.Target, timeout)
	if err != nil {
		return "dial", 0, 0, err
	}
	defer conn.Close()
	payload := []byte(e.cfg.payload())
	if len(payload) == 0 {
		payload = []byte("\n")
	}
	if _, err := conn.Write(payload); err != nil {
		return "write", 0, int64(len(payload)), err
	}
	if !e.cfg.WaitReply {
		return "sent", 0, int64(len(payload)), nil
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return "read", 0, int64(len(payload)), err
	}
	return "replied", int64(n), int64(len(payload)), nil
}

// wsOnce opens a WebSocket, sends a frame, and reads one back.
func (e *ltEngine) wsOnce() (string, int64, int64, error) {
	timeout := time.Duration(e.cfg.Timeout) * time.Millisecond
	host, port, path := wsTarget(e.cfg.Target)
	conn, err := net.DialTimeout("tcp", netJoin(host, port), timeout)
	if err != nil {
		return "connect", 0, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := wsHandshake(conn, host, port, path); err != nil {
		return "handshake", 0, 0, err
	}
	payload := []byte(e.cfg.payload())
	if len(payload) == 0 {
		payload = []byte("ping")
	}
	if err := wsWrite(conn, wsText, payload, true); err != nil {
		return "write", 0, int64(len(payload)), err
	}
	if !e.cfg.WaitReply {
		return "sent", 0, int64(len(payload)), nil
	}
	br := bufio.NewReader(conn)
	_, reply, err := wsRead(br, conn, true)
	if err != nil {
		return "read", 0, int64(len(payload)), err
	}
	return "replied", int64(len(reply)), int64(len(payload)), nil
}

// headerPairs are the headers of the run: the fields, or the lines an old
// configuration kept.
func (c ltConfig) headerPairs() []kvPair {
	if len(c.HeaderKV) > 0 {
		return c.HeaderKV
	}
	var out []kvPair
	for _, line := range strings.Split(c.Headers, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) == "" {
			continue
		}
		out = append(out, kvPair{K: strings.TrimSpace(k), V: strings.TrimSpace(v)})
	}
	return out
}

// payload is the body a request carries, from the text or the fields.
func (c ltConfig) payload() string {
	if c.BodyMode == ltBodyKV {
		form := make(url.Values, len(c.BodyKV))
		for _, kv := range c.BodyKV {
			if kv.K != "" {
				form.Add(kv.K, kv.V)
			}
		}
		return form.Encode()
	}
	if c.BodyMode == ltBodyNone {
		return ""
	}
	return c.Body
}

// wsTarget splits a WebSocket address into its host, port and path.
func wsTarget(target string) (string, string, string) {
	t := target
	t = strings.TrimPrefix(t, "ws://")
	t = strings.TrimPrefix(t, "wss://")
	path := "/"
	if i := strings.IndexByte(t, '/'); i >= 0 {
		path = t[i:]
		t = t[:i]
	}
	host, port, err := net.SplitHostPort(t)
	if err != nil {
		return t, "80", path
	}
	return host, port, path
}

// snapshot is the run as the page shows it, now.
func (e *ltEngine) snapshot() (total, ok, fail, in, out int64, rps float64, p50, p99 float64, secs []ltSecond) {
	total, ok, fail = e.total.Load(), e.ok.Load(), e.fail.Load()
	in, out = e.bytesIn.Load(), e.bytesOut.Load()
	if el := e.elapsed().Seconds(); el > 0 {
		rps = float64(total) / el
	}
	p50, p99 = e.percentile(50), e.percentile(99)
	e.perSecMu.Lock()
	secs = append([]ltSecond(nil), e.perSec...)
	e.perSecMu.Unlock()
	return
}

// percentile reads one from the histogram.
func (e *ltEngine) percentile(p float64) float64 {
	var total int64
	for i := 0; i < ltHistBuckets; i++ {
		total += atomic.LoadInt64(&e.hist[i])
	}
	if total == 0 {
		return 0
	}
	want := int64(float64(total) * p / 100)
	if want < 1 {
		want = 1
	}
	var seen int64
	for i := 0; i < ltHistBuckets; i++ {
		seen += atomic.LoadInt64(&e.hist[i])
		if seen >= want {
			return float64(i)
		}
	}
	return ltHistBuckets - 1
}

// result is the report of a finished run.
func (e *ltEngine) result() ltResult {
	total, ok, fail, in, out, rps, _, _, secs := e.snapshot()
	r := ltResult{
		Total: total, OK: ok, Fail: fail, RPS: rps,
		BytesIn: in, BytesOut: out,
		Duration:  e.elapsed(),
		Timeline:  secs,
		StartedAt: e.began,
	}
	// The exact timings say more than a bucket of a millisecond.
	r.MinMS = float64(e.minMicros.Load()) / 1000
	r.MaxMS = float64(e.maxMicros.Load()) / 1000
	if total > 0 {
		r.AvgMS = float64(e.sumMicros.Load()) / 1000 / float64(total)
	}
	r.P50, r.P90, r.P99 = e.percentile(50), e.percentile(90), e.percentile(99)
	if e.log != nil {
		r.LogPath = e.log.path
		r.LogLines = e.log.lines
	}
	e.mu.Lock()
	r.Status = make(map[string]int, len(e.status))
	for k, v := range e.status {
		r.Status[k] = v
	}
	r.Errors = append([]string(nil), e.errs...)
	e.mu.Unlock()
	return r
}

// ---- The request log: every request of a run, one line each, written as
// it comes so a long run does not have to keep them in memory.

const ltLogLines = 500000

type ltLog struct {
	mu        sync.Mutex
	f         *os.File
	w         *bufio.Writer
	path      string
	lines     int64
	truncated bool
}

// openLTLog makes the file of a run, under the tool's own folder.
func openLTLog(name string) (*ltLog, error) {
	dir := filepath.Join(filepath.Dir(settingsPath()), "loadtest")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	base := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>| `, r) {
			return '-'
		}
		return r
	}, name)
	if base == "" {
		base = "run"
	}
	path := filepath.Join(dir, base+"-"+time.Now().Format("20060102-150405")+".log")
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	return &ltLog{f: f, w: bufio.NewWriterSize(f, 64<<10), path: path}, nil
}

// write records one request.
func (l *ltLog) write(method, target, status string, ms float64, in, out int64, err error) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.truncated {
		return
	}
	if l.lines >= ltLogLines {
		l.truncated = true
		return
	}
	result := "ok"
	msg := ""
	if err != nil {
		result, msg = "fail", err.Error()
		if len(msg) > 300 {
			msg = msg[:300]
		}
	}
	fmt.Fprintf(l.w, "%s\t%s\t%s\t%s\t%.2f\t%d\t%d\t%s\t%s\n",
		time.Now().Format("2006-01-02T15:04:05.000"), method, target, status, ms, out, in, result, msg)
	l.lines++
}

func (l *ltLog) close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w != nil {
		_ = l.w.Flush()
		l.w = nil
	}
	if l.f != nil {
		_ = l.f.Close()
		l.f = nil
	}
}
