package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var version = "1.0.1"

const usage = `supabird - schedule posts and read your SupaBird account from the terminal

Usage:
  supabird <command> [options]

Commands:
  login                         Save your API key (made in the app: Profile -> API & Apps)
  logout                        Delete the saved key
  me                            Show the account behind your key
  social-sets                   List your social sets
  schedule "<text>"             Schedule a post (next free slot unless --at is given)
      --at <ISO time>           e.g. 2027-01-15T09:30:00Z (future, at most a year ahead)
      --social-set <id|name>    Which social set to post as
  scheduled                     List scheduled posts
  unschedule <id>               Cancel a scheduled post (it moves to Drafts)
  published                     List published posts
  ideas                         Generate post ideas
      --style myStyle|creators  Writing style (default myStyle)
      --creators a,b            X usernames (with --style creators)
      --count 5-20              Number of ideas (default 10)
      --instructions "<text>"   Extra instructions
      --social-set <id|name>
  --help, -h                    Show this help (also after any command)
  --version                     Show the version

Common options for lists: --limit N (default 20), --social-set <id|name>, --json

The key is read from the SUPABIRD_API_KEY environment variable, or from the file
saved by "supabird login". Set SUPABIRD_API_URL to use another API address.
SupaBird: https://supabird.io - API docs: https://api.supabird.io/v1/docs
`

type App struct {
	Out, Err io.Writer
	In       io.Reader
	Getenv   func(string) string
	Client   *Client // set in tests; otherwise built from the key
}

func main() {
	app := &App{Out: os.Stdout, Err: os.Stderr, In: os.Stdin, Getenv: os.Getenv}
	os.Exit(app.Run(os.Args[1:]))
}

func configPath(getenv func(string) string) string {
	if p := getenv("SUPABIRD_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "supabird", "config.json")
}

func (a *App) apiKey() string {
	if k := strings.TrimSpace(a.Getenv("SUPABIRD_API_KEY")); k != "" {
		return k
	}
	raw, err := os.ReadFile(configPath(a.Getenv))
	if err != nil {
		return ""
	}
	var c struct {
		APIKey string `json:"api_key"`
	}
	_ = json.Unmarshal(raw, &c)
	return strings.TrimSpace(c.APIKey)
}

func (a *App) client() (*Client, error) {
	if a.Client != nil {
		return a.Client, nil
	}
	key := a.apiKey()
	if key == "" {
		return nil, errors.New("no API key. Run `supabird login`, or set SUPABIRD_API_KEY (make a key in the app: Profile -> API & Apps)")
	}
	base := strings.TrimRight(a.Getenv("SUPABIRD_API_URL"), "/")
	if base == "" {
		base = defaultAPIURL
	}
	return &Client{BaseURL: base, Key: key}, nil
}

func (a *App) Run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.Err, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "--help", "-h", "help":
		fmt.Fprint(a.Out, usage)
		return 0
	case "--version", "-v", "version":
		fmt.Fprintln(a.Out, "supabird", version)
		return 0
	}
	switch cmd {
	case "login", "logout", "me", "social-sets", "schedule", "scheduled", "published", "unschedule", "ideas":
	default:
		fmt.Fprintf(a.Err, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	// Asking for help never does anything else.
	for _, arg := range rest {
		if arg == "--" {
			break
		}
		if arg == "--help" || arg == "-help" || arg == "-h" || arg == "--h" {
			fmt.Fprint(a.Out, usage)
			return 0
		}
	}
	var err error
	switch cmd {
	case "login":
		if err = noArgs(cmd, rest); err == nil {
			err = a.login()
		}
	case "logout":
		if err = noArgs(cmd, rest); err == nil {
			err = a.logout()
		}
	case "me":
		err = a.me(rest)
	case "social-sets":
		err = a.socialSets(rest)
	case "schedule":
		err = a.schedule(rest)
	case "scheduled":
		err = a.list(rest, "/posts/scheduled", "scheduled")
	case "published":
		err = a.list(rest, "/posts/published", "published")
	case "unschedule":
		err = a.unschedule(rest)
	case "ideas":
		err = a.ideas(rest)
	}
	if err != nil {
		fmt.Fprintln(a.Err, "supabird:", err)
		return 1
	}
	return 0
}

// noArgs stops a command that takes nothing from running when something was typed after it.
// The message leaves the arguments out, because one of them may be a key.
func noArgs(cmd string, args []string) error {
	if len(args) == 0 {
		return nil
	}
	hint := ""
	if cmd == "login" {
		hint = "; run `supabird login` alone and paste the key when asked"
	}
	return fmt.Errorf("%s takes no arguments%s", cmd, hint)
}

// noExtra is for commands that take options only.
func noExtra(cmd string, fs *flag.FlagSet, args []string) error {
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected argument %q (see `supabird %s --help`)", pos[0], cmd)
	}
	return nil
}

