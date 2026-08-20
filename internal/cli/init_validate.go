package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func validateBotToken(ctx context.Context, token string) error {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	username, err := probeTelegramToken(cctx, token)
	if err != nil {
		return fmt.Errorf("getMe: %w", err)
	}
	setupStatusInfo("identified as @" + username)
	return nil
}

func runShell(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runShellStreaming(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
