# wallos-cli

[English](README.md) | 中文

[Wallos](https://github.com/ellite/Wallos) v2 API 的 Go 命令行工具，覆盖全部 24 个接口，并提供 `raw` 子命令直接调用任意接口。

终端默认输出表格或键值视图，管道和重定向时自动切换为 2 空格 JSON；错误以 JSON 写入 `stderr`。按接口自动处理 `apiKey` / `api_key` 参数名与 `form` / `json` / `multipart` 编码。

## 安装

使用 [Homebrew](https://brew.sh)（macOS / Linux）。Homebrew 要求先信任第三方 tap 里的包才能安装：

```bash
brew trust --formula xm798/tap/wallos-cli
brew install xm798/tap/wallos-cli
```

或从源码构建：

```bash
make build                 # 编译到 bin/wallos
make install               # 安装到 $GOPATH/bin 或 $GOBIN
go install ./cmd/wallos    # 直接使用 go install
```

交叉编译 `darwin/arm64`、`darwin/amd64`、`linux/amd64`、`linux/arm64`、`windows/amd64` 到 `dist/`：

```bash
make release
wallos version
```

## Agent Skill

仓库内置 Agent Skill [skills/wallos/SKILL.md](skills/wallos/SKILL.md)。安装 `wallos` 后，可通过 [skills.sh](https://skills.sh) 直接安装：

```bash
npx skills add Xm798/wallos-cli
```

或从本地仓库手动软链：

```bash
# Codex、Antigravity、OpenCode 等
mkdir -p ~/.agents/skills
ln -sfn "$(pwd)/skills/wallos" ~/.agents/skills/wallos

# Claude Code
mkdir -p ~/.claude/skills
ln -sfn "$(pwd)/skills/wallos" ~/.claude/skills/wallos
```

## 快速开始

```bash
# 配置服务地址和 API Key
wallos config set --url https://wallos.example.com --api-key YOUR_API_KEY
wallos config test

# 列出活跃订阅，按价格排序并换算为主货币
wallos sub list --state active --sort price --convert-currency

# 新增月付订阅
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

# 仅修改价格并关闭自动续费
wallos sub edit 12 --price 12.99 --auto-renew=false

# 查询月度花费与导出 iCal
wallos sub cost --month 12 --year 2026
wallos sub ical --convert-currency -o wallos.ics
```

## 配置

配置文件默认位于 `~/.config/wallos/config.yaml`（支持 `XDG_CONFIG_HOME`，以 `0600` 权限写入），可通过 `--config <path>` 覆盖。

```bash
wallos config set prod \
  --url https://wallos.example.com \
  --api-key YOUR_API_KEY \
  --default-format json \
  --default-timeout 30s \
  --default

wallos config use prod
wallos config list
wallos config show prod --reveal   # 默认脱敏
wallos config remove prod
```

优先级：命令行参数 > 环境变量 > 当前 Profile > 默认值。

| 参数 | 环境变量 | 默认值 | 说明 |
|---|---|---|---|
| `--url <url>` | `WALLOS_URL` | | Wallos 服务地址 |
| `--api-key <key>` | `WALLOS_API_KEY` | | Wallos API Key |
| `-p, --profile <name>` | `WALLOS_PROFILE` | `current_profile` / `default` | Profile 名称 |
| `-f, --format <mode>` | `WALLOS_FORMAT` | `auto` | 输出格式：`auto`、`json`、`table` |
| `--json` | | | `-f json` 简写 |
| `--timeout <duration>` | `WALLOS_TIMEOUT` | `30s` | HTTP 超时，如 `30s`、`1m` |
| `--config <path>` | | `~/.config/wallos/config.yaml` | 配置文件路径 |
| `--dry-run` | | `false` | 预览请求详情，不实际发送 |
| `-v, --verbose` | | `false` | 向 `stderr` 打印请求与响应摘要（密钥已脱敏） |

## 命令一览

| 命令组 | 别名 | 子命令 |
|---|---|---|
| `subscriptions` | `sub`, `subs` | `list` (`ls`), `get <id>`, `add`, `edit <id>`, `delete <id>` (`rm`), `cost`, `ical` |
| `categories` | `cat`, `cats` | `list` (`ls`), `add [name]`, `edit <id> [name]`, `delete <id>` (`rm`) |
| `currencies` | `cur`, `currency` | `list` (`ls`), `add`, `edit <id>`, `delete <id>` (`rm`) |
| `payment-methods` | `pm`, `payments` | `list` (`ls`), `add`, `edit <id>`, `delete <id>` (`rm`) |
| `household` | `members`, `hh` | `list` (`ls`), `add`, `edit <id>`, `delete <id>` (`rm`) |
| `settings` | | `get`, `set` |
| `fixer` | | `get`, `set`, `clear` |
| `notifications` | `notif`, `notify` | `get` |
| `user` | `me` | `get`（省略时默认执行） |
| `admin` | | `get`, `set`, `disable-password-login`, `oidc get`, `oidc set` |
| `config` | | `set [profile]`, `use <profile>`, `list` (`ls`), `show [profile]`, `remove <profile>` (`rm`), `test` |
| `raw` | | `<METHOD> <PATH>` |

完整参数与取值范围见 `wallos <group> <subcommand> --help` 或 [skills/wallos/reference/commands.md](skills/wallos/reference/commands.md)。

注意：

- 订阅网站链接使用 `--site-url`，`--url` 始终表示 Wallos 服务地址。
- 布尔参数设为关闭时需用等号语法，如 `--auto-renew=false`、`--enabled=false`、`--disable=false`。
- `subscriptions edit`、`payment-methods edit`、`settings set`、`admin set`、`admin oidc set` 为部分更新，仅发送传入的参数；`currencies edit` 需传入 `--name`、`--symbol`、`--code`，`household edit` 需传入 `--name`。

## 输出与退出码

- `auto`（默认）：`stdout` 为 TTY 时输出表格或键值视图，管道或重定向时输出 2 空格 JSON。
- `json`：始终输出服务端原始 JSON，失败时向 `stderr` 输出 `{"success": false, "error": "...", ...}`。
- `table`：始终输出表格或键值视图。

| 退出码 | 说明 |
|---|---|
| `0` | 执行成功（含 `--dry-run`） |
| `1` | 运行时错误、网络异常、HTTP >= 400 或接口返回 `success: false` |
| `2` | 参数或 Flag 校验失败、格式/超时无效或 Profile 缺失 |

## `--dry-run` 与 `raw`

加 `--dry-run` 预览请求而不发送。输出包含 `method`、`url`、`content_type`、`body` 和 `files`，并脱敏 `api_key`、`apiKey`、`smtp_password`、`client_secret`、`fixer_api_key`：

```bash
wallos --dry-run sub delete 12
wallos --dry-run --json admin set --smtp-password "super-secret" --smtp-port 587
```

用 `raw <METHOD> <PATH>` 直接调用任意接口：

```bash
# GET 请求（--auth-param auto 按接口自动选择 apiKey 或 api_key）
wallos raw GET /api/subscriptions/get_subscriptions.php -q state=0 -q sort=price

# 表单 POST
wallos raw POST /api/household/set_household.php -F action=add -F name=Alice

# JSON Body（支持字符串、@文件路径 或 @- 从 stdin 读取）
wallos raw POST /api/categories/set_categories.php -d '{"action":"add","name":"AI"}'
cat payload.json | wallos raw POST /api/categories/set_categories.php -d @-

# Multipart 上传文件
wallos raw POST /api/subscriptions/set_subscriptions.php -F action=edit -F id=12 --file logo=./icon.png

# 二进制响应写入文件
wallos raw GET /api/subscriptions/get_ical_feed.php --binary -o feed.ics
```

支持的参数：`-q/--query`、`-F/--field`、`--file`、`-d/--body`、`--content-type (auto|form|json|multipart)`、`--auth-param (auto|api_key|apiKey|none)`、`--binary`、`-o/--output`。

## 开发

```bash
make fmt        # 格式化代码
make vet        # 静态检查
make test       # 单元测试
make test-race  # 竞态检测测试
make clean      # 清理 bin/ 和 dist/
```
