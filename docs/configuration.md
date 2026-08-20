# Configuration

The main file is `~/.gocoon-agent/config.json` with schema version 2. Run
`gocoon-agent` to edit it from the interactive CLI menu. Updates are validated
and written with mode `0600`.

```json
{
  "config_version": 2,
  "telegram_bot_token": "123456:token",
  "system_prompt": "You are a concise Telegram agent.",
  "history_max_messages": 20,
  "cocoon_data_dir": "~/.gocoon-agent/cocoon",
  "model": "Qwen/Qwen3-32B",
  "max_tool_iterations": 8,
  "generation": { "temperature": 0.6 },
  "providers": {
    "openrouter": {
      "base_url": "https://openrouter.ai/api/v1",
      "api_key": "",
      "flux_model": "black-forest-labs/flux.2-pro",
      "nano_model": "google/gemini-3-pro-image-preview",
      "stt_model": "openai/whisper-large-v3-turbo",
      "tts_model": "hexgrad/kokoro-82m",
      "default_voice": "af_heart"
    },
    "tavily": { "api_key": "" },
    "giftasset": { "base_url": "https://api.giftasset.dev", "api_key": "" },
    "dexscreener": { "base_url": "https://api.dexscreener.com" },
    "pinata": { "jwt": "" },
    "x": {}
  }
}
```

Temperature is constrained to `0.2` through `1.0`; the default is `0.6`.
Unknown JSON fields and unsupported schema versions are rejected.

Other local files:

| File | Purpose |
|---|---|
| `access.json` | DM/group access modes and rate limits |
| `allowlist.json` | trusted Telegram users |
| `groups.json` | groups discovered through Telegram membership updates |
| `moderation.json` | deterministic per-group rules |
| `voice.json` | transcription and voice-reply settings |
| `secretary.json` | Telegram Business state and enable switch |
| `tools.json` | tool permission overrides |
| `workspace/SOUL.md` | agent personality |
| `workspace/HEARTBEAT.md` | periodic checklist |
| `workspace/SECRETARY.md` | secretary instructions |

Supported secret overrides are `GOCOON_AGENT_TELEGRAM_BOT_TOKEN`,
`GOCOON_AGENT_OPENROUTER_API_KEY`,
`GOCOON_AGENT_TAVILY_API_KEY`, `GOCOON_AGENT_GIFTASSET_API_KEY`,
`GOCOON_AGENT_PINATA_JWT`, `GOCOON_AGENT_X_API_KEY`, `GOCOON_AGENT_X_API_SECRET`,
`GOCOON_AGENT_X_ACCESS_TOKEN`, and `GOCOON_AGENT_X_ACCESS_SECRET`. Environment values
take precedence and are never written back to disk.
