<p align="center"><img src="assets/supabird-icon-192.png" alt="SupaBird" width="96"></p>

# supabird-cli

A small command line tool for [SupaBird](https://supabird.io), your social media growth agent. Schedule posts, list what is scheduled or published, and generate post ideas from your terminal or a script. It talks to the [SupaBird REST API](https://api.supabird.io/v1/docs).

A SupaBird Pro plan or free trial is needed for API access: [start a free trial](https://x.supabird.io).

![supabird in a terminal](assets/supabird-demo.gif)

## Install

**Windows (Chocolatey)**

```powershell
choco install supabird
```

**Windows (Scoop)**

```powershell
scoop bucket add supabird https://github.com/Farid18baku/scoop-supabird
scoop install supabird
```

**Any system:** download the file for your system from the [latest release](https://github.com/Farid18baku/supabird-cli/releases/latest), check it against `SHA256SUMS`, rename it to `supabird` (`supabird.exe` on Windows) and put it on your `PATH`.

| System | File |
| --- | --- |
| Windows | `supabird-windows-amd64.exe` (`-arm64` for ARM) |
| macOS | `supabird-darwin-arm64` (Apple silicon), `supabird-darwin-amd64` (Intel) |
| Linux | `supabird-linux-amd64`, `supabird-linux-arm64` |

**From source** (Go 1.22+): `go install github.com/Farid18baku/supabird-cli@latest`

## Sign in

Make an API key in the SupaBird app: [x.supabird.io](https://x.supabird.io) → Profile → API & Apps. The key is shown once.

```sh
supabird login                 # paste the key (not shown); it is saved in your user config folder (mode 0600)
# or, for scripts and CI:
export SUPABIRD_API_KEY=sb_live_...
```

`SUPABIRD_API_KEY` wins over the saved key. `supabird logout` deletes the saved key.

## Commands

```sh
supabird me                                   # the account behind your key
supabird social-sets                          # your social sets (ids for --social-set)
supabird schedule "Shipping on Friday"        # next free posting slot
supabird schedule "Hello" --at 2027-01-15T09:30:00Z --social-set <id>
supabird scheduled                            # scheduled posts
supabird unschedule <id>                      # cancel one (it moves to Drafts)
supabird published                            # published posts
supabird ideas --count 10                     # post ideas in your style
supabird ideas --style creators --creators naval,paulg
supabird --help
supabird --version
```

List commands take `--limit N`, `--social-set` and `--json`.

How the API's rules show up in the tool:

- **402** `plan_required`: "SupaBird Pro or trial needed".
- **429**: waits for `Retry-After` and retries up to 3 times.
- **202** (long calls such as `ideas`): polls the job until it is done.

## Build and test

```sh
go test ./...
./build.sh 1.0.1      # cross-compiles into dist/ with Docker and writes SHA256SUMS
```

## Links

- SupaBird: https://supabird.io
- App: https://x.supabird.io
- API docs: https://api.supabird.io/v1/docs
- Privacy: https://supabird.io/privacy · Terms: https://supabird.io/terms

MIT licensed.
