// Command run drives one benchmark run against a real local-eml server: it
// starts the binary in a fresh HOME, imports the zip parts that bench/gen
// wrote through POST /api/imports (what dropping a zip on the Import page
// does), restarts it on the full library, adds Japanese readings when the
// pack is given, and times the library, search, attachment, contact and stats
// endpoints the web app calls. It writes results.json and results.md.
//
// usage: run -bin local-eml -data <gen output> -home <scratch> -out <dir>
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var (
	bin      = flag.String("bin", "local-eml", "local-eml binary")
	dataDir  = flag.String("data", "", "output folder of bench/gen")
	home     = flag.String("home", "", "scratch HOME for the server (wiped first)")
	outDir   = flag.String("out", ".", "where results.json and results.md go")
	port     = flag.Int("port", 7979, "server port")
	jaPack   = flag.String("ja-pack", "", "Japanese reading pack (japanese-ipa-*.dict) to install after import; empty skips it")
	keep     = flag.Bool("keep-parts", false, "keep zip parts after importing them (default deletes each one to save disk)")
	label    = flag.String("label", "", "name of this run in the report (default: email count)")
	maxCaseS = flag.Float64("case-seconds", 20, "time budget per query case; slow cases run fewer than -n times")
	reps     = flag.Int("n", 25, "timed requests per query case")
	summary  = flag.String("summarize", "", "instead of running, print one Markdown table comparing every <dir>/*/results.json")
)

type manifest struct {
	Emails      int            `json:"emails"`
	Attachments int            `json:"attachments"`
	EMLBytes    int64          `json:"eml_bytes"`
	ZipEntries  int            `json:"zip_entries"`
	ByLang      map[string]int `json:"by_lang"`
	Parts       []string       `json:"parts"`
	BusiestSHA  string         `json:"busiest_sha"`
	ZipSHA      string         `json:"zip_sha"`
	ZipIdx      int            `json:"zip_idx"`
	ZipEntriesN int            `json:"zip_entries_n"`
	LargestSHA  string         `json:"largest_sha"`
	LargestIdx  int            `json:"largest_idx"`
	LargestSize int            `json:"largest_size"`
	ZhProbeHits int            `json:"zh_probe_hits"`
	JaProbeHits int            `json:"ja_probe_hits"`
}

type job struct {
	Part      string  `json:"part"`
	UploadS   float64 `json:"upload_s"`
	TotalS    float64 `json:"total_s"`
	Processed int     `json:"processed"`
	Errors    int     `json:"errors"`
	Status    string  `json:"status"`
}

type query struct {
	Group string `json:"group"`
	Label string `json:"label"`
	Path  string `json:"path"`
	// FirstMS is the median of requests made right after a write, so the
	// server's search cache can't answer them: what typing a new search
	// costs. MedianMS is a repeat of the same request (paging back to it).
	FirstMS  float64 `json:"first_ms,omitempty"`
	MedianMS float64 `json:"median_ms"`
	P95MS    float64 `json:"p95_ms"`
	Runs     int     `json:"runs"`
	Hits     *int    `json:"hits,omitempty"`
}

type results struct {
	Label        string         `json:"label"`
	When         string         `json:"when"`
	Version      string         `json:"version"`
	Machine      map[string]any `json:"machine"`
	Mail         map[string]any `json:"mail"`
	ColdStartS   float64        `json:"cold_start_empty_s"`
	IdleRSSEmpty float64        `json:"idle_rss_empty_mb"`
	Import       map[string]any `json:"import"`
	Disk         map[string]any `json:"disk"`
	StartFullS   float64        `json:"start_full_s"`
	IdleRSSFull  float64        `json:"idle_rss_full_mb"`
	Japanese     map[string]any `json:"japanese,omitempty"`
	Queries      []query        `json:"queries"`
	RSSAfter     float64        `json:"rss_after_queries_mb"`
	PeakRSS      float64        `json:"peak_rss_overall_mb"`
}

