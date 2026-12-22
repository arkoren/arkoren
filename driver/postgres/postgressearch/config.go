package postgressearch

// Options configures [NewFrom]. Every field is optional. When NewFrom receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]). The application owns the database and executes
// [Driver.Migrations]; construction never runs DDL.
//
// Example:
//
//	driver, err := postgressearch.NewFrom(db, {
//		Instance: "catalog",
//	})
//	if err != nil {
//		return err
//	}
//	return migrator.Add(driver.Migrations()...)
type Options struct {
	// Instance prefixes the table names and qualifies the migration group.
	// Empty, the default, selects the default tables and group; otherwise
	// [NewFrom] requires at most 40 bytes of [a-z0-9_]. Renaming an existing
	// instance is unsupported because it changes table names. Leading digits
	// are valid: generated SQL identifiers are quoted, while physical names,
	// migration groups, and advisory-lock identities retain their literal
	// bytes.
	Instance string
}