// parse lets flags come before or after positional arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) > 0 {
			pos = append(pos, args[0])
			args = args[1:]
		}
	}
	return pos, nil
}

func (a *App) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.Err)
	return fs
}

func (a *App) printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Fprintln(a.Out, string(b))
}

func (a *App) login() error {
	fmt.Fprint(a.Err, "Paste your SupaBird API key (app: Profile -> API & Apps): ")
	line, err := readSecret(a.In, a.Err)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(line)
	if key == "" {
		return errors.New("no key entered")
	}
	base := strings.TrimRight(a.Getenv("SUPABIRD_API_URL"), "/")
	if base == "" {
		base = defaultAPIURL
	}
	c := &Client{BaseURL: base, Key: key}
	if a.Client != nil {
		c = &Client{BaseURL: a.Client.BaseURL, Key: key, HTTP: a.Client.HTTP, Sleep: a.Client.Sleep}
	}
	var me map[string]any
	if _, err := c.Do("GET", "/me", nil, nil, &me); err != nil {
		return err
	}
	p := configPath(a.Getenv)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]string{"api_key": key})
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Signed in as %s. Key saved to %s\n", who(me), p)
	return nil
}

func (a *App) logout() error {
	p := configPath(a.Getenv)
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	fmt.Fprintln(a.Out, "Saved key removed.")
	return nil
}

func who(me map[string]any) string {
	for _, k := range []string{"name", "x_username"} {
		if s, ok := me[k].(string); ok && s != "" {
			if k == "x_username" {
				return "@" + strings.TrimPrefix(s, "@")
			}
			return s
		}
	}
	return "your account"
}

