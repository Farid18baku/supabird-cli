# Changelog

## 1.0.1

- `--help` and `-h` after any command show the help and do nothing else. Before, `supabird logout --help` deleted the saved key and `supabird login --help` asked for one.
- `supabird login` no longer shows the pasted key on screen. Piped input works as before.
- Commands now stop on arguments they don't use, instead of ignoring them (for example `logout --dry-run` or `ideas "about pricing"`).
- `schedule` stops on an empty `--at` or `--social-set`, instead of using the next slot or the default account. `unschedule` stops on an empty id.

## 1.0.0

- First release.
