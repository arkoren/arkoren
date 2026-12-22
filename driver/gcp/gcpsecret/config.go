package gcpsecret

// Options configures [New] and [NewFrom]. Every field is optional. When a
// constructor receives several literals, each non-zero field of a later one
// replaces the earlier value (see [options.Merge]). Options holds no native
// clients and no credentials.
//
// Example:
//
//	driver, err := gcpsecret.New(ctx, {
//		Project: "example-project",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type Options struct {
	// Project is the fallback project for unqualified secret names. Empty, the
	// default, requires fully qualified resource names and does not discover a
	// project through ADC. Fully qualified names always retain their explicit
	// project.
	//
	// Example:
	//
	//	record := gcpsecret.Options{
	//		Project: "example-project",
	//	}
	//	_ = record.Project
	Project string
}
