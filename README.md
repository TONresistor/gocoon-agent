<h1 align="center">gocoon-agent</h1>

<p align="center"><b>Autonomous Telegram AI agent powered by decentralized COCOON inference on TON</b></p>

<p align="center">
  <a href="https://github.com/TONresistor/gocoon-agent/actions/workflows/ci.yml"><img src="https://github.com/TONresistor/gocoon-agent/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://opensource.org/license/apache-2-0"><img src="https://img.shields.io/badge/License-Apache--2.0-blue.svg" alt="License: Apache-2.0"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.25.5-00ADD8?logo=go&logoColor=white" alt="Go 1.25.5"></a>
  <a href="https://ton.org"><img src="https://img.shields.io/badge/Built_on-TON-0098EA?logo=ton&logoColor=white" alt="Built on TON"></a>
  <img src="https://img.shields.io/badge/UI-CLI_only-0098EA" alt="CLI only">
</p>

---

<p align="center">gocoon-agent connects a Telegram bot to a local autonomous agent runtime. It reasons through COCOON, remembers conversations, uses tools, manages its own TON wallet, and can wake up on a configurable heartbeat. Everything is operated from one native CLI with local state and no hosted gocoon-agent account.</p>

### Key highlights

<table>
<tr>
<td align="center" width="33%"><br><b><ins>COCOON inference</ins></b><br>Decentralized reasoning<br>paid on TON<br><br></td>
<td align="center" width="33%"><br><b><ins>Autonomous loop</ins></b><br>Think, call tools, observe,<br>and continue<br><br></td>
<td align="center" width="33%"><br><b><ins>Telegram native</ins></b><br>DMs, groups, guest mode,<br>and Business mode<br><br></td>
</tr>
<tr>
<td align="center"><br><b><ins>TON wallet</ins></b><br>Transfers, Jettons, swaps,<br>NFTs, and DNS<br><br></td>
<td align="center"><br><b><ins>Local memory</ins></b><br>SQLite history, durable memory,<br>and workspace files<br><br></td>
<td align="center"><br><b><ins>One native CLI</ins></b><br>Setup, runtime, permissions,<br>diagnostics, and wallets<br><br></td>
</tr>
</table>

---

## Quick start

### Install

macOS and Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/TONresistor/gocoon-agent/main/install.sh | sh
```

Windows PowerShell:

```powershell
irm https://raw.githubusercontent.com/TONresistor/gocoon-agent/main/install.ps1 | iex
```

### Setup

```bash
gocoon-agent
```

The setup wizard validates the Telegram bot, assigns its owner, creates the
COCOON and agent wallets, displays a funding QR code, initializes the payment
channel, and stores the installation under `~/.gocoon-agent`.

### Start

```bash
gocoon-agent start
```

Send a message to the configured bot on Telegram. Press `Ctrl+C` in the terminal
to stop the foreground process.

---

## How it works

gocoon-agent runs locally. It receives Telegram messages, uses COCOON for
reasoning, executes enabled tools when needed, and replies on Telegram. Its
configuration, memory, wallets, and workspace stay on your machine.

## Features

| Capability                | Description                                                                                             |
| ------------------------- | ------------------------------------------------------------------------------------------------------- |
| **COCOON-only reasoning** | The agent starts a pinned local `gocoon-runner` and uses its OpenAI-compatible endpoint for inference   |
| **Agentic tool loop**     | The model can call tools, inspect results, and continue until the task is complete                      |
| **Telegram Bot**          | DMs, groups, guest messages, Telegram Business, moderation, and controlled outbound messaging           |
| **Persistent memory**     | SQLite conversation history, durable memory entries, and editable workspace files                       |
| **Autonomous heartbeat**  | Periodic wake-ups execute the operator's checklist from `HEARTBEAT.md`                                  |
| **TON-native tools**      | Wallet balances and transfers, Jettons, swaps, NFTs, TON DNS, transaction history, prices, and DEX data |
| **Access controls**       | Owner, trusted-user, group, guest, and per-tool policies managed from the CLI                           |
| **Agent identity**        | `SOUL.md` defines the agent's personality and persistent operating instructions                         |
| **Optional integrations** | Tavily, OpenRouter media tools, GiftAsset, DexScreener, Pinata, and X use operator-owned credentials    |
| **Operations**            | Interactive setup, start/stop/restart, logs, diagnostics, usage, top-up, withdrawal, and safe reset     |

Optional integrations extend tools such as search, image generation, voice, NFT
data, storage, and X. They do not replace COCOON as the agent's reasoning
provider.

## Wallets and costs

COCOON runs on TON mainnet. Initial setup requires **20 GRAM**.

| Wallet | Location | Purpose |
|---|---|---|
| **COCOON wallet** | `~/.gocoon-agent/cocoon/` | Pays for inference |
| **Agent wallet** | `~/.gocoon-agent/wallet.json` | Holds assets used by TON tools |

## CLI reference

Running `gocoon-agent` without arguments opens the interactive control panel.
The main commands are also scriptable:

```bash
gocoon-agent init                     # run the setup or safe-reset wizard
gocoon-agent start                    # run the agent in the foreground
gocoon-agent start --debug            # include raw structured logs
gocoon-agent doctor                   # diagnose the local installation
gocoon-agent tools                    # show effective tool permissions
gocoon-agent admin status             # show the Telegram owner ID
gocoon-agent wallet info              # show the agent wallet and balance
gocoon-agent status                   # show the active COCOON channel state
gocoon-agent usage                    # show inference usage and remaining stake
gocoon-agent topup --amount 5         # add 5 GRAM to the active channel
gocoon-agent withdraw <TON_ADDRESS>   # close COCOON and withdraw both wallets
```

Run `gocoon-agent --help` or `gocoon-agent <command> --help` for command-specific
options.

## Local data

All durable state belongs to the operator and lives under `~/.gocoon-agent`:

| Path | Purpose |
|---|---|
| `config.json` | Main configuration and provider credentials |
| `history.db` | Conversation history and durable memory |
| `wallet.json` | Agent TON wallet |
| `cocoon/` | COCOON wallet and client configuration |
| `workspace/SOUL.md` | Agent personality and operating instructions |
| `workspace/HEARTBEAT.md` | Autonomous heartbeat checklist |
| `tools.json` | Per-tool permission overrides |
| `access.json` | DM, group, and rate-limit policy |
| `allowlist.json` | Trusted Telegram users |
| `moderation.json` | Deterministic group moderation rules |
| `logs/` | Local runtime logs |

Sensitive files are written with restrictive permissions. Never commit this
directory or share wallet recovery words, bot tokens, or API credentials.

## Build from source

Requirements: Go 1.25.5+, Bash, `curl`, and `tar`.

```bash
git clone https://github.com/TONresistor/gocoon-agent.git
cd gocoon-agent
make build-release
./dist/gocoon-agent --version
```

`make build-release` downloads the pinned COCOON binaries for the current
platform, verifies their SHA-256 checksum, embeds them, and builds the standalone
agent binary.

Development checks:

```bash
make test
make vet
node scripts/generate-third-party-notices.mjs --check
```

## Documentation

| Document                               | Description                                                  |
| -------------------------------------- | ------------------------------------------------------------ |
| [Configuration](docs/configuration.md) | Config schema, local policy files, and environment overrides |

## License

Apache License 2.0. See [LICENSE](LICENSE), [NOTICE](NOTICE), and
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

gocoon-agent is an independent open-source project. It implements compatibility
with the public COCOON protocol and smart-contract interfaces published by
Telegram FZ-LLC. It is not affiliated with or endorsed by Telegram.
