---
name: wallos
description: "Manages a self-hosted Wallos subscription tracker through the wallos CLI. Covers subscriptions, monthly cost, iCal feed, categories, currencies, payment methods, household members, user/Fixer/notification settings, and admin/OIDC config. Use when the user mentions Wallos, 订阅管理, 月度订阅费用, 分类/货币/支付方式/家庭成员, or Wallos admin/OIDC settings."
---

# Wallos CLI

Requires the `wallos` binary on `PATH`. If `command -v wallos` finds nothing, build it from the wallos-cli repository with `make install` (or `go install ./cmd/wallos`).

## Quick start

```bash
wallos config test                               # confirm URL + API key work
wallos subscriptions list --state active --sort next_payment
wallos subscriptions cost --month 12 --year 2026
wallos subscriptions get 12
```

Stdout is JSON whenever it is piped or captured, so pipe straight into `jq`. Pass `-f table` for a human-readable table.

If `config test` reports a missing URL or API key, ask the user for both, then either export `WALLOS_URL` / `WALLOS_API_KEY` or persist them:

```bash
wallos config set --url https://wallos.example.com --api-key <key>
```

## Commands

| Group | Subcommands |
|---|---|
| `subscriptions` | `list`, `get <id>`, `add`, `edit <id>`, `delete <id>`, `cost`, `ical` |
| `categories` | `list`, `add [name]`, `edit <id> [name]`, `delete <id>` |
| `currencies` | `list`, `add`, `edit <id>`, `delete <id>` |
| `payment-methods` | `list`, `add`, `edit <id>`, `delete <id>` |
| `household` | `list`, `add`, `edit <id>`, `delete <id>` |
| `settings` | `get`, `set` |
| `fixer` | `get`, `set`, `clear` |
| `notifications` | `get` |
| `user` | `get` |
| `admin` | `get`, `set`, `disable-password-login`, `oidc get`, `oidc set` |
| `config` | `set [profile]`, `use <profile>`, `list`, `show [profile]`, `remove <profile>`, `test` |
| `raw` | `<METHOD> <PATH>` — any endpoint the groups above leave out |

**Flags, aliases, and accepted values per command**: see [reference/commands.md](reference/commands.md), or run `wallos <group> <subcommand> --help`.

## Adding a subscription

1. Look up the integer IDs the subscription refers to. Use only the lists the request needs:

   ```bash
   wallos currencies list        # --currency-id (required)
   wallos categories list        # --category-id
   wallos payment-methods list   # --payment-method-id
   wallos household list         # --payer-user-id
   ```

2. Create it. `--name`, `--price`, `--currency-id`, `--cycle`, and `--next-payment` are required:

   ```bash
   wallos subscriptions add --name Netflix --price 15.99 --currency-id 1 \
     --cycle monthly --next-payment 2026-12-15 --category-id 3 \
     --site-url https://netflix.com
   ```

3. Check the exit code and the returned JSON (`"success": true` plus the new ID).

`edit <id>` sends only the flags passed, so change one field with `wallos subscriptions edit 12 --price 17.99`.

## Deleting and admin changes

Every `delete`, and every `admin` / `admin oidc` mutation, follows this sequence:

1. Preview with `--dry-run`. It prints the method, URL, and body (secrets masked) and sends nothing:

   ```bash
   wallos subscriptions delete 12 --dry-run
   ```

2. Show the user what will change and wait for their confirmation.
3. Rerun without `--dry-run`.
4. Verify with the matching `get` or `list`.

## Exit codes and errors

| Code | Meaning |
|---|---|
| `0` | Success, or a `--dry-run` preview |
| `1` | Network failure, HTTP >= 400, or a Wallos API error (including HTTP 200 with `"success": false`) |
| `2` | Invalid arguments or flags, or missing URL / API key configuration |

Errors go to stderr as `{"error": "...", "success": false}`.

## Gotchas

- **`--url` is the Wallos server, on every command.** A subscription's website goes in `--site-url`.
- **Turn a boolean off with `=false`**: `--auto-renew=false`, `--enabled=false`, `--disable=false`.
- **`--cycle`** accepts `days|weeks|months|years`, `daily|weekly|monthly|yearly`, or `1..4`.
- **URL and file variants are exclusive** (exit `2` when both are passed): `--logo-url` / `--logo-file`, `--icon-url` / `--icon-file`, `--css` / `--css-file`.
- **`currencies edit` and `household edit` take the required flags again** (`--name --symbol --code` for currencies, `--name` for household). `subscriptions`, `payment-methods`, `settings`, and `admin` edits are partial.
- **Config precedence**: flags > `WALLOS_*` env vars > `~/.config/wallos/config.yaml`. Select a stored profile with `-p <profile>`.
