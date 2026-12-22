package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"arkoren.dev/core/options"
)

// UserDriverOptions configures [NewUserDriver]. The constructor is generic in the
// user type U, and Go cannot infer a literal's type from another argument, so
// the functions are untyped fields checked when the driver is built: each must be
// a func(U) string, func(U) map[string]any and func(U) bool respectively, and a
// function of another type makes [NewUserDriver] return an error wrapping
// plain configuration error. Several
// literals merge as described for [options.Merge]: a later non-nil field
// replaces an earlier one.
//
// Example:
//
//	driver, err := auth.NewUserDriver(loadUser, userID, {
//		Version: func(user User) string { return user.PasswordVersion },
//	})
type UserDriverOptions struct {
	// Version is a func(U) string that derives [UserRecord.Version] from a user.
	// The default, nil, leaves the version empty.
	Version any

	// Claims is a func(U) map[string]any that derives [UserRecord.Claims] from a
	// user. The default, nil, leaves the claims nil.
	Claims any

	// Disabled is a func(U) bool that reports a user that exists but may not act;
	// [TypedUserDriver.Find] then returns [ErrUserDisabled]. The default, nil,
	// means never.
	Disabled any
}

// userDriverFuncs are the typed record derivations of a [TypedUserDriver].
type userDriverFuncs[U any] struct {
	// version derives [UserRecord.Version]; nil leaves it empty.
	version func(U) string

	// claims derives [UserRecord.Claims]; nil leaves it nil.
	claims func(U) map[string]any

	// disabled reports a user that exists but may not act; nil means never.
	disabled func(U) bool
}

// typedFunc asserts that value, an [UserDriverOptions] field, is nil or a T.
func typedFunc[T any](name string, value any) (T, error) {
	var zero T

	if value == nil {
		return zero, nil
	}

	typed, ok := value.(T)

	if !ok {
		return zero, fmt.Errorf("auth: user driver option %s is %T, want %T", name, value, zero)
	}

	return typed, nil
}

// TypedUserDriver is a [UserDriver] that adapts an application's typed loader.
// It converts subjects to the identifier type K, loads the user U, and builds
// the [UserRecord] from it. Create it with [NewUserDriver].
//
// Example:
//
//	driver, err := auth.NewUserDriver(loadUser, func(user User) int64 { return user.ID })
//	subject, err := driver.Subject(User{ID: 42}) // "42"
type TypedUserDriver[K comparable, U any] struct {
	// load fetches a user by identifier.
	load func(context.Context, K) (U, error)

	// id reports the identifier of a user.
	id func(U) K

	// settings are the optional record derivations.
	settings userDriverFuncs[U]
}

// NewUserDriver returns a [TypedUserDriver] that loads users with load and
// identifies them with id. K must be a string kind, an integer kind, or a type
// implementing both [encoding.TextMarshaler] and (through its pointer)
// [encoding.TextUnmarshaler], such as UUID, xid and ULID types; any other K
// fails with an error wrapping [ErrInvalidSubject] so the mistake surfaces at
// setup. It also fails for a nil load or id, and for an option function whose
// type does not match U (see [UserDriverOptions]).
//
// load reports a deleted user with [ErrUserNotFound] (or an error wrapping it);
// returning a nil pointer with a nil error counts as not found too. Other loader
// errors pass through unchanged.
//
// Example:
//
//	driver, err := auth.NewUserDriver(
//		func(ctx context.Context, id int64) (User, error) { return store.User(ctx, id) },
//		func(user User) int64 { return user.ID },
//		{
//			Disabled: func(user User) bool { return user.Suspended },
//		},
//	)
func NewUserDriver[K comparable, U any](
	load func(context.Context, K) (U, error),
	id func(U) K,
	layers ...UserDriverOptions,
) (*TypedUserDriver[K, U], error) {
	if load == nil || id == nil {
		return nil, errors.New("auth: nil user loader or identifier function")
	}

	if err := checkSubjectType[K](); err != nil {
		return nil, err
	}

	settings := options.Merge(layers)

	version, err := typedFunc[func(U) string]("Version", settings.Version)

	if err != nil {
		return nil, err
	}

	claims, err := typedFunc[func(U) map[string]any]("Claims", settings.Claims)

	if err != nil {
		return nil, err
	}

	disabled, err := typedFunc[func(U) bool]("Disabled", settings.Disabled)

	if err != nil {
		return nil, err
	}

	funcs := userDriverFuncs[U]{version: version, claims: claims, disabled: disabled}

	return &TypedUserDriver[K, U]{load: load, id: id, settings: funcs}, nil
}

// Subject returns the subject of user, derived from the identifier function.
// It returns an error wrapping [ErrInvalidSubject] when the identifier does not
// render to a valid subject, such as an empty string.
//
// Example:
//
//	subject, err := driver.Subject(user)
//	if err != nil {
//		return err
//	}
//	err = users.Forget(ctx, subject)
func (driver *TypedUserDriver[K, U]) Subject(user U) (string, error) {
	return formatSubject(driver.id(user))
}

// Find implements [UserDriver]. It parses subject canonically (an error
// wrapping [ErrInvalidSubject] otherwise, never [ErrUserNotFound]), calls the
// loader, and returns [ErrUserNotFound] for a nil pointer with a nil error and
// [ErrUserDisabled] when the Disabled function reports the user. The record's
// Value is the loaded U.
//
// Example:
//
//	record, err := driver.Find(ctx, "42")
//	if err != nil {
//		return err
//	}
//	user := record.Value.(User)
func (driver *TypedUserDriver[K, U]) Find(ctx context.Context, subject string) (UserRecord, error) {
	id, err := parseSubject[K](subject)

	if err != nil {
		return UserRecord{}, err
	}

	user, err := driver.load(ctx, id)

	if err != nil {
		return UserRecord{}, err
	}

	if value := reflect.ValueOf(&user).Elem(); (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) && value.IsNil() {
		return UserRecord{}, ErrUserNotFound
	}

	if driver.settings.disabled != nil && driver.settings.disabled(user) {
		return UserRecord{}, ErrUserDisabled
	}

	record := UserRecord{Subject: subject, Value: user}

	if driver.settings.version != nil {
		record.Version = driver.settings.version(user)
	}

	if driver.settings.claims != nil {
		record.Claims = driver.settings.claims(user)
	}

	return record, nil
}
