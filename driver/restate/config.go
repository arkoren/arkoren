package restate

import (
	"log/slog"
	"net/http"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field; no zero value weakens a protection (an
// endpoint without IdentityKeys still needs AllowInsecure). When [New] receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]), and IdentityKeys is replaced whole and copied;
// a field cannot be reset to zero by a later literal. String, GoString, and
// LogValue redact nonempty AuthKey and AdminAuthKey fields; URL fields are
// unchanged, so keep secrets out of URLs. Native objects stay shared.
//
// Example:
//
//	host := restate.New({
//		ClientOnly: true,
//		AuthKey:    "example",
//	})
//	slog.Info("host settings", "options", restate.Options{
//		AuthKey: "example",
//	})
//	_ = host
type Options struct {
	// Addr is the listen address of the service endpoint. The default is
	// ":9080".
	//
	// Example:
	//
	//	record := Options{
	//		Addr: ":9080",
	//	}
	//	fmt.Println(record.Addr)
	Addr string

	// IngressURL is the base URL of the Restate ingress. The default is
	// "http://localhost:8080".
	//
	// Example:
	//
	//	record := Options{
	//		IngressURL: "http://localhost:8080",
	//	}
	//	fmt.Println(record.IngressURL)
	IngressURL string

	// AdminURL is the base URL of the Restate admin API. The default is
	// "http://localhost:9070".
	//
	// Example:
	//
	//	record := Options{
	//		AdminURL: "http://localhost:9070",
	//	}
	//	fmt.Println(record.AdminURL)
	AdminURL string

	// AdvertisedURL is the URL the Restate server uses to reach the endpoint.
	// The default is "http://localhost" followed by Addr.
	//
	// Example:
	//
	//	record := Options{
	//		AdvertisedURL: "http://localhost:9080",
	//	}
	//	fmt.Println(record.AdvertisedURL)
	AdvertisedURL string

	// Register makes [Host.Serve] register the deployment with the admin API
	// once the endpoint is serving.
	//
	// Example:
	//
	//	record := Options{
	//		Register: true,
	//	}
	//	fmt.Println(record.Register)
	Register bool

	// RegisterForce sends force=true with the registration, which overwrites
	// a deployment that serves the same URL. Use it only when no invocation
	// of the old deployment is in flight.
	//
	// Example:
	//
	//	record := Options{}
	//	fmt.Println(record.RegisterForce) // False: replacement is not forced.
	RegisterForce bool

	// RegisterBreaking sends breaking=true with the registration, which
	// accepts a deployment that removes services or handlers of an earlier
	// deployment under the same URL.
	//
	// Example:
	//
	//	record := Options{}
	//	fmt.Println(record.RegisterBreaking) // False: breaking removal is not allowed.
	RegisterBreaking bool

	// ClientOnly makes the host a pure client of the Restate server:
	// [Host.Start] opens no listener, [Host.Serve] registers nothing, and
	// [Host.Bind] returns [ErrClientOnly]. A host with nothing bound behaves
	// the same way.
	//
	// Example:
	//
	//	record := Options{
	//		ClientOnly: true,
	//	}
	//	fmt.Println(record.ClientOnly)
	ClientOnly bool

	// IdentityKeys are the Restate request-identity public keys
	// ("publickeyv1_...") the endpoint accepts. The Restate server signs each
	// request to the endpoint, and the endpoint rejects requests that are
	// not signed by one of these keys. Take them from the Restate server
	// configuration (request identity). Empty leaves the endpoint
	// unauthenticated, which [Host.Start] refuses unless AllowInsecure is set.
	// The slice is copied at construction; native key syntax is validated by the SDK when the endpoint starts.
	//
	// Example:
	//
	//	record := Options{
	//		IdentityKeys: {
	//			"publickeyv1_example",
	//		},
	//	}
	//	fmt.Println(len(record.IdentityKeys))
	IdentityKeys []string

	// AllowInsecure lets [Host.Start] open a service endpoint without
	// IdentityKeys. Use it only for local development and tests: anyone who
	// can reach the listener can invoke the bound handlers. The default is
	// false.
	//
	// Example:
	//
	//	record := Options{}
	//	fmt.Println(record.AllowInsecure) // False: unsigned serving is not permitted.
	AllowInsecure bool

	// AuthKey is the bearer token sent to the ingress. Empty sends none.
	// Ordinary Options formatting redacts it; direct field access does not.
	//
	// Example:
	//
	//	record := Options{
	//		AuthKey: "example",
	//	}
	//	slog.InfoContext(ctx, "settings", "options", record)
	AuthKey string

	// AdminAuthKey is the bearer token sent to the admin API. Empty sends
	// none.
	// Ordinary Options formatting redacts it; direct field access does not.
	//
	// Example:
	//
	//	record := Options{
	//		AdminAuthKey: "example",
	//	}
	//	slog.InfoContext(ctx, "settings", "options", record)
	AdminAuthKey string

	// HTTPClient is used for ingress and admin calls. Nil uses a client with
	// default settings.
	// The native client remains shared; Host.Stop does not close its transport.
	//
	// Example:
	//
	//	record := Options{
	//		HTTPClient: http.DefaultClient,
	//	}
	//	_ = record.HTTPClient
	HTTPClient *http.Client

	// Logger receives Host log lines. Nil uses [slog.Default].
	//
	// Example:
	//
	//	record := Options{
	//		Logger: slog.Default(),
	//	}
	//	record.Logger.InfoContext(ctx, "configured host")
	Logger *slog.Logger
}
