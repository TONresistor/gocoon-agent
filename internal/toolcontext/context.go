package toolcontext

import (
	"context"

	"github.com/TONresistor/gocoon-agent/internal/tools/permissions"
)

type contextKey struct{}

type callContext struct {
	permission          permissions.Context
	hasPermission       bool
	telegramDestination TelegramDestination
	hasDestination      bool
	moderationTarget    ModerationTarget
	hasModerationTarget bool
	confirmedAction     string
}

type TelegramDestination struct {
	ChatID       int64
	UserID       int64
	GuestQueryID string
	IsGuest      bool
	Bound        bool
}

type ModerationTarget struct {
	ChatID    int64
	MessageID int
	AuthorID  int64
}

func from(ctx context.Context) callContext {
	v, _ := ctx.Value(contextKey{}).(callContext)
	return v
}

func WithPermission(ctx context.Context, permission permissions.Context) context.Context {
	v := from(ctx)
	v.permission = permission
	v.hasPermission = true
	return context.WithValue(ctx, contextKey{}, v)
}

func PermissionFrom(ctx context.Context) (permissions.Context, bool) {
	v := from(ctx)
	return v.permission, v.hasPermission
}

func WithTelegramDestination(ctx context.Context, destination TelegramDestination) context.Context {
	v := from(ctx)
	v.telegramDestination = destination
	v.hasDestination = true
	return context.WithValue(ctx, contextKey{}, v)
}

func TelegramDestinationFrom(ctx context.Context) (TelegramDestination, bool) {
	v := from(ctx)
	return v.telegramDestination, v.hasDestination
}

func WithModerationTarget(ctx context.Context, target ModerationTarget) context.Context {
	v := from(ctx)
	v.moderationTarget = target
	v.hasModerationTarget = true
	return context.WithValue(ctx, contextKey{}, v)
}

func ModerationTargetFrom(ctx context.Context) (ModerationTarget, bool) {
	v := from(ctx)
	return v.moderationTarget, v.hasModerationTarget
}

func WithConfirmedAction(ctx context.Context, toolName string) context.Context {
	v := from(ctx)
	v.confirmedAction = toolName
	return context.WithValue(ctx, contextKey{}, v)
}

func ConfirmedAction(ctx context.Context, toolName string) bool {
	return from(ctx).confirmedAction == toolName
}
