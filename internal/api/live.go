package api

import (
	"context"
	"errors"
	"net/http"

	"crypto-exchange/internal/api/ws"
	"crypto-exchange/internal/identity"
)

// NewLive returns the WebSocket hub and the feed that fills it. The caller runs
// both, and gives the hub to NewHandler.
func NewLive(d Deps) (*ws.Hub, *Feed) {
	var feed *Feed
	hub := ws.New(ws.Config{
		Log: d.Log, Metrics: d.Metrics, Origin: d.PublicURL,
		Public:    func(channel string) bool { return feed.isPublic(channel) },
		OnAccount: func(userID string) { feed.watch(userID) },
		Token:     sessionToken,
		User: func(ctx context.Context, token string) (string, error) {
			user, err := d.Identity.UserBySession(ctx, token)
			if errors.Is(err, identity.ErrNoSession) {
				return "", ws.ErrNoSession
			} else if err != nil {
				return "", err
			}
			return user.ID.String(), nil
		},
		Address: func(r *http.Request) string { return clientIP(r, d.TrustedProxies) },
	})
	feed = newFeed(d.Log, hub, d.Trading, d.Accounts, d.Candles)
	return hub, feed
}
