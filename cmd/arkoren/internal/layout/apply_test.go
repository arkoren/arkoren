package layout_test

import (
	"testing"

	"arkoren.dev/cmd/arkoren/internal/layout"
)

// TestApplyRefusesChangedEdit protects files modified between plan and write.
func TestApplyRefusesChangedEdit(t *testing.T) {
	t.Parallel()

	root := scaffoldProject(t)
	project := load(t, root)
	plan, err := project.AddFeature(layout.FeatureOptions{
		Name:     "orders",
		Surfaces: []string{"web"},
	}, templates)

	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, root, "internal/bootstrap/server/compose.go", read(t, root, "internal/bootstrap/server/compose.go")+"\n// changed\n")

	requireUsage(t, project.Apply(t.Context(), plan), "changed while")
}
