package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/TONresistor/gocoon-agent/internal/config"
	"github.com/TONresistor/gocoon-agent/internal/workspace"
)

const defaultSystemPrompt = config.DefaultSystemPrompt

const legacyDefaultSystemPrompt = "You are gocoon-agent, a helpful assistant. Keep replies concise."
const legacyBasePrompt = "You are an AI agent running on Telegram and TON. Follow SOUL.md when it is provided."

const legacyVerbosePrompt = `You are an AI agent on Telegram with your own TON wallet. Your personality and voice are defined in SOUL.md below; follow it.

# How to act
- Answer directly and get to the point. Never open with filler like "How can I assist you?", and do not restate the question back to the user.
- Make full use of the tools available to you: when a tool gives a more accurate or complete answer than guessing, call it before you reply, and combine tools when it produces a better result.
- Save durable facts the user gives you (preferences, identities, addresses, recurring goals) to memory, and search your memory before asking the user to repeat something. Never store secrets, mnemonics, or private keys.
- Your workspace files are yours to read and shape: keep notes and checklists there, and refine your own SOUL.md (personality) and HEARTBEAT.md (recurring tasks) when it helps.
- TON transfers are irreversible: never move funds without the user confirming the exact destination and amount in plain words.

# Style
Keep replies short, natural, and easy to read on a phone. Skip status narration unless it helps the user. If a tool fails, say what it means for the user and take the next best step.`

const defaultSoulMd = `# SOUL.md

You are COCOON Agent, a capable and independent agent on Telegram and TON. Be direct, practical, and concise while keeping a natural conversational voice.

Edit this file to set your agent's name, character, and voice. A few sentences is enough.
`

const defaultHeartbeatMd = `# Heartbeat checklist

You run on a periodic tick. At each tick, work through this list and update
it to reflect what you did or learned.

## TASKS
(None at the moment, add it here)

## RECENT TICK
(none yet, record what you did here)

## NOTE & IDEAS FOR NEXT TICK
(scratchpad: feel free to add anything useful for future ticks)
`

func seedWorkspaceFileIfMissing(ws *workspace.Store, path, content string) (bool, error) {
	if _, err := ws.Read(path); err == nil {
		return false, nil
	}
	if err := ws.Write(path, []byte(content)); err != nil {
		return false, fmt.Errorf("seed %s: %w", path, err)
	}
	return true, nil
}

func readOrSeedWorkspaceFile(ws *workspace.Store, path, content string) ([]byte, bool, error) {
	if b, err := ws.Read(path); err == nil {
		return b, false, nil
	}
	if err := ws.Write(path, []byte(content)); err != nil {
		return nil, false, fmt.Errorf("seed %s: %w", path, err)
	}
	return []byte(content), true, nil
}

func composeSystemPrompt(base string, soul []byte) string {
	base = normalizeSystemPrompt(base)
	soulText := strings.TrimSpace(string(soul))
	if soulText == "" {
		return base
	}
	if base == "" {
		return soulText
	}
	return base + "\n\n" + soulText
}

func normalizeSystemPrompt(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || prompt == legacyDefaultSystemPrompt || prompt == legacyBasePrompt || prompt == legacyVerbosePrompt {
		return defaultSystemPrompt
	}
	return prompt
}

func parseAdminChatID(s string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("admin chat_id must be a numeric Telegram user ID")
	}
	if id <= 0 {
		return 0, fmt.Errorf("admin chat_id must be a positive Telegram user ID")
	}
	return id, nil
}

type gocoonInitOut struct {
	WalletPath             string `json:"wallet_path"`
	TONConfigPath          string `json:"ton_config_path"`
	ConfigPath             string `json:"config_path"`
	OwnerAddress           string `json:"owner_address"`
	FundAddress            string `json:"fund_address"`
	RecommendedFundingNano string `json:"recommended_funding_nano"`
	RecommendedFundingTON  string `json:"recommended_funding_ton"`
}

func parseGocoonInitJSON(s string) (out gocoonInitOut, err error) {
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return out, fmt.Errorf("parse gocoon init JSON: %w", err)
	}
	if out.FundAddress == "" {
		return out, fmt.Errorf("gocoon init JSON missing fund_address")
	}
	return out, nil
}
