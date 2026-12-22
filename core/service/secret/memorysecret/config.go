package memorysecret

// Options configures [New]. Its zero value starts with no secrets. When [New]
// receives several literals, each non-zero field of a later one replaces the
// earlier value (see [options.Merge]).
//
// Example:
//
//	driver := memorysecret.New({
//		Values: map[string][]byte{"api-token": []byte("fixture")},
//	})
//	value, err := driver.Get(ctx, secret.Reference{Name: "api-token"})
//	if err != nil {
//		return err
//	}
//	useCredential(value.Data)
type Options struct {
	// Values seeds version 1 of each named secret. The map is copied when the
	// literals are merged and every byte slice is copied again by New, so later
	// edits to the input or to returned values cannot change the driver's
	// seeds. A later literal replaces the whole map; nil or empty starts with
	// no secrets.
	Values map[string][]byte
}
