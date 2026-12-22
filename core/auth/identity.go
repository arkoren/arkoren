package auth

import (
	"arkoren.dev/core/options"
	"maps"
	"slices"
	"time"
)

// Kind classifies what a [Factor] proves, following the usual three authentication
// categories plus an externally asserted one. The values are our own strings.
//
// [Identity.Level] counts distinct kinds: two different kinds among
// [KindKnowledge], [KindPossession] and [KindInherence] make a multi-factor
// identity. [KindFederated] never counts toward that, because it only
// reports that another provider authenticated the user.
//
// Example:
//
//	factor := auth.Factor{Method: auth.MethodPassword, Kind: auth.KindKnowledge}
type Kind string

const (
	// KindKnowledge is something the user knows, such as a password.
	KindKnowledge Kind = "knowledge"

	// KindPossession is something the user has, such as a hardware key.
	KindPossession Kind = "possession"

	// KindInherence is something the user is, such as a fingerprint.
	KindInherence Kind = "inherence"

	// KindFederated marks an authentication performed by an external identity
	// provider. It never contributes to [LevelMulti], however many federated
	// factors an identity has, because Arkoren cannot see which factors the
	// provider required.
	KindFederated Kind = "federated"
)

// Method names how a [Factor] was verified. The constants of this package are
// Authentication Method Reference values of RFC 8176 ("pwd", "otp", "hwk",
// "swk"). Core defines no other names: a module that verifies something RFC 8176
// does not cover, such as a recovery code or a federated login, declares its own
// Method constant. Before v0.8.0 core also defined MethodRecovery and
// MethodFederated. Applications may use further strings.
//
// Example:
//
//	factor := auth.Factor{Method: auth.MethodOTP, Kind: auth.KindPossession}
type Method string

const (
	// MethodPassword is a password check ("pwd", RFC 8176).
	MethodPassword Method = "pwd"

	// MethodOTP is a one-time password such as TOTP ("otp", RFC 8176).
	MethodOTP Method = "otp"

	// MethodHardwareKey is proof of possession of a hardware-secured key
	// ("hwk", RFC 8176).
	MethodHardwareKey Method = "hwk"

	// MethodSoftwareKey is proof of possession of a software-stored key
	// ("swk", RFC 8176).
	MethodSoftwareKey Method = "swk"
)

// Factor records one verified proof of identity.
//
// Example:
//
//	factor := auth.Factor{
//		Method: auth.MethodPassword,
//		Kind:   auth.KindKnowledge,
//		At:     time.Now(),
//	}
type Factor struct {
	// Method is how the factor was verified.
	Method Method `json:"method"`

	// Kind is what the factor proves. [Identity.Level] is derived from it.
	Kind Kind `json:"kind"`

	// At is when the factor was verified. [Guard] stamps it with its own clock,
	// except that a non-zero time earlier than the guard's clock is kept, so a
	// provider's claim about when the user authenticated can make a factor older
	// but never fresher: the zero time, and any later or future time, become the
	// guard's clock. The zero time on an identity built by hand means unknown and
	// is never fresh.
	At time.Time `json:"at"`
}

// Level summarizes how strongly an [Identity] was authenticated. It is derived
// from the identity's factors by [Identity.Level], never set directly.
//
// Example:
//
//	identity := auth.NewIdentity("42")
//	if identity.Level() < auth.LevelSingle {
//		return auth.ErrUnauthenticated
//	}
type Level int

const (
	// LevelNone means the identity has no factors.
	LevelNone Level = iota

	// LevelSingle means the identity has factors, but not two distinct
	// knowledge, possession or inherence kinds.
	LevelSingle

	// LevelMulti means the identity has factors of at least two distinct kinds
	// among [KindKnowledge], [KindPossession] and [KindInherence].
	LevelMulti
)

// Identity is who is acting: a subject, how it was authenticated and what it may
// do (its scopes and roles). It is an immutable value that carries no application user type, so any
// package can read it from a context with [FromContext]. Build one with
// [NewIdentity]. The zero Identity has an empty subject and no factors.
//
// Getters return copies of slices and maps, so callers cannot change an
// identity after it is built.
//
// Example:
//
//	identity := auth.NewIdentity("42", {
//		Factors: {
//			{
//				Method: auth.MethodPassword,
//				Kind:   auth.KindKnowledge,
//			},
//		},
//		Scopes: {
//			"posts:write",
//		},
//		Roles: {
//			"editor",
//		},
//	})
//	fmt.Println(identity.Subject(), identity.Level() == auth.LevelSingle)
type Identity struct {
	// subject is the user's stable subject, see [ValidateSubject].
	subject string

	// factors are the verified proofs, copied on input and on output.
	factors []Factor

	// scopes are the granted scopes, copied on input and on output.
	scopes []string

	// roles are the role names the subject holds, copied on input and on output.
	roles []string

	// actor is the subject acting on behalf of the identity, empty if none.
	actor string

	// record is what the user provider knows about the user.
	record UserRecord

	// session is true only for identities built by [Guard.Authenticator]. There
	// is no option for it, so no other authenticator, such as a bearer
	// token verifier, can claim to be a browser session.
	session bool
}

