package scaffold

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"go/format"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"text/template"

	"arkoren.dev/cmd/arkoren/internal/files"
	"arkoren.dev/cmd/arkoren/internal/skill"
)

// Render discovers templates in lexical order and mirrors their layout in
// memory, removing only the .tmpl suffix from each output-relative path.
// Every .go file must pass gofmt before any writes can start.
// templates contains templates/; source contains skills/<name>/ for each
// managed skill.
func Render(ctx context.Context, options Options, templates fs.FS, source fs.FS) ([]files.File, error) {
	data := map[string]string{
		"Module":    options.Module,
		"Name":      filepath.Base(options.Folder),
		"SkillsDir": cmp.Or(options.SkillsDir, skill.DefaultSkillsDir),
		"Core":      ModulePins["arkoren.dev/core"],
		"MCP":       ModulePins["arkoren.dev/ark/mcp"],
	}

	if !options.NoAgentFiles {
		data["AgentFiles"] = "yes"
	}

	inventory := make([]files.File, 0)

	err := fs.WalkDir(templates, "templates", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		// templates/add holds the files of `arkoren add`, rendered one at a
		// time by the layout package; they are not part of a new project.
		if entry.IsDir() && path == "templates/add" {
			return fs.SkipDir
		}

		if entry.IsDir() || !strings.HasSuffix(path, ".tmpl") {
			return nil
		}

		relative := strings.TrimSuffix(strings.TrimPrefix(path, "templates/"), ".tmpl")

		if relative == "AGENTS.md" && options.NoAgentFiles {
			return nil
		}

		content, err := RenderFile(relative, data, templates)

		if err != nil {
			return fmt.Errorf("render %s: %w", relative, err)
		}

		inventory = append(inventory, files.File{
			Path:    filepath.FromSlash(relative),
			Content: content,
		})

		return nil
	})

	if err != nil {
		return nil, err
	}

	if !options.NoAgentFiles {
		agents, err := RenderSkill(ctx, data["SkillsDir"], source)

		if err != nil {
			return nil, err
		}

		inventory = append(inventory, agents...)
	}

	if !options.SkipTidy {
		// Reserve checksum ownership before tidy can modify an existing file.
		inventory = append(inventory, files.File{Path: "go.sum"})
	}

	slices.SortFunc(inventory, func(left, right files.File) int {
		// The ownership record marks a complete installation, even in a scaffold.
		if left.Path == right.Path {
			return 0
		}

		leftManifest := filepath.Base(left.Path) == skill.SkillManifestName
		rightManifest := filepath.Base(right.Path) == skill.SkillManifestName

		if leftManifest != rightManifest {
			if leftManifest {
				return 1
			}

			return -1
		}

		return strings.Compare(left.Path, right.Path)
	})

	return inventory, nil
}

// RenderSkill prefixes the same installation bytes used by skills install,
// for every managed skill in [skill.Names], each under its own directory.
func RenderSkill(ctx context.Context, dir string, source fs.FS) ([]files.File, error) {
	var inventory []files.File

	for _, name := range skill.Names {
		bundle, err := skill.LoadNamedBundle(ctx, source, name)

		if err != nil {
			return nil, err
		}

		installed, err := skill.Files(bundle)

		if err != nil {
			return nil, err
		}

		for _, file := range installed {
			file.Path = filepath.Join(filepath.FromSlash(dir), name, filepath.FromSlash(file.Path))
			inventory = append(inventory, file)
		}
	}

	return inventory, nil
}

// RenderFile selects a template by its complete relative path without the
// .tmpl suffix.
func RenderFile(path string, data map[string]string, templates fs.FS) ([]byte, error) {
	definition, err := template.ParseFS(templates, "templates/"+path+".tmpl")

	if err != nil {
		return nil, err
	}

	var buffer bytes.Buffer

	if err := definition.Execute(&buffer, data); err != nil {
		return nil, err
	}

	if strings.HasSuffix(path, ".go") {
		return format.Source(buffer.Bytes())
	}

	return buffer.Bytes(), nil
}
