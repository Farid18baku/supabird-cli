package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fake struct {
	srv   *httptest.Server
	calls []string
	hits  map[string]int
}

func newApp(t *testing.T, h func(w http.ResponseWriter, r *http.Request, f *fake)) (*App, *bytes.Buffer, *bytes.Buffer, *fake) {
	t.Helper()
	f := &fake{hits: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sb_live_test" {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":"invalid_api_key","message":"bad"}`))
			return
		}
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		f.hits[r.Method+" "+r.URL.Path]++
		w.Header().Set("Content-Type", "application/json")
		h(w, r, f)
	}))
	t.Cleanup(f.srv.Close)
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	app := &App{Out: out, Err: errb, In: strings.NewReader(""), Getenv: func(string) string { return "" },
		Client: &Client{BaseURL: f.srv.URL, Key: "sb_live_test", Sleep: func(time.Duration) {}}}
	return app, out, errb, f
}

func TestMe(t *testing.T) {
	app, out, _, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		w.Write([]byte(`{"name":"Mike","x_username":"mike","plan":"pro","social_sets_count":1,"handles":[{"network":"x","username":"mike"}],"auth":{"type":"api_key"}}`))
	})
	if code := app.Run([]string{"me"}); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "pro") || !strings.Contains(out.String(), "api_key") || !strings.Contains(out.String(), "@mike (x)") {
		t.Fatal(out.String())
	}
}

func TestScheduleNextSlotDefault(t *testing.T) {
	var body map[string]any
	app, out, _, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(201)
		w.Write([]byte(`{"id":"p1","status":"scheduled","scheduled_at":"2027-01-01T09:00:00Z","social_set":{"id":"s1","name":"Main"}}`))
	})
	if code := app.Run([]string{"schedule", "hello world", "--social-set", "s1"}); code != 0 {
		t.Fatal(code)
	}
	if body["next_slot"] != true || body["text"] != "hello world" || body["social_set"] != "s1" || body["scheduled_at"] != nil {
		t.Fatalf("%v", body)
	}
	if !strings.Contains(out.String(), "p1") || !strings.Contains(out.String(), "set: Main") {
		t.Fatal(out.String())
	}
}

func TestScheduleAt(t *testing.T) {
	var body map[string]any
	app, _, _, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(201)
		w.Write([]byte(`{"id":"p2"}`))
	})
	at := time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)
	if code := app.Run([]string{"schedule", "--at", at, "later"}); code != 0 {
		t.Fatal(code)
	}
	if body["scheduled_at"] != at || body["next_slot"] != nil {
		t.Fatalf("%v", body)
	}
}

func TestScheduleRejectsPastAndBadTime(t *testing.T) {
	app, _, errb, f := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {})
	if app.Run([]string{"schedule", "x", "--at", "2020-01-01T00:00:00Z"}) == 0 {
		t.Fatal("past accepted")
	}
	if app.Run([]string{"schedule", "x", "--at", "tomorrow"}) == 0 {
		t.Fatal("bad time accepted")
	}
	if len(f.calls) != 0 || !strings.Contains(errb.String(), "ISO 8601") {
		t.Fatal(f.calls, errb.String())
	}
}

func TestSchedule202Job(t *testing.T) {
	app, out, _, f := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		switch r.URL.Path {
		case "/posts":
			w.WriteHeader(202)
			w.Write([]byte(`{"job_id":"j1"}`))
		case "/jobs/j1":
			if f.hits["GET /jobs/j1"] < 2 {
				w.Write([]byte(`{"id":"j1","status":"running"}`))
				return
			}
			w.Write([]byte(`{"id":"j1","status":"completed","result":{"id":"p9","scheduled_at":"2027-02-02T10:00:00Z","social_set":"s"}}`))
		}
	})
	if code := app.Run([]string{"schedule", "slow"}); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "p9") || f.hits["GET /jobs/j1"] != 2 {
		t.Fatal(out.String(), f.hits)
	}
}

func Test402(t *testing.T) {
	app, _, errb, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		w.WriteHeader(402)
		w.Write([]byte(`{"error":"plan_required","message":"x"}`))
	})
	if app.Run([]string{"scheduled"}) != 1 || !strings.Contains(errb.String(), "SupaBird Pro or trial needed") {
		t.Fatal(errb.String())
	}
}

func Test429RetryAfter(t *testing.T) {
	var slept []time.Duration
	app, out, _, f := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		if f.hits["GET /posts/scheduled"] == 1 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(429)
			w.Write([]byte(`{"error":"rate_limited"}`))
			return
		}
		w.Write([]byte(`{"data":[{"id":"a1","text":"hi there","scheduled_at":"2027-01-01T00:00:00Z"}],"has_more":false}`))
	})
	app.Client.Sleep = func(d time.Duration) { slept = append(slept, d) }
	if code := app.Run([]string{"scheduled"}); code != 0 {
		t.Fatal(code)
	}
	if len(slept) != 1 || slept[0] != 7*time.Second || !strings.Contains(out.String(), "a1") || f.hits["GET /posts/scheduled"] != 2 {
		t.Fatal(slept, out.String())
	}
}

func Test429GivesUp(t *testing.T) {
	app, _, errb, f := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(429)
		w.Write([]byte(`{"error":"rate_limited"}`))
	})
	if app.Run([]string{"published"}) != 1 || f.hits["GET /posts/published"] != 4 || !strings.Contains(errb.String(), "rate limited") {
		t.Fatal(f.hits, errb.String())
	}
}

func TestUnschedule(t *testing.T) {
	app, out, _, f := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) { w.Write([]byte(`{}`)) })
	if app.Run([]string{"unschedule", "abc"}) != 0 || f.calls[0] != "DELETE /posts/abc" || !strings.Contains(out.String(), "abc") {
		t.Fatal(f.calls, out.String())
	}
	if app.Run([]string{"unschedule"}) == 0 {
		t.Fatal("no id accepted")
	}
}

func TestIdeasPolls(t *testing.T) {
	var body map[string]any
	app, out, _, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		switch r.URL.Path {
		case "/ideas":
			json.NewDecoder(r.Body).Decode(&body)
			w.WriteHeader(202)
			w.Write([]byte(`{"job_id":"j2"}`))
		case "/jobs/j2":
			if f.hits["GET /jobs/j2"] == 1 {
				w.Write([]byte(`{"status":"running"}`))
				return
			}
			w.Write([]byte(`{"status":"completed","posts":[{"id":"1","content":"idea one"},{"id":"2","content":"idea two"}]}`))
		}
	})
	if code := app.Run([]string{"ideas", "--count", "5", "--creators", "@a,b", "--style", "creators"}); code != 0 {
		t.Fatal(code)
	}
	if body["writing_style"] != "creators" || body["number_of_posts"] != float64(5) || !strings.Contains(out.String(), "idea two") {
		t.Fatal(body, out.String())
	}
}

func TestJobFailed(t *testing.T) {
	app, _, errb, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		if r.URL.Path == "/ideas" {
			w.WriteHeader(202)
			w.Write([]byte(`{"job_id":"j3"}`))
			return
		}
		w.Write([]byte(`{"status":"failed","error":"boom"}`))
	})
	if app.Run([]string{"ideas"}) != 1 || !strings.Contains(errb.String(), "job failed") {
		t.Fatal(errb.String())
	}
}

func TestSocialSets(t *testing.T) {
	app, out, _, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		w.Write([]byte(`{"data":[{"id":"s1","name":"main","is_default":true,"status":"active"}]}`))
	})
	if app.Run([]string{"social-sets"}) != 0 || !strings.Contains(out.String(), "main (default)") {
		t.Fatal(out.String())
	}
}

func TestLoginSavesKeyAndEnvWins(t *testing.T) {
	app, out, _, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {
		w.Write([]byte(`{"name":"Mike"}`))
	})
	cfg := filepath.Join(t.TempDir(), "sub", "config.json")
	env := map[string]string{"SUPABIRD_CONFIG": cfg}
	app.Getenv = func(k string) string { return env[k] }
	app.In = strings.NewReader("sb_live_test\n")
	if code := app.Run([]string{"login"}); code != 0 {
		t.Fatal(code, out.String())
	}
	if app.apiKey() != "sb_live_test" {
		t.Fatal("key not saved")
	}
	if st, _ := os.Stat(cfg); st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode())
	}
	env["SUPABIRD_API_KEY"] = "from_env"
	if app.apiKey() != "from_env" {
		t.Fatal("env must win")
	}
	app.Run([]string{"logout"})
	delete(env, "SUPABIRD_API_KEY")
	if app.apiKey() != "" {
		t.Fatal("not removed")
	}
}

func TestLoginRejectsBadKey(t *testing.T) {
	app, _, errb, _ := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {})
	app.In = strings.NewReader("wrong\n")
	if app.Run([]string{"login"}) != 1 || !strings.Contains(errb.String(), "not accepted") {
		t.Fatal(errb.String())
	}
}

func TestNoKey(t *testing.T) {
	app := &App{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, In: strings.NewReader(""),
		Getenv: func(k string) string {
			if k == "SUPABIRD_CONFIG" {
				return filepath.Join(os.TempDir(), "does-not-exist-supabird.json")
			}
			return ""
		}}
	if app.Run([]string{"me"}) != 1 || !strings.Contains(app.Err.(*bytes.Buffer).String(), "supabird login") {
		t.Fatal(app.Err.(*bytes.Buffer).String())
	}
}

func TestHelpVersionUnknown(t *testing.T) {
	app, out, _, _ := newApp(t, nil)
	if app.Run([]string{"--version"}) != 0 || !strings.Contains(out.String(), version) {
		t.Fatal(out.String())
	}
	out.Reset()
	if app.Run([]string{"--help"}) != 0 || !strings.Contains(out.String(), "unschedule") {
		t.Fatal("help")
	}
	if app.Run([]string{"nope"}) != 2 {
		t.Fatal("unknown")
	}
}

// untouchable is an app with a saved key, whose API must not be called.
func untouchable(t *testing.T) (*App, *bytes.Buffer, *bytes.Buffer, *fake, string) {
	app, out, errb, f := newApp(t, func(w http.ResponseWriter, r *http.Request, f *fake) {})
	cfg := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfg, []byte(`{"api_key":"sb_live_test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app.Getenv = func(k string) string {
		if k == "SUPABIRD_CONFIG" {
			return cfg
		}
		return ""
	}
	return app, out, errb, f, cfg
}

