package permission

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"arkoren.dev/core/auth/gate"
	"arkoren.dev/core/event"

	"arkoren.dev/ark/iam/internal/storage"
)

// Options configures [NewStore]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]); the
// lists of a later literal replace the earlier lists whole, and a field cannot
// be reset to its zero value by a later literal.
//
// Example:
//
//	permissions, err := permission.NewStore(provider, db, store, {
//		Roles: {
//			Viewer,
//			Editor,
//			Admin,
//		},
//		KeepOne: {
//			Admin,
//		},
//		CacheTTL: time.Minute,
//	})
type Options struct {
	// Instance selects a named instance: the table is prefixed "<instance>_",
	// the migration group gains ":<instance>" and cache keys are separated, so
	// two stores can share one database and one cache. The name is 1 to 20
	// bytes of [a-z0-9_] starting with a letter. The default, empty, is the
	// default instance.
	Instance string

	// Events publishes [GrantCreated], [GrantRevoked] and [HolderOrphaned]. The
	// default, nil, publishes nothing.
	Events *event.Bus

	// Define lists permissions that may be granted directly. The permissions of
	// [Options.Roles] are defined without it; use Define for permissions no
	// role grants, or to list every permission in one place. The values are
	// copied. An invalid permission makes [NewStore] fail. The default, empty,
	// defines none.
	Define []gate.Permission

	// Roles lists roles that may be assigned. Every role they include, directly
	// or transitively, is defined too and may be assigned on its own, and so is
	// every permission they hold. The values are copied. An invalid role, or a
	// role whose hierarchy differs from another definition with the same name,
	// makes [NewStore] fail. The default, empty, defines none.
	Roles []gate.Role

	// KeepOne protects roles against losing their last holder: a
	// [Store.RevokeRole] that would leave one of them with no holder answers
	// [ErrLastHolder] (409). Holders count through inclusion: with SuperAdmin
	// including Admin, a user assigned SuperAdmin holds Admin, so the direct
	// holder of Admin may lose it while that user remains, and revoking
	// SuperAdmin from the last holder of either is refused. Each role must be
	// defined by [Options.Roles]. A role with no holder yet is not protected
	// until it is first granted. The default, empty, protects none.
	//
	// It protects revokes only. [auth.UserProvider.Forget] still removes the
	// user and publishes [HolderOrphaned]. Permissions granted directly
	// ([Store.Grant]) have no last-holder protection: grant authority that must
	// never disappear, such as the [Options.Management] permission, through a
	// KeepOne role.
	//
	// On PostgreSQL and MySQL the check locks the holders' rows, so concurrent
	// revokes are serialized. SQLite has no row locks: a concurrent revoke may
	// fail with a busy or locked database error instead of waiting. That fails
	// safe: the last holder is never removed.
	KeepOne []gate.Role

	// CacheTTL caches the stored grants of each subject that [Store.Load]
	// reads, for CacheTTL in the store given to [NewStore]. Every write and
	// forget through the store clears the subject's entry after its transaction
	// commits, and a read inside a transaction of the store's database bypasses
	// the cache (see [Store.Load]). Clearing races with readers: a concurrent
	// [Store.Load] that read the rows just before the write committed can store
	// them just after the clear. A change therefore applies at once in the
	// common case and within CacheTTL at worst; changes made to the table by
	// other means also wait up to CacheTTL. The default, zero, reads the table
	// on every call; a negative value makes [NewStore] fail. The cache holds
	// what was granted, not what it means: definitions are applied on every
	// read, so a changed role takes effect at once.
	CacheTTL time.Duration

	// SelfService marks the self-service route as wanted: the facade of
	// arkoren.dev/ark/iam then mounts GET /me/permissions ([Store.SelfHandler]).
	// The default, false, mounts nothing. It changes nothing for an application
	// that mounts the handler itself.
	SelfService bool

	// Management turns the management handlers ([Store.UserHandler],
	// [Store.GrantHandler] and the others) on and names the permission a caller
	// must hold to use them. The facade then mounts the /users/{subject}
	// routes, and the permission must be defined by the store. The default, the
	// zero permission, leaves management off, and the handlers then panic at
	// composition; a permission built from an empty name is the zero
	// permission too, so it turns management off rather than failing.
	Management gate.Permission
}

// managed reports whether [Options.Management] names a permission.
func (settings Options) managed() bool {
	return settings.Management != (gate.Permission{})
}

// validate checks the settings that do not need the catalog.
func (settings Options) validate() error {
	if err := storage.ValidInstance(settings.Instance); err != nil {
		return err
	}
	if settings.CacheTTL < 0 {
		return errors.New("negative cache TTL")
	}
	for _, permission := range settings.Define {
		if err := permission.Err(); err != nil {
			return err
		}
	}
	for _, role := range slices.Concat(settings.Roles, settings.KeepOne) {
		if err := role.Err(); err != nil {
			return err
		}
	}
	if settings.managed() {
		if err := settings.Management.Err(); err != nil {
			return fmt.Errorf("management: %w", err)
		}
	}

	return nil
}