// IdentityOptions configures [NewIdentity]. Several literals merge as described
// for [options.Merge]: a later non-empty list replaces an earlier one whole, so
// give the complete list in one literal. Lists and the claims map are copied.
//
// Example:
//
//	identity := auth.NewIdentity("42", {
//		Scopes: {
//			"read",
//		},
//		Actor: "support-7",
//	})
type IdentityOptions struct {
	// Factors are the verified proofs, in order. The default, empty, is none,
	// which is [LevelNone].
	Factors []Factor

	// Scopes are the granted scopes. They are opaque strings; use gate.HasScopes
	// to require them. The default, empty, is none.
	Scopes []string

	// Roles are the role names the subject holds. Roles are opaque strings with
	// no validation or hierarchy here: whoever builds the identity puts the
	// expanded set on it (every role held, including the roles those include),
	// and gate.HasRole and gate.HasAnyRole compare names only.
	// [Guard.Authenticator] sets them from [GuardOptions.Grants]; bearer-token
	// identities normally carry none, because a token holds scopes, not roles.
	// The default, empty, is none.
	Roles []string

	// Actor is the subject acting on behalf of the identity, for example a
	// support agent impersonating a user. The default, empty, means the identity
	// acts for itself.
	Actor string

	// Record is what the user provider knows about the user, including the
	// application's own user in [UserRecord.Value], which [UserFromContext] and
	// gate rules read. The default is the zero record. The claims map is copied.
	Record UserRecord
}

// NewIdentity publishes an immutable [Identity] for subject. NewIdentity does
// not validate subject: authenticators that take it from untrusted input should
// check it with [ValidateSubject] first. Every slice and the claims map of the
// literals are copied.
//
// Example:
//
//	identity := auth.NewIdentity("42", {
//		Factors: {
//			{
//				Method: auth.MethodPassword,
//				Kind:   auth.KindKnowledge,
//			},
//		},
//	})
//	ctx := auth.NewContext(ctx, identity)
func NewIdentity(subject string, layers ...IdentityOptions) Identity {
	settings := options.Merge(layers)
	record := settings.Record
	record.Claims = maps.Clone(record.Claims)

	return Identity{
		subject: subject,
		factors: settings.Factors,
		scopes:  settings.Scopes,
		roles:   settings.Roles,
		actor:   settings.Actor,
		record:  record,
	}
}

// Subject returns the stable subject of the user.
//
// Example:
//
//	fmt.Println(auth.NewIdentity("42").Subject())
func (identity Identity) Subject() string {
	return identity.subject
}

// Factors returns a copy of the verified factors, in the order they were added.
//
// Example:
//
//	identity := auth.NewIdentity("42", {
//		Factors: {
//			{
//				Method: auth.MethodPassword,
//				Kind:   auth.KindKnowledge,
//			},
//		},
//	})
//	fmt.Println(len(identity.Factors()))
func (identity Identity) Factors() []Factor {
	return slices.Clone(identity.factors)
}

// Level derives the authentication level from the factors. No factors is
// [LevelNone]. Factors of at least two distinct kinds among [KindKnowledge],
// [KindPossession] and [KindInherence] are [LevelMulti]; two passwords are not.
// [KindFederated] and unknown kinds never count toward [LevelMulti], so any
// other non-empty set of factors is [LevelSingle].
//
// Example:
//
//	identity := auth.NewIdentity("42", {
//		Factors: {
//			{
//				Method: "federated",
//				Kind:   auth.KindFederated,
//			},
//		},
//	})
//	fmt.Println(identity.Level() == auth.LevelSingle)
func (identity Identity) Level() Level {
	if len(identity.factors) == 0 {
		return LevelNone
	}

	var kinds []Kind

	for _, factor := range identity.factors {
		switch factor.Kind {
		case KindKnowledge, KindPossession, KindInherence:
			if !slices.Contains(kinds, factor.Kind) {
				kinds = append(kinds, factor.Kind)
			}
		}
	}

	if len(kinds) >= 2 {
		return LevelMulti
	}

	return LevelSingle
}

// Session reports whether the identity comes from a browser session, which only
// [Guard.Authenticator] can set. Credential routes of every module check it
// (see [RequireSession] and [Guard.ConfirmHandler]) because an identity carried
// by a bearer token must not enroll, change or confirm credentials. An identity
// built with [NewIdentity] is never a session.
//
// Example:
//
//	identity := auth.NewIdentity("42")
//	fmt.Println(identity.Session()) // false
func (identity Identity) Session() bool {
	return identity.session
}

// Scopes returns a copy of the granted scopes.
//
// Example:
//
//	identity := auth.NewIdentity("42", {
//		Scopes: {
//			"read",
//		},
//	})
//	fmt.Println(identity.Scopes())
func (identity Identity) Scopes() []string {
	return slices.Clone(identity.scopes)
}

// Roles returns a copy of the role names, in the order they were added. A nil
// result means the identity holds no roles.
//
// Example:
//
//	identity := auth.NewIdentity("42", {
//		Roles: {
//			"editor",
//		},
//	})
//	fmt.Println(identity.Roles())
func (identity Identity) Roles() []string {
	return slices.Clone(identity.roles)
}

// Actor returns the subject acting on behalf of the identity, or "" when the
// identity acts for itself.
//
// Example:
//
//	fmt.Println(auth.NewIdentity("42").Actor() == "")
func (identity Identity) Actor() string {
	return identity.actor
}

// Record returns what the user provider knew about the user when the identity
// was built; the zero record if none was attached. The claims map is a copy.
//
// Example:
//
//	record := auth.NewIdentity("42").Record()
//	fmt.Println(record.Value == nil)
func (identity Identity) Record() UserRecord {
	record := identity.record
	record.Claims = maps.Clone(record.Claims)

	return record
}