func mustBeUntouched(t *testing.T, f *fake, cfg string) {
	t.Helper()
	if b, err := os.ReadFile(cfg); err != nil || string(b) != `{"api_key":"sb_live_test"}` {
		t.Fatal("saved key changed", err)
	}
	if len(f.calls) != 0 {
		t.Fatal("API was called", f.calls)
	}
}

func TestHelpAfterAnyCommandDoesNothing(t *testing.T) {
	for _, cmd := range []string{"login", "logout", "me", "social-sets", "schedule", "scheduled", "published", "unschedule", "ideas"} {
		for _, h := range []string{"--help", "-h"} {
			for _, args := range [][]string{{cmd, h}, {cmd, "x", h}} {
				app, out, errb, f, cfg := untouchable(t)
				app.In = strings.NewReader("sb_live_test\n")
				if code := app.Run(args); code != 0 || !strings.Contains(out.String(), "Usage:") || errb.Len() != 0 {
					t.Fatal(args, code, out.String(), errb.String())
				}
				mustBeUntouched(t, f, cfg)
			}
		}
	}
}

func TestUnusedArgumentsStopTheCommand(t *testing.T) {
	for _, args := range [][]string{
		{"login", "sb_live_secret"}, {"logout", "--dry-run"}, {"logout", "help"}, {"logout", "--", "--help"},
		{"me", "x"}, {"social-sets", "x"}, {"scheduled", "5"}, {"published", "x"}, {"ideas", "about pricing"},
		{"schedule", "x", "--at", ""}, {"schedule", "x", "--at="}, {"schedule", "x", "--social-set", " "},
		{"unschedule", ""},
	} {
		app, _, errb, f, cfg := untouchable(t)
		if code := app.Run(args); code != 1 || errb.Len() == 0 {
			t.Fatal(args, code, errb.String())
		}
		if strings.Contains(errb.String(), "sb_live_secret") {
			t.Fatal("key printed", errb.String())
		}
		mustBeUntouched(t, f, cfg)
	}
}

func TestLoginFromPipe(t *testing.T) {
	for _, input := range []string{"sb_live_test\n", "sb_live_test", " sb_live_test \r\n"} {
		app, out, errb, _, _ := untouchable(t)
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		w.WriteString(input)
		w.Close()
		app.In = r
		if code := app.Run([]string{"login"}); code != 0 || !strings.Contains(out.String(), "Signed in") {
			t.Fatal(input, code, errb.String())
		}
		r.Close()
	}
}
