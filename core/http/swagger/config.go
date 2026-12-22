package swagger

// DefaultTitle is the browser-tab title of the documentation page when
// [Options.Title] is empty.
//
// Example:
//
//	viewer, err := swagger.New("/openapi.json", {
//		Title: swagger.DefaultTitle,
//	})
//	if err != nil {
//		log.Fatal(err)
//	}
//	_ = viewer
const DefaultTitle = "API documentation"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	viewer, err := swagger.New("/openapi.json", {
//		Title: "Billing API",
//	})
//	if err != nil {
//		log.Fatal(err)
//	}
//	_ = viewer
type Options struct {
	// Title is the browser-tab title, plain text escaped when it is inserted
	// into the HTML document: HTML in it is displayed, not executed. Empty
	// selects [DefaultTitle]; an empty title cannot be requested, so use a
	// single space for a blank tab.
	Title string
}