// running is the server started last, stopped if the run fails.
var running *exec.Cmd

func must(err error) {
	if err != nil {
		if running != nil && running.Process != nil {
			running.Process.Kill()
		}
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

func env() []string {
	return append(os.Environ(), "HOME="+*home, "LOCAL_EML_KEYRING=off")
}

func base() string { return filepath.Join(*home, ".local-eml") }

func rssKB(pid int, field string) int {
	f, err := os.Open(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), field+":"); ok {
			n, _ := strconv.Atoi(strings.Fields(v)[0])
			return n
		}
	}
	return 0
}

func mb(kb int) float64 { return round1(float64(kb) / 1024) }

func round1(f float64) float64 { return float64(int64(f*10+0.5)) / 10 }
func round2(f float64) float64 { return float64(int64(f*100+0.5)) / 100 }

type server struct {
	cmd *exec.Cmd
	tok string
}

func start() (*server, float64) {
	if res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", *port)); err == nil {
		res.Body.Close()
		must(fmt.Errorf("something already answers on port %d; stop it or pass -port", *port))
	}
	t0 := time.Now()
	cmd := exec.Command(*bin, "serve", "--port", strconv.Itoa(*port))
	cmd.Env = env()
	logf, err := os.OpenFile(filepath.Join(*outDir, "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	must(err)
	cmd.Stdout, cmd.Stderr = logf, logf
	must(cmd.Start())
	running = cmd
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	for {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", *port))
		if err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				break
			}
		}
		select {
		case <-exited:
			must(fmt.Errorf("server exited during startup; see %s/server.log", *outDir))
		case <-time.After(20 * time.Millisecond):
		}
	}
	took := time.Since(t0).Seconds()
	tc := exec.Command(*bin, "token")
	tc.Env = env()
	out, err := tc.Output()
	if err != nil {
		must(fmt.Errorf("local-eml token: %w", err))
	}
	f := strings.Fields(string(out))
	return &server{cmd: cmd, tok: f[len(f)-1]}, round2(took)
}

func (s *server) stop() {
	s.cmd.Process.Signal(os.Interrupt)
	done := make(chan struct{})
	go func() { s.cmd.Process.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		s.cmd.Process.Kill()
	}
}

