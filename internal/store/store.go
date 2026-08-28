package store

import "context"

type ClipboardStore interface {
	CreateUser(ctx context.Context, tokenHash []byte) error
	SetContent(ctx context.Context, tokenHash []byte, content string) (bool, error)
	GetContent(ctx context.Context, tokenHash []byte) (string, bool, error)
	Ping(ctx context.Context) error
}
