# wallos-cli

English | [中文](README.zh-CN.md)

Go CLI for the [Wallos](https://github.com/ellite/Wallos) v2 API. Covers all 24 endpoints plus `raw` for arbitrary requests.

Outputs aligned tables or key-value views in a terminal, and 2-space JSON when piped or redirected. Errors go to stderr as JSON. The CLI picks the right auth parameter (`apiKey` or `api_key`) and encoding (`form`, `json`, or `multipart`) for each endpoint.

## Install

With [Homebrew](https://brew.sh) (macOS / Linux). Homebrew only loads packages from third-party taps after you trust them:

```bash
brew trust --formula xm798/tap/wallos-cli
brew install xm798/tap/wallos-cli
```

Or build from source:

```bash
make build                 # build bin/wallos
make install               # install to $GOPATH/bin or $GOBIN
go install ./cmd/wallos    # install directly with Go
```

Cross-compile release binaries (`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, `windows/amd64`) into `dist/`:

```bash
make release
wallos version
```

## Agent skill

This repo includes an agent skill at [skills/wallos/SKILL.md](skills/wallos/SKILL.md). After installing `wallos`, install the skill via [skills.sh](https://skills.sh):

```bash
npx skills add Xm798/wallos-cli
```

Or symlink it manually from a local clone:

```bash
# Codex, Antigravity, OpenCode, etc.
mkdir -p ~/.agents/skills
ln -sfn "$(pwd)/skills/wallos" ~/.agents/skills/wallos

# Claude Code
mkdir -p ~/.claude/skills
ln -sfn "$(pwd)/skills/wallos" ~/.claude/skills/wallos
```

## Quick start

```bash
# Configure server URL and API key
wallos config set --url https://wallos.example.com --api-key YOUR_API_KEY
wallos config test

# List active subscriptions sorted by price, converted to main currency
wallos sub list --state active --sort price --convert-currency

# Add a monthly subscription
wallos sub add \
  --name "GitHub Copilot" \
  --price 10 \
  --currency-id 1 \
  --cycle monthly \
  --next-payment 2026-05-01 \
  --category-id 2 \
  --payment-method-id 1 \
  --site-url "https://github.com/features/copilot" \
  --logo-file ./copilot.png

# Update fields on an existing subscription
wallos sub edit 12 --price 12.99 --auto-renew=false

# Monthly cost and iCal export
wallos sub cost --month 12 --year 2026
wallos sub ical --convert-currency -o wallos.ics
```

## Configuration

Profiles live in `~/.config/wallos/config.yaml` (respects `XDG_CONFIG_HOME`, written with `0600` permissions). Pass `--config <path>` to use another file.

```bash
wallos config set prod \
  --url https://wallos.example.com \
  --api-key YOUR_API_KEY \
  --default-format json \
  --default-timeout 30s \
  --default

wallos config use prod
wallos config list
wallos config show prod --reveal   # masked by default
wallos config remove prod
```

Precedence: flags > environment variables > active profile > defaults.

| Flag | Env var | Default | Description |
|---|---|---|---|
| `--url <url>` | `WALLOS_URL` | | Wallos server base URL |
| `--api-key <key>` | `WALLOS_API_KEY` | | Wallos API key |
| `-p, --profile <name>` | `WALLOS_PROFILE` | `current_profile` / `default` | Config profile name |
| `-f, --format <mode>` | `WALLOS_FORMAT` | `auto` | Output mode: `auto`, `json`, `table` |
| `--json` | | | Shorthand for `-f json` |
| `--timeout <duration>` | `WALLOS_TIMEOUT` | `30s` | HTTP timeout (e.g. `30s`, `1m`) |
| `--config <path>` | | `~/.config/wallos/config.yaml` | Config file path |
| `--dry-run` | | `false` | Print request details without sending |
| `-v, --verbose` | | `false` | Log HTTP request/response summary to stderr (secrets masked) |

## Commands

| Group | Aliases | Subcommands |
|---|---|---|
| `subscriptions` | `sub`, `subs` | `list` (`ls`), `get <id>`, `add`, `edit <id>`, `delete <id>` (`rm`), `cost`, `ical` |
| `categories` | `cat`, `cats` | `list` (`ls`), `add [name]`, `edit <id> [name]`, `delete <id>` (`rm`) |
| `currencies` | `cur`, `currency` | `list` (`ls`), `add`, `edit <id>`, `delete <id>` (`rm`) |
| `payment-methods` | `pm`, `payments` | `list` (`ls`), `add`, `edit <id>`, `delete <id>` (`rm`) |
| `household` | `members`, `hh` | `list` (`ls`), `add`, `edit <id>`, `delete <id>` (`rm`) |
| `settings` | | `get`, `set` |
| `fixer` | | `get`, `set`, `clear` |
| `notifications` | `notif`, `notify` | `get` |
| `user` | `me` | `get` (default when omitted) |
| `admin` | | `get`, `set`, `disable-password-login`, `oidc get`, `oidc set` |
| `config` | | `set [profile]`, `use <profile>`, `list` (`ls`), `show [profile]`, `remove <profile>` (`rm`), `test` |
| `raw` | | `<METHOD> <PATH>` |

Run `wallos <group> <subcommand> --help` or see [skills/wallos/reference/commands.md](skills/wallos/reference/commands.md) for all flags and accepted values.

Notes:

- Use `--site-url` for a subscription's website; `--url` always targets the Wallos server.
- Pass `=false` to disable boolean flags (for example, `--auto-renew=false`, `--enabled=false`, `--disable=false`).
- `subscriptions edit`, `payment-methods edit`, `settings set`, `admin set`, and `admin oidc set` are partial updates and send only the flags you pass. `currencies edit` requires `--name`, `--symbol`, and `--code`; `household edit` requires `--name`.

## Output and exit codes

- `auto` (default): aligned tables or key-value output on a TTY; 2-space indented JSON when redirected or piped.
- `json`: raw server JSON on stdout; `{"success": false, "error": "...", ...}` on stderr on error.
- `table`: always human-readable tables or key-value output.

| Code | Meaning |
|---|---|
| `0` | Success (including `--dry-run`) |
| `1` | Runtime error, network failure, HTTP >= 400, or API `success: false` |
| `2` | Invalid arguments or flags, invalid format/timeout, or missing profile/config |

## Dry-run and raw requests

Preview a request without sending it. Output includes `method`, `url`, `content_type`, `body`, and `files`, with `api_key`, `apiKey`, `smtp_password`, `client_secret`, and `fixer_api_key` masked:

```bash
wallos --dry-run sub delete 12
wallos --dry-run --json admin set --smtp-password "super-secret" --smtp-port 587
```

Call any endpoint directly with `raw <METHOD> <PATH>`:

```bash
# GET with query params (--auth-param auto selects apiKey or api_key per endpoint)
wallos raw GET /api/subscriptions/get_subscriptions.php -q state=0 -q sort=price

# Form POST
wallos raw POST /api/household/set_household.php -F action=add -F name=Alice

# JSON body (inline string, @file, or @- for stdin)
wallos raw POST /api/categories/set_categories.php -d '{"action":"add","name":"AI"}'
cat payload.json | wallos raw POST /api/categories/set_categories.php -d @-

# Multipart upload
wallos raw POST /api/subscriptions/set_subscriptions.php -F action=edit -F id=12 --file logo=./icon.png

# Save binary response
wallos raw GET /api/subscriptions/get_ical_feed.php --binary -o feed.ics
```

Supported flags: `-q/--query`, `-F/--field`, `--file`, `-d/--body`, `--content-type (auto|form|json|multipart)`, `--auth-param (auto|api_key|apiKey|none)`, `--binary`, `-o/--output`.

## Development

```bash
make fmt        # format code
make vet        # run go vet
make test       # run unit tests
make test-race  # run tests with race detector
make clean      # remove bin/ and dist/
```