func (s *server) req(method, path string, body io.Reader, ctype string) (int, []byte) {
	r, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", *port, path), body)
	must(err)
	r.Header.Set("Authorization", "Bearer "+s.tok)
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	res, err := http.DefaultClient.Do(r)
	must(err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (s *server) get(path string) (int, []byte) { return s.req("GET", path, nil, "") }

// sample tracks the peak RSS of the server while an import runs.
func sample(pid int, stop chan struct{}) *atomic.Int64 {
	var peak atomic.Int64
	go func() {
		for {
			if v := int64(rssKB(pid, "VmRSS")); v > peak.Load() {
				peak.Store(v)
			}
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	return &peak
}

func upload(s *server, part string) string {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		f, err := os.Open(part)
		if err != nil {
			pw.CloseWithError(err)
			return
		}
		defer f.Close()
		w, _ := mw.CreateFormFile("file", filepath.Base(part))
		if _, err := io.Copy(w, f); err != nil {
			pw.CloseWithError(err)
			return
		}
		pw.CloseWithError(mw.Close())
	}()
	st, b := s.req("POST", "/api/imports", pr, mw.FormDataContentType())
	if st/100 != 2 {
		must(fmt.Errorf("upload %s: %d %s", part, st, b))
	}
	var r struct {
		ID string `json:"import_id"`
	}
	must(json.Unmarshal(b, &r))
	return r.ID
}

func du(path string) int64 {
	var n int64
	filepath.Walk(path, func(_ string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			n += fi.Size()
		}
		return nil
	})
	return n
}

func timeCase(s *server, path string) (med, p95 float64, runs int, body []byte) {
	for i := 0; i < 3; i++ {
		st, b := s.get(path)
		if st != 200 {
			must(fmt.Errorf("%s: %d %s", path, st, b[:min(len(b), 200)]))
		}
		body = b
	}
	var ds []float64
	budget := time.Now().Add(time.Duration(*maxCaseS * float64(time.Second)))
	for i := 0; i < *reps && (i < 5 || time.Now().Before(budget)); i++ {
		t := time.Now()
		s.get(path)
		ds = append(ds, float64(time.Since(t).Microseconds())/1000)
	}
	sort.Float64s(ds)
	p := int(float64(len(ds))*0.95+0.5) - 1
	return round2(ds[len(ds)/2]), round2(ds[max(p, 0)]), len(ds), body
}

// timeFirst times path right after marking one email read and then unread,
// which moves the counter the search cache checks, so every request misses.
func timeFirst(s *server, path, sha string) float64 {
	var ds []float64
	budget := time.Now().Add(time.Duration(*maxCaseS * float64(time.Second)))
	for i := 0; i < 9 && (i < 3 || time.Now().Before(budget)); i++ {
		s.req("PUT", "/api/emails/"+sha+"/read", nil, "")
		s.req("DELETE", "/api/emails/"+sha+"/read", nil, "")
		// The library asks for the hint right after the list, which has
		// just cached the search itself; only the by:sound search is new.
		if rest, ok := strings.CutPrefix(path, "/api/emails/sound-extra?"); ok {
			s.get("/api/emails?limit=50&" + rest)
		}
		t := time.Now()
		s.get(path)
		ds = append(ds, float64(time.Since(t).Microseconds())/1000)
	}
	sort.Float64s(ds)
	return round2(ds[len(ds)/2])
}

func main() {
	flag.Parse()
	if *summary != "" {
		summarize(*summary)
		return
	}
	if *dataDir == "" || *home == "" {
		must(fmt.Errorf("-data and -home are required"))
	}
	must(os.MkdirAll(*outDir, 0o755))
	os.Remove(filepath.Join(*outDir, "server.log"))
	var m manifest
	b, err := os.ReadFile(filepath.Join(*dataDir, "manifest.json"))
	must(err)
	must(json.Unmarshal(b, &m))
	must(os.RemoveAll(*home))
	must(os.MkdirAll(*home, 0o755))

	res := results{Label: *label, When: time.Now().UTC().Format(time.RFC3339), Machine: machine()}
	if res.Label == "" {
		res.Label = humanCount(m.Emails)
	}
	if out, err := exec.Command(*bin, "version").Output(); err == nil {
		res.Version = strings.TrimSpace(string(out))
	}
	res.Mail = map[string]any{"emails": m.Emails, "attachments": m.Attachments, "zip_entries": m.ZipEntries,
		"eml_bytes": m.EMLBytes, "by_lang": m.ByLang, "zh_probe_hits": m.ZhProbeHits, "ja_probe_hits": m.JaProbeHits}

	// ---- import into an empty library ----
	s, cold := start()
	res.ColdStartS = cold
	time.Sleep(time.Second)
	res.IdleRSSEmpty = mb(rssKB(s.cmd.Process.Pid, "VmRSS"))
	stop := make(chan struct{})
	peak := sample(s.cmd.Process.Pid, stop)
	var jobs []job
	tAll := time.Now()
	for _, part := range m.Parts {
		t0 := time.Now()
		id := upload(s, part)
		up := time.Since(t0).Seconds()
		var st struct {
			Status    string `json:"status"`
			Processed int    `json:"processed"`
			Errors    int    `json:"errors"`
		}
		for {
			_, b := s.get("/api/imports/" + id)
			must(json.Unmarshal(b, &st))
			if st.Status == "done" || st.Status == "error" || st.Status == "canceled" {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		j := job{Part: filepath.Base(part), UploadS: round2(up), TotalS: round2(time.Since(t0).Seconds()),
			Processed: st.Processed, Errors: st.Errors, Status: st.Status}
		jobs = append(jobs, j)
		fmt.Printf("  import %s: %d emails in %.1fs (%s)\n", j.Part, j.Processed, j.TotalS, j.Status)
		if !*keep {
			os.Remove(part)
		}
	}
	wall := time.Since(tAll).Seconds()
	close(stop)
	errs := 0
	for _, j := range jobs {
		errs += j.Errors
	}
	res.Import = map[string]any{"jobs": jobs, "wall_s": round1(wall),
		"emails_per_s": round1(float64(m.Emails) / wall),
		"mb_per_s":     round1(float64(m.EMLBytes) / (1 << 20) / wall),
		"peak_rss_mb":  mb(int(peak.Load())), "errors": errs}
	s.stop()
	res.Disk = map[string]any{"total_bytes": du(base()), "eml_input_bytes": m.EMLBytes}
	if ents, err := os.ReadDir(base()); err == nil {
		for _, e := range ents {
			res.Disk[e.Name()+"_bytes"] = du(filepath.Join(base(), e.Name()))
		}
	}

	// ---- Japanese pack: readings are added at startup for mail without them ----
	if *jaPack != "" {
		must(os.MkdirAll(filepath.Join(base(), "packs"), 0o700))
		src, err := os.ReadFile(*jaPack)
		must(err)
		must(os.WriteFile(filepath.Join(base(), "packs", filepath.Base(*jaPack)), src, 0o600))
	}

	// ---- restart on the full library ----
	s, res.StartFullS = start()
	if *jaPack != "" {
		t0 := time.Now()
		var st struct {
			Japanese struct {
				Installed bool   `json:"installed"`
				Indexing  bool   `json:"indexing"`
				Read      int    `json:"read"`
				Error     string `json:"error"`
			} `json:"japanese"`
		}
		seen := false
		for {
			_, b := s.get("/api/search-settings")
			must(json.Unmarshal(b, &st))
			seen = seen || st.Japanese.Indexing
			if !st.Japanese.Indexing && (seen || st.Japanese.Read > 0 || time.Since(t0) > 10*time.Second) {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		res.Japanese = map[string]any{"installed": st.Japanese.Installed, "readings_s": round1(time.Since(t0).Seconds()),
			"emails_with_reading": st.Japanese.Read, "error": st.Japanese.Error}
		fmt.Printf("  japanese readings: %d emails in %.1fs\n", st.Japanese.Read, time.Since(t0).Seconds())
	}
	time.Sleep(3 * time.Second)
	res.IdleRSSFull = mb(rssKB(s.cmd.Process.Pid, "VmRSS"))

	// ---- queries ----
	q := url.QueryEscape
	lib := func(query string) string { return "/api/emails?limit=50&q=" + q(query) }
	cases := [][3]string{
		{"Library", "Browse newest (no search)", "/api/emails?limit=50"},
		{"Library", "Browse, grouped by conversation", "/api/emails?limit=50&group=thread"},
		{"Library", "Browse oldest first", "/api/emails?limit=50&sort=date&order=asc"},
		{"Library", "Deep page (offset 5,000)", "/api/emails?limit=50&offset=5000"},
		{"Search", "Common English word (invoice)", lib("invoice")},
		{"Search", "Common word, grouped", lib("invoice") + "&group=thread"},
		{"Search", "Two words (budget review)", lib("budget review")},
		{"Search", "Korean word (청구서)", lib("청구서")},
		{"Search", "Korean 초성 (ㅊㄱㅅ)", lib("ㅊㄱㅅ")},
		{"Search", "Chinese 2 chars mid-sentence (预算)", lib("预算")},
		{"Search", "Chinese rare term (量子)", lib("量子")},
		{"Search", "Japanese 2 chars mid-sentence (見積)", lib("見積")},
		{"Search", "Japanese rare term (札幌)", lib("札幌")},
		{"Search", "Chinese 1 char (会)", lib("会")},
		{"Search", "Pinyin by:sound (liangzi)", lib("liangzi by:sound")},
		{"Search", "Pinyin initials by:sound (lzjs)", lib("lzjs by:sound")},
		{"Search", "Pinyin common (beijing by:sound)", lib("beijing by:sound")},
		{"Search", "Japanese reading by:sound (sapporo)", lib("sapporo by:sound")},
		{"Search", "Latin word with sound hint (beijing)", lib("beijing")},
		{"Search", "No match (nomatchxyz)", lib("nomatchxyz")},
		{"Search", "Pronunciation hint after the list (invoice)", "/api/emails/sound-extra?q=invoice"},
		{"Search", "Operators (from:kim has:attachment after:2022)", lib("from:kim has:attachment after:2022")},
		{"Search", "Word + operators (invoice before:2021)", lib("invoice before:2021")},
		{"Search", "filename:pdf", lib("filename:pdf")},
		{"Search", "filename:, rare name", lib("filename:zebra-ledger")},
		{"Search", "Name only inside zips (감사증빙)", lib("감사증빙")},
		{"Attachments", "First page", "/api/attachments?limit=50"},
		{"Attachments", "Sort by size", "/api/attachments?limit=50&sort=size&order=desc"},
		{"Attachments", "Type filter = PDF", "/api/attachments?limit=50&kind=pdf"},
		{"Attachments", "Last page", fmt.Sprintf("/api/attachments?limit=50&offset=%d", max(m.Attachments-50, 0))},
		{"Attachments", "Name search (보고서)", "/api/attachments?limit=50&q=" + q("보고서")},
		{"Attachments", "Name search, rare (zebra-ledger)", "/api/attachments?limit=50&q=zebra-ledger"},
		{"Other pages", "Contacts", "/api/contacts"},
		{"Other pages", "Stats", "/api/stats"},
		{"Open email", "Busiest email's parts", "/api/emails/" + m.BusiestSHA + "/parts"},
		{"Open email", fmt.Sprintf("List files in biggest zip (%d)", m.ZipEntriesN),
			fmt.Sprintf("/api/emails/%s/attachments/%d/entries", m.ZipSHA, m.ZipIdx)},
	}
	for _, c := range cases {
		med, p95, runs, body := timeCase(s, c[2])
		qr := query{Group: c[0], Label: c[1], Path: c[2], MedianMS: med, P95MS: p95, Runs: runs}
		if strings.HasPrefix(c[2], "/api/emails?") || strings.HasPrefix(c[2], "/api/emails/sound-extra?") {
			qr.FirstMS = timeFirst(s, c[2], m.BusiestSHA)
		}
		var j struct {
			Total *int `json:"total"`
		}
		if json.Unmarshal(body, &j) == nil && j.Total != nil {
			qr.Hits = j.Total
		}
		res.Queries = append(res.Queries, qr)
		hits := ""
		if qr.Hits != nil {
			hits = fmt.Sprintf(" (%d hits)", *qr.Hits)
		}
		fmt.Printf("  %-12s %-48s first %9.1f ms, repeat %9.1f ms%s\n", c[0], c[1], qr.FirstMS, med, hits)
	}
	res.RSSAfter = mb(rssKB(s.cmd.Process.Pid, "VmRSS"))
	res.PeakRSS = mb(rssKB(s.cmd.Process.Pid, "VmHWM"))
	s.stop()

	out, _ := json.MarshalIndent(res, "", "  ")
	must(os.WriteFile(filepath.Join(*outDir, "results.json"), out, 0o644))
	must(os.WriteFile(filepath.Join(*outDir, "results.md"), []byte(markdown(res)), 0o644))
	fmt.Println("  wrote", filepath.Join(*outDir, "results.md"))
}

func humanCount(n int) string {
	switch {
	case n >= 1_000_000 && n%1_000_000 == 0:
		return fmt.Sprintf("%dm", n/1_000_000)
	case n >= 1000 && n%1000 == 0:
		return fmt.Sprintf("%dk", n/1000)
	}
	return strconv.Itoa(n)
}

func machine() map[string]any {
	m := map[string]any{"cpus": cpuCount()}
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "model name"); ok {
				m["cpu"] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), ":"))
				break
			}
		}
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		f := strings.Fields(string(b))
		if len(f) > 1 {
			kb, _ := strconv.Atoi(f[1])
			m["mem_gb"] = round1(float64(kb) / (1 << 20))
		}
	}
	return m
}

