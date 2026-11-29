# wallos command reference

Flags, aliases, and accepted values for every command group. `wallos <group> <subcommand> --help` prints the same information from the installed binary.

## Contents

- Global flags
- subscriptions
- categories
- currencies
- payment-methods
- household
- settings
- fixer
- notifications
- user
- admin
- config
- raw

## Global flags

Each flag overrides its env var, which overrides the config file (`~/.config/wallos/config.yaml`, under `XDG_CONFIG_HOME` when set).

| Flag | Env var | Purpose |
|---|---|---|
| `--url` | `WALLOS_URL` | Wallos server base URL |
| `--api-key` | `WALLOS_API_KEY` | API key |
| `-p`, `--profile` | `WALLOS_PROFILE` | Stored profile to use |
| `-f`, `--format auto\|json\|table` | `WALLOS_FORMAT` | Output format; `auto` prints JSON when stdout is not a TTY |
| `--json` | | Shorthand for `-f json` |
| `--timeout` | `WALLOS_TIMEOUT` | HTTP timeout, e.g. `30s` |
| `--config` | | Config file path |
| `--dry-run` | | Print the request without sending it |
| `-v`, `--verbose` | | Log a request/response summary to stderr |

## subscriptions

Aliases: `sub`, `subs`. `list` = `ls`, `delete` = `rm`.

- `list`: `--member` (comma-separated IDs), `--category`, `--payment-method`, `--state active|inactive` (or `0|1`), `--sort name|id|next_payment|price|payer_user_id|category_id|payment_method_id|inactive|alphanumeric`, `--disabled-to-bottom`, `--convert-currency`.
- `get <id>`
- `add`: requires `--name`, `--price`, `--currency-id`, `--cycle`, `--next-payment` (`YYYY-MM-DD`). Optional: `--frequency` (default `1`), `--category-id`, `--payment-method-id`, `--payer-user-id`, `--start-date`, `--cancellation-date`, `--auto-renew` (default `true`), `--inactive`, `--notify`, `--notify-days-before`, `--notes`, `--site-url`, `--logo-url` or `--logo-file`, `--replacement-subscription-id`.
- `edit <id>`: same flags as `add`; sends only the flags passed.
- `delete <id>`
- `cost`: `--month` (1..12) and `--year`, each defaulting to the current one.
- `ical`: `--convert-currency`, `-o/--output <file>`.

`--cycle` accepts `days|weeks|months|years`, `daily|weekly|monthly|yearly`, `annual|annually`, or `1..4`.

## categories

Aliases: `cat`, `cats`. `list` = `ls`, `delete` = `rm`.

- `list`
- `add [name]`, `edit <id> [name]`: give the name as the positional argument or as `--name`, one of the two.
- `delete <id>`

## currencies

Aliases: `cur`, `currency`. `list` = `ls`, `delete` = `rm`.

- `list`
- `add`, `edit <id>`: both require `--name`, `--symbol`, `--code`; optional `--rate` (> 0).
- `delete <id>`

## payment-methods

Aliases: `pm`, `payments`. `list` = `ls`, `delete` = `rm`.

- `list`
- `add`: requires `--name`; optional `--enabled`, `--icon-url` or `--icon-file`.
- `edit <id>`: partial update; pass at least one flag.
- `delete <id>`

## household

Aliases: `members`, `hh`. `list` = `ls`, `delete` = `rm`.

- `list`
- `add`, `edit <id>`: both require `--name`; optional `--email` (`--email ""` clears it on edit).
- `delete <id>`

## settings

- `get`
- `set`: partial update. `--dark-theme light|dark|auto` (or `0|1|2`), `--color-theme blue|green|red|yellow|purple|custom`, `--main-color` / `--accent-color` / `--hover-color`, `--css` or `--css-file`, plus boolean toggles such as `--monthly-price`, `--convert-currency`, `--hide-disabled`. Run `wallos settings set --help` for the full toggle list.

## fixer

- `get`
- `set`: requires `--key`; optional `--provider fixer|apilayer` (or `0|1`, default `fixer`).
- `clear`

## notifications

Aliases: `notif`, `notify`.

- `get`: read-only status of each notification channel.

## user

Alias: `me`. `wallos user` and `wallos user get` are equivalent.

- `get`: authenticated user profile (`main_currency`, `budget`, `language`, `totp_enabled`).

## admin

- `get`
- `set`: partial update. `--encryption tls|ssl|none`, `--local-webhook-allowlist`, SMTP and registration toggles. Run `wallos admin set --help` for the full list.
- `disable-password-login`: requires `--disable=true|false`.
- `oidc get`
- `oidc set`: partial update. `--auth-style auto|header|params`, `--oidc-enabled`, OAuth URLs and credentials. Run `wallos admin oidc set --help` for the full list.

## config

`list` = `ls`, `remove` = `rm`, `delete`.

- `set [profile]`: stores `--url`, `--api-key`, `--default-format`, `--default-timeout` in the profile (named by the positional argument or `--name`, default `default`). `--default` makes it the active profile.
- `use <profile>`
- `list`
- `show [profile]`: `--reveal` prints the unmasked API key.
- `remove <profile>`
- `test`: checks connectivity and the API key against the server.

## raw

`wallos raw <METHOD> <PATH>` sends an authenticated request to any endpoint.

- `-q/--query k=v`, `-F/--field k=v`, `--file field=/path` (all repeatable)
- `-d/--body <json|@file|@->`
- `--content-type auto|form|json|multipart`
- `--auth-param auto|api_key|apiKey|none`: `auto` picks `apiKey` for the GET endpoints that expect camelCase and `api_key` for the rest.
- `--binary`, `-o/--output <path>`

```bash
wallos raw GET /api/subscriptions/get_ical_feed.php --binary -o feed.ics
```
