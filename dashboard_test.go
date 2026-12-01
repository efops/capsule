package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func dashboardFor(t *testing.T) (*dashboard, func(path string, edit func(*http.Request)) *httptest.ResponseRecorder) {
	t.Helper()
	d := &dashboard{key: "0123456789abcdef0123456789abcdef", files: map[string]*telemetryFile{}}
	ask := func(path string, edit func(*http.Request)) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7070"+path, nil)
		r.AddCookie(&http.Cookie{Name: dashboardCookie, Value: d.key})
		if edit != nil {
			edit(r)
		}
		w := httptest.NewRecorder()
		d.ServeHTTP(w, r)
		return w
	}
	return d, ask
}

// The dashboard reads for whoever started it, and for nobody else.
func TestDashboardAnswersOnlyItsOwner(t *testing.T) {
	t.Setenv("CAPSULE_DATA", t.TempDir())
	t.Setenv("CAPSULE_CONFIG", t.TempDir())
	d, ask := dashboardFor(t)
	if w := ask("/api/overview", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"capsules":[]`) {
		t.Fatalf("its owner was not answered: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(configDir(), "host.key")); err == nil {
		t.Fatal("looking at the dashboard made the host's secret")
	}
	for name, edit := range map[string]func(*http.Request){
		"no cookie":                 func(r *http.Request) { r.Header.Del("Cookie") },
		"another run's cookie":      func(r *http.Request) { r.Header.Set("Cookie", dashboardCookie+"=ffffffffffffffffffffffffffffffff") },
		"another name":              func(r *http.Request) { r.Host = "capsule.example:7070" },
		"a name that resolves here": func(r *http.Request) { r.Host = "127.0.0.1.example:7070" },
		"no port":                   func(r *http.Request) { r.Host = "evil.example" },
	} {
		if w := ask("/api/overview", edit); w.Code != http.StatusForbidden {
			t.Errorf("%s: answered with %d", name, w.Code)
		}
	}
	for _, host := range []string{"localhost:7070", "[::1]:7070", "127.0.0.1:9"} {
		if w := ask("/api/overview", func(r *http.Request) { r.Host = host }); w.Code != 200 {
			t.Errorf("asked as %s: %d", host, w.Code)
		}
	}
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		if w := ask("/api/overview", func(r *http.Request) { r.Method = method }); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: answered with %d", method, w.Code)
		}
	}
	// The key in the address becomes a cookie and leaves the address.
	w := ask("/?key="+d.key, func(r *http.Request) { r.Header.Del("Cookie") })
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" || !strings.Contains(w.Header().Get("Set-Cookie"), "HttpOnly") || !strings.Contains(w.Header().Get("Set-Cookie"), "SameSite=Strict") {
		t.Fatalf("the key was not exchanged for a cookie: %d %v", w.Code, w.Header())
	}
	if w := ask("/?key=wrong", func(r *http.Request) { r.Header.Del("Cookie") }); w.Code != http.StatusForbidden || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("a wrong key was accepted")
	}
	w = ask("/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "<title>capsule dashboard</title>") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatal("the page was not served, or without its policy")
	}
	if strings.Contains(w.Body.String(), "http://") && !strings.Contains(w.Body.String(), "http://www.w3.org/2000/svg") || strings.Contains(w.Body.String(), "https://") {
		t.Fatal("the page refers to something outside itself")
	}
	for _, path := range []string{"/api/capsule?name=../../etc", "/api/capsule?name=", "/api/capsule?name=UPPER"} {
		if w := ask(path, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: answered with %d", path, w.Code)
		}
	}
	if w := ask("/elsewhere", nil); w.Code != http.StatusNotFound {
		t.Error("an unknown path was answered")
	}
}

// What the dashboard shows is what was measured: added up across instances
// that ran together, not across those that ran one after the other; and it
// picks up what is written while it runs.
func TestDashboardFigures(t *testing.T) {
	t.Setenv("CAPSULE_DATA", t.TempDir())
	t.Setenv("CAPSULE_CONFIG", t.TempDir())
	dir := telemetryDir("web")
	must(t, os.MkdirAll(dir, 0o700))
	now := time.Now().Unix()
	file := filepath.Join(dir, time.Unix(now, 0).UTC().Format("20060102")+".jsonl")
	var lines []string
	line := func(format string, a ...any) { lines = append(lines, fmt.Sprintf(format, a...)) }
	// Two instances together for five minutes, then a third alone after the first two ended.
	for t := now - 600; t < now-300; t += 10 {
		line(`{"t":%d,"i":"a","cpu":0.5,"mem":%d,"lim":%d,"pids":3,"wb":1048576}`, t, 100<<20, 400<<20)
		line(`{"t":%d,"i":"b","cpu":0.25,"mem":%d,"lim":%d,"pids":2}`, t, 50<<20, 400<<20)
	}
	line(`{"t":%d,"i":"a","ev":"exit","exit":0}`, now-300)
	line(`{"t":%d,"i":"b","ev":"exit","exit":3}`, now-300)
	line(`{"t":%d,"i":"c","ev":"start"}`, now-290)
	for t := now - 290; t <= now-5; t += 10 {
		line(`{"t":%d,"i":"c","cpu":0.1,"mem":%d,"lim":%d,"pids":1}`, t, 20<<20, 400<<20)
	}
	must(t, os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600))

	_, ask := dashboardFor(t)
	var o dashboardOverview
	must(t, json.Unmarshal(ask("/api/overview?since=900", nil).Body.Bytes(), &o))
	if len(o.Capsules) != 1 || o.Capsules[0].Name != "web" {
		t.Fatalf("the overview lists %v", o.Capsules)
	}
	c := o.Capsules[0]
	if !c.Running || c.CPU != 0.1 || c.Mem != 20<<20 || c.Pids != 1 || c.Limit != 400<<20 {
		t.Fatalf("now: running %v, %.2f cores, %d bytes, %d processes: only instance c is still there", c.Running, c.CPU, c.Mem, c.Pids)
	}
	if c.Digest.Exits != 2 || c.Digest.Failures != 1 {
		t.Fatalf("the period's exits: %d, %d of them failures", c.Digest.Exits, c.Digest.Failures)
	}

	var d dashboardDetail
	must(t, json.Unmarshal(ask("/api/capsule?name=web&since=900", nil).Body.Bytes(), &d))
	l := d.Lines
	if len(l.CPU) != dashboardPoints || l.Limit != 400<<20 {
		t.Fatalf("%d points, limit %d", len(l.CPU), l.Limit)
	}
	at := func(t int64) int { return min(int(float64(t-l.From)/l.Step), dashboardPoints-1) }
	together, alone, before := at(now-450), at(now-150), at(now-800)
	if l.CPU[before] != nil {
		t.Fatal("a step in which nothing was measured is not empty")
	}
	near := func(got *float64, want float64) bool {
		return got != nil && *got >= want*(1-1e-9) && *got <= want*(1+1e-9)
	}
	find := func(of []*float64, around int) *float64 { // the nearest step that holds a measurement
		for off := 0; off < 5; off++ {
			for _, i := range []int{around + off, around - off} {
				if i >= 0 && i < len(of) && of[i] != nil {
					return of[i]
				}
			}
		}
		return nil
	}
	if !near(find(l.CPU, together), 0.75) || !near(find(l.Mem, together), 150<<20) || !near(find(l.Pids, together), 5) {
		t.Fatalf("two instances together: %v cores, %v bytes, %v processes", *find(l.CPU, together), *find(l.Mem, together), *find(l.Pids, together))
	}
	if !near(find(l.CPU, alone), 0.1) || !near(find(l.Mem, alone), 20<<20) {
		t.Fatalf("the third alone: %v cores, %v bytes", *find(l.CPU, alone), *find(l.Mem, alone))
	}
	if w := find(l.Write, together); !near(w, 1048576.0/10) {
		t.Fatalf("a megabyte every ten seconds is shown as %v bytes a second", *w)
	}
	for i, v := range l.CPU { // nowhere are the three added up, though a wide step may hold all of them
		if v != nil && *v > 0.75+1e-9 {
			t.Fatalf("step %d shows %.2f cores: instances that ran one after the other were added up", i, *v)
		}
	}
	if len(d.Events) != 3 || d.Events[1].Event != "exit" || d.Events[1].Exit == nil || *d.Events[1].Exit != 3 {
		t.Fatalf("events: %+v", d.Events)
	}

	// A line written while the dashboard runs is there at the next look; half a line is not, until it is whole.
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	fmt.Fprintf(f, `{"t":%d,"i":"c","cpu":2.5,"mem":%d,"lim":%d,"pids":9}`+"\n"+`{"t":%d,"i":"c","cpu":9`, now, 30<<20, 400<<20, now+1)
	f.Close()
	must(t, json.Unmarshal(ask("/api/overview?since=900", nil).Body.Bytes(), &o))
	if c := o.Capsules[0]; c.CPU != 2.5 || c.Pids != 9 {
		t.Fatalf("after a new line: %.2f cores, %d processes", c.CPU, c.Pids)
	}
}