func cpuCount() int {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return 0
	}
	return bytes.Count(b, []byte("\nprocessor")) + 1
}

func markdown(r results) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# local-eml benchmark: %s emails\n\n", r.Label)
	fmt.Fprintf(&b, "%s · %s · %v CPUs (%v) · %v GB RAM\n\n", r.When, r.Version, r.Machine["cpus"], r.Machine["cpu"], r.Machine["mem_gb"])
	langs := ""
	if l, ok := r.Mail["by_lang"].(map[string]int); ok {
		langs = fmt.Sprintf("%d en/ko, %d zh, %d ja", l["mixed"], l["zh"], l["ja"])
	}
	fmt.Fprintf(&b, "Mail: %v emails (%s), %v attachments, %v files inside zips, %.2f GB of .eml\n\n",
		r.Mail["emails"], langs, r.Mail["attachments"], r.Mail["zip_entries"], float64(r.Mail["eml_bytes"].(int64))/1e9)
	b.WriteString("| Startup and import | |\n|---|---:|\n")
	fmt.Fprintf(&b, "| Start, empty library | %.2f s |\n| Idle memory, empty | %.0f MB |\n", r.ColdStartS, r.IdleRSSEmpty)
	fmt.Fprintf(&b, "| Import wall time | %v s |\n| Import speed | %v emails/s, %v MB/s |\n| Peak memory while importing | %v MB |\n| Import errors | %v |\n",
		r.Import["wall_s"], r.Import["emails_per_s"], r.Import["mb_per_s"], r.Import["peak_rss_mb"], r.Import["errors"])
	fmt.Fprintf(&b, "| Library on disk | %.2f GB (database %.0f MB) |\n", float64(r.Disk["total_bytes"].(int64))/1e9, float64(asInt64(r.Disk["db_bytes"]))/1e6)
	fmt.Fprintf(&b, "| Start, full library | %.2f s |\n| Idle memory, full | %.0f MB |\n", r.StartFullS, r.IdleRSSFull)
	if r.Japanese != nil {
		fmt.Fprintf(&b, "| Japanese readings for existing mail | %v s (%v emails) |\n", r.Japanese["readings_s"], r.Japanese["emails_with_reading"])
	}
	fmt.Fprintf(&b, "| Memory after queries / peak | %.0f / %.0f MB |\n\n", r.RSSAfter, r.PeakRSS)
	b.WriteString("| Area | Request | First | Repeat | Repeat p95 | Hits |\n|---|---|---:|---:|---:|---:|\n")
	for _, q := range r.Queries {
		hits := ""
		if q.Hits != nil {
			hits = strconv.Itoa(*q.Hits)
		}
		first := "–"
		if q.FirstMS > 0 {
			first = ms(q.FirstMS)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", q.Group, q.Label, first, ms(q.MedianMS), ms(q.P95MS), hits)
	}
	b.WriteString("\nFirst: a new search, right after a change to the library so the search cache can't answer (median of up to 9). Repeat: the same request again, e.g. paging back (median of up to 25 after 3 warm-ups).\n")
	return b.String()
}

