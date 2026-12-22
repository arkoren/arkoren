package federation

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/options"

	"arkoren.dev/ark/iam/internal/web"
)

// Resolver returns an [auth.Resolver] that works like [Links.Resolve] over the
// same connections, takeover, fallback and events, with the sign-up settings of
// layers: use it to let one provider create users and another not. A resolver
// does not inherit [Options.SignUp] of the [Links]; its
// [ResolverOptions.Create] function runs before [Options.Create]. With sign-up
// on and no Create function in either place nothing could create the user, so
// the setting is ignored: Resolver logs one warning at construction and the
// resolver behaves as if sign-up were off, a first login failing with
// [ErrNoAccount]. Invalid [ResolverOptions.KeepClaims] names make it fail with
// [ErrInvalidConfig]. The resolver is safe for concurrent use and keeps no
// reference to the literals.
//
// Example:
//
//	resolve, err := links.Resolver({
//		SignUp: true,
//	})
//	if err != nil {
//		return err
//	}
//	web.Get("/auth/work/callback", work.CallbackHandler(guard, resolve), oauthauth.CallbackOperation)
func (links *Links) Resolver(layers ...ResolverOptions) (auth.Resolver, error) {
	settings := options.Merge(layers)
	if err := validateKeep(settings.KeepClaims); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	onboard := onboarding{signUp: settings.SignUp, create: web.First(settings.Create, links.onboard.create), keep: slices.Clone(settings.KeepClaims)}
	if onboard.signUp && onboard.create == nil {
		slog.WarnContext(context.Background(), "access: setting ignored", "setting", "federation.ResolverOptions.SignUp", "reason", "no Create function is set, so no user can be created")
		onboard.signUp = false
	}

	return func(ctx context.Context, external auth.External) (string, error) {
		return links.resolve(ctx, external, onboard)
	}, nil
}
