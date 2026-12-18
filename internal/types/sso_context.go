package types

import "context"

type ssoSessionContextKey struct{}

// WithSSOSession carries a server-validated session across token rotation.
func WithSSOSession(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ssoSessionContextKey{}, id)
}

func SSOSessionFromContext(ctx context.Context) string {
	id, _ := ctx.Value(ssoSessionContextKey{}).(string)
	return id
}
