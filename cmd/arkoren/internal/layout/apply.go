package layout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"arkoren.dev/cmd/arkoren/internal/console"
	"arkoren.dev/cmd/arkoren/internal/files"
	"arkoren.dev/cmd/arkoren/internal/scaffold"
)

// refuseExisting returns a usage error when rel, a slash path relative to the
// project root, exists (including as a dangling symlink).
func (project *Project) refuseExisting(rel string) error {
	_, err := os.Lstat(filepath.Join(project.Root, filepath.FromSlash(rel)))

	if err == nil {
		return console.Fail(console.TypeFileConflict,
			[]console.Step{{
				Text: "Choose another name, or move the existing file aside; arkoren add never overwrites",
			}},
			"%s already exists", rel)
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("inspect %s: %w", rel, err)
	}

	return nil
}

// render appends the file rendered from the embedded template to the plan
// after checking its target does not exist.
func (project *Project) render(plan *Plan, templates fs.FS, template, target string, data map[string]string) error {
	if err := project.refuseExisting(target); err != nil {
		return err
	}

	content, err := scaffold.RenderFile(template, data, templates)

	if err != nil {
		return fmt.Errorf("render %s: %w", target, err)
	}

	plan.Create = append(plan.Create, files.File{Path: filepath.FromSlash(target), Content: content})

	return nil
}

// planEdit reads rel, lets edit compute the new content and the inserted
// lines, and appends the result to the plan.
func (project *Project) planEdit(plan *Plan, rel string, edit func([]byte) ([]byte, []string, error)) error {
	original, err := os.ReadFile(filepath.Join(project.Root, filepath.FromSlash(rel)))

	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}

	content, inserted, err := edit(original)

	if err != nil {
		return err
	}

	if len(inserted) == 0 {
		return nil
	}

	plan.Edit = append(plan.Edit, Edit{Path: rel, Inserted: inserted, original: original, content: content})

	return nil
}

// Apply writes a plan: new files first, created exclusively so an existing path
// is never replaced, then the edits of existing files. Creating before editing
// means a collision stops the operation before any user code is touched.
//
// Each edit is rechecked against the content it was planned from and refused
// if the file changed since, so Apply never overwrites concurrent work. An
// edit replaces the file through a temporary file in the same directory and
// keeps its permissions; symlinks and non-regular files are refused. A failure
// partway can leave earlier new files in place; the error names the failing path.
//
// Example:
//
//	if err := project.Apply(ctx, plan); err != nil {
//		return err
//	}
func (project *Project) Apply(ctx context.Context, plan *Plan) error {
	if err := files.Write(ctx, project.Root, plan.Create); err != nil {
		return err
	}

	for _, edit := range plan.Edit {
		if err := project.writeEdit(ctx, edit); err != nil {
			return fmt.Errorf("edit %s: %w", edit.Path, err)
		}
	}

	return nil
}

// writeEdit replaces one file with its edited content, atomically within its
// directory.
func (project *Project) writeEdit(ctx context.Context, edit Edit) error {
	full := filepath.Join(project.Root, filepath.FromSlash(edit.Path))
	root, err := files.OpenDirectory(ctx, filepath.Dir(full), false)

	if err != nil {
		return err
	}

	// This closes only the directory handle; file Close errors are returned below.
	defer root.Close()

	name := path.Base(edit.Path)
	info, err := root.Lstat(name)

	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return console.UsageError("%s is a symlink or not a regular file", edit.Path)
	}

	current, err := root.ReadFile(name)

	if err != nil {
		return err
	}

	if !bytes.Equal(current, edit.original) {
		return console.UsageError("%s changed while arkoren add was planning; rerun the command", edit.Path)
	}

	temporary := name + ".arkoren-edit"
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())

	if err != nil {
		return err
	}

	_, err = file.Write(edit.content)

	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, root.Remove(temporary))
	}

	return root.Rename(temporary, name)
}