func (a *App) me(args []string) error {
	fs := a.flags("me")
	asJSON := fs.Bool("json", false, "print raw JSON")
	if err := noExtra("me", fs, args); err != nil {
		return err
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	var me map[string]any
	if _, err := c.Do("GET", "/me", nil, nil, &me); err != nil {
		return err
	}
	if *asJSON {
		a.printJSON(me)
		return nil
	}
	for _, k := range []string{"name", "x_username", "plan", "social_sets_count"} {
		if v, ok := me[k]; ok && v != nil {
			fmt.Fprintf(a.Out, "%-18s %v\n", k+":", v)
		}
	}
	if hs, ok := me["handles"].([]any); ok {
		var parts []string
		for _, h := range hs {
			if m, ok := h.(map[string]any); ok {
				parts = append(parts, fmt.Sprintf("@%v (%v)", m["username"], m["network"]))
			}
		}
		fmt.Fprintf(a.Out, "%-18s %s\n", "handles:", strings.Join(parts, ", "))
	}
	if au, ok := me["auth"].(map[string]any); ok {
		fmt.Fprintf(a.Out, "%-18s %v\n", "auth:", au["type"])
	}
	return nil
}

func (a *App) socialSets(args []string) error {
	fs := a.flags("social-sets")
	asJSON := fs.Bool("json", false, "print raw JSON")
	if err := noExtra("social-sets", fs, args); err != nil {
		return err
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	var out struct {
		Data []map[string]any `json:"data"`
	}
	var raw json.RawMessage
	if _, err := c.Do("GET", "/social-sets", nil, nil, &raw); err != nil {
		return err
	}
	// The answer is either {data: [...]} or a bare list.
	if err := json.Unmarshal(raw, &out); err != nil || out.Data == nil {
		_ = json.Unmarshal(raw, &out.Data)
	}
	if *asJSON {
		a.printJSON(out.Data)
		return nil
	}
	if len(out.Data) == 0 {
		fmt.Fprintln(a.Out, "No social sets.")
	}
	for _, s := range out.Data {
		def := ""
		if d, _ := s["is_default"].(bool); d {
			def = " (default)"
		}
		fmt.Fprintf(a.Out, "%v  %v%s  status=%v\n", s["id"], s["name"], def, s["status"])
	}
	return nil
}

func (a *App) schedule(args []string) error {
	fs := a.flags("schedule")
	at := fs.String("at", "", "ISO 8601 time, in the future")
	set := fs.String("social-set", "", "social set id, name or handle")
	asJSON := fs.Bool("json", false, "print raw JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return errors.New(`usage: supabird schedule "<text>" [--at ISO] [--social-set ID]`)
	}
	// An empty value (say, an unset shell variable) must not fall back to the next slot or the default account.
	var empty string
	fs.Visit(func(f *flag.Flag) {
		if (f.Name == "at" || f.Name == "social-set") && strings.TrimSpace(f.Value.String()) == "" {
			empty = f.Name
		}
	})
	if empty != "" {
		return fmt.Errorf("--%s is empty", empty)
	}
	body := map[string]any{"text": pos[0]}
	if *at != "" {
		t, err := time.Parse(time.RFC3339, *at)
		if err != nil {
			return fmt.Errorf("--at must be an ISO 8601 time like 2027-01-15T09:30:00Z: %v", err)
		}
		if !t.After(time.Now()) {
			return errors.New("--at must be in the future")
		}
		body["scheduled_at"] = t.UTC().Format(time.RFC3339)
	} else {
		body["next_slot"] = true
	}
	if *set != "" {
		body["social_set"] = *set
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	var res map[string]any
	status, err := c.Do("POST", "/posts", nil, body, &res)
	if err != nil {
		return err
	}
	if status == 202 {
		id, _ := res["job_id"].(string)
		fmt.Fprintf(a.Err, "Scheduling (job %s)...\n", id)
		j, err := c.WaitJob(id)
		if err != nil {
			return err
		}
		res = map[string]any{}
		if len(j.Result) > 0 {
			_ = json.Unmarshal(j.Result, &res)
		}
	}
	if *asJSON {
		a.printJSON(res)
		return nil
	}
	fmt.Fprintf(a.Out, "Scheduled post %v for %v (set: %v)\n", res["id"], res["scheduled_at"], setName(res["social_set"]))
	return nil
}

func (a *App) list(args []string, path, kind string) error {
	fs := a.flags(kind)
	limit := fs.Int("limit", 20, "how many posts (1-100)")
	set := fs.String("social-set", "", "social set id, name or handle")
	asJSON := fs.Bool("json", false, "print raw JSON")
	if err := noExtra(kind, fs, args); err != nil {
		return err
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	q := url.Values{"limit": {fmt.Sprint(*limit)}}
	if *set != "" {
		q.Set("social_set", *set)
	}
	var out struct {
		Data []map[string]any `json:"data"`
	}
	if _, err := c.Do("GET", path, q, nil, &out); err != nil {
		return err
	}
	if *asJSON {
		a.printJSON(out.Data)
		return nil
	}
	if len(out.Data) == 0 {
		fmt.Fprintf(a.Out, "No %s posts.\n", kind)
	}
	for _, p := range out.Data {
		when := p["scheduled_at"]
		if kind == "published" {
			when = p["posted_at"]
		}
		fmt.Fprintf(a.Out, "%v  %v  %s\n", p["id"], when, oneLine(fmt.Sprint(p["text"]), 90))
	}
	return nil
}

// setName turns the API's social_set (an object with a name, or a plain string) into text.
func setName(v any) any {
	if m, ok := v.(map[string]any); ok {
		if n, ok := m["name"]; ok {
			return n
		}
	}
	return v
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (a *App) unschedule(args []string) error {
	pos, err := parse(a.flags("unschedule"), args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return errors.New("usage: supabird unschedule <id>")
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	if _, err := c.Do("DELETE", "/posts/"+url.PathEscape(pos[0]), nil, nil, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "Unscheduled %s (it moved to Drafts).\n", pos[0])
	return nil
}

func (a *App) ideas(args []string) error {
	fs := a.flags("ideas")
	style := fs.String("style", "myStyle", "myStyle or creators")
	creators := fs.String("creators", "", "comma-separated X usernames")
	count := fs.Int("count", 10, "number of ideas (5-20)")
	instr := fs.String("instructions", "", "extra instructions")
	set := fs.String("social-set", "", "social set id, name or handle")
	asJSON := fs.Bool("json", false, "print raw JSON")
	if err := noExtra("ideas", fs, args); err != nil {
		return err
	}
	body := map[string]any{"writing_style": *style, "number_of_posts": *count}
	if *creators != "" {
		var cs []string
		for _, s := range strings.Split(*creators, ",") {
			if s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "@")); s != "" {
				cs = append(cs, s)
			}
		}
		body["creators"] = cs
		body["idea_source"] = "creator"
	}
	if *instr != "" {
		body["instructions"] = *instr
	}
	if *set != "" {
		body["social_set"] = *set
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	var res struct {
		JobID string `json:"job_id"`
	}
	if _, err := c.Do("POST", "/ideas", nil, body, &res); err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "Generating ideas (job %s)...\n", res.JobID)
	j, err := c.WaitJob(res.JobID)
	if err != nil {
		return err
	}
	if *asJSON {
		a.printJSON(j.Posts)
		return nil
	}
	for i, p := range j.Posts {
		fmt.Fprintf(a.Out, "%d. %s\n\n", i+1, strings.TrimSpace(p.Content))
	}
	return nil
}
