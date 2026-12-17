// Package switchguard lets a background caller revalidate an authorized
// account switch against the SDK's final, serialized status observation.
package switchguard

import (
	"context"
	"net/netip"
)

type key struct{}

type Check func(ctx context.Context, onlineUser string, onlineIP netip.Addr) error

func With(ctx context.Context, check Check) context.Context {
	return context.WithValue(ctx, key{}, check)
}

func BeforeLogout(ctx context.Context, onlineUser string, onlineIP netip.Addr) error {
	check, _ := ctx.Value(key{}).(Check)
	if check == nil {
		return nil
	}
	if err := check(ctx, onlineUser, onlineIP); err != nil {
		return err
	}
	return ctx.Err()
}