func asInt64(v any) int64 {
	if n, ok := v.(int64); ok {
		return n
	}
	return 0
}

func ms(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.2f s", v/1000)
	}
	if v >= 10 {
		return fmt.Sprintf("%.0f ms", v)
	}
	return fmt.Sprintf("%.1f ms", v)
}

// summarize prints the runs under dir side by side, smallest first.
func summarize(dir string) {
	paths, _ := filepath.Glob(filepath.Join(dir, "*", "results.json"))
	var runs []results
	for _, p := range paths {
		b, err := os.ReadFile(p)
		must(err)
		var r results
		must(json.Unmarshal(b, &r))
		runs = append(runs, r)
	}
	if len(runs) == 0 {
		must(fmt.Errorf("no results.json under %s", dir))
	}
	emails := func(r results) float64 { v, _ := r.Mail["emails"].(float64); return v }
	sort.Slice(runs, func(i, j int) bool { return emails(runs[i]) < emails(runs[j]) })
	var b strings.Builder
	r0 := runs[0]
	fmt.Fprintf(&b, "# local-eml benchmark\n\n%s · %s · %v CPUs (%v) · %v GB RAM\n\n", r0.When, r0.Version, r0.Machine["cpus"], r0.Machine["cpu"], r0.Machine["mem_gb"])
	row := func(cells ...string) { b.WriteString("| " + strings.Join(cells, " | ") + " |\n") }
	head := []string{"", ""}
	sep := []string{"---", "---"}
	for _, r := range runs {
		head = append(head, r.Label)
		sep = append(sep, "---:")
	}
	row(head...)
	row(sep...)
	line := func(group, label string, f func(r results) string) {
		c := []string{group, label}
		for _, r := range runs {
			c = append(c, f(r))
		}
		row(c...)
	}
	num := func(v any) float64 { f, _ := v.(float64); return f }
	line("Import", "Wall time", func(r results) string { return dur(num(r.Import["wall_s"])) })
	line("Import", "Emails/s", func(r results) string { return fmt.Sprint(r.Import["emails_per_s"]) })
	line("Import", "Peak memory", func(r results) string { return fmt.Sprintf("%v MB", r.Import["peak_rss_mb"]) })
	line("Import", "Errors", func(r results) string { return fmt.Sprint(r.Import["errors"]) })
	line("Disk", "Mail in / library", func(r results) string {
		return fmt.Sprintf("%.2f / %.2f GB", num(r.Disk["eml_input_bytes"])/1e9, num(r.Disk["total_bytes"])/1e9)
	})
	line("Disk", "Database", func(r results) string { return fmt.Sprintf("%.0f MB", num(r.Disk["db_bytes"])/1e6) })
	line("Startup", "Start, full library", func(r results) string { return fmt.Sprintf("%.2f s", r.StartFullS) })
	line("Startup", "Idle memory, full", func(r results) string { return fmt.Sprintf("%.0f MB", r.IdleRSSFull) })
	line("Startup", "Japanese readings added", func(r results) string {
		if r.Japanese == nil {
			return "–"
		}
		return dur(num(r.Japanese["readings_s"]))
	})
	for i, q := range r0.Queries {
		line(q.Group, q.Label, func(r results) string {
			if i >= len(r.Queries) {
				return "–"
			}
			if x := r.Queries[i]; x.FirstMS > 0 {
				return ms(x.FirstMS) + " / " + ms(x.MedianMS)
			}
			return ms(r.Queries[i].MedianMS)
		})
	}
	line("Memory", "After queries / peak", func(r results) string { return fmt.Sprintf("%.0f / %.0f MB", r.RSSAfter, r.PeakRSS) })
	b.WriteString("\nLibrary and search rows show first / repeat: a new search right after a change to the library (the search cache can't answer), then the same request again. Other rows are repeats. All are medians, measured from the client.\n")
	fmt.Print(b.String())
}

func dur(s float64) string {
	if s >= 120 {
		return fmt.Sprintf("%.1f min", s/60)
	}
	return fmt.Sprintf("%.1f s", s)
}
