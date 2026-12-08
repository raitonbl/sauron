package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

// What a values file holds before its first value.
const newValuesFile = "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\nspec:\n"

func (s *projectService) SaveValues(ctx context.Context, name string, changes []execservice.ValueChange) error {
	s.values.Lock()
	defer s.values.Unlock()
	e, err := s.lookup(name)
	if err != nil {
		return err
	}
	if e.Kind == execmodel.ProjectKindGit {
		return s.underLock(ctx, e.Path, func() error {
			marker, err := git.ReadMarker(e.Path)
			if err != nil {
				return err
			}
			marker.Values = withChanges(marker.Values, changes)
			return git.WriteMarker(e.Path, marker)
		})
	}
	return s.saveValuesFile(name, changes)
}

func withChanges(values map[string]string, changes []execservice.ValueChange) map[string]string {
	out := maps.Clone(values)
	if out == nil {
		out = map[string]string{}
	}
	for _, c := range changes {
		if c.Value == nil {
			delete(out, c.Name)
		} else {
			out[c.Name] = *c.Value
		}
	}
	return out
}

// Read and written through the projects root, so that no link leads the write out of home.
func (s *projectService) saveValuesFile(name string, changes []execservice.ValueChange) error {
	projects, err := s.openProjects()
	if err != nil {
		return err
	}
	defer func() { _ = projects.Close() }()
	dir, err := projects.OpenRoot(name)
	if err != nil {
		return fmt.Errorf("%w: %w", execservice.ErrProjectNotFound, err)
	}
	defer func() { _ = dir.Close() }()
	file, err := findOne(dir, valuesFiles)
	if err != nil {
		return fmt.Errorf("project: %s: %w", name, err)
	}
	return editValueFile(dir, name, file, valuesFiles[0], newValuesFile, changes)
}

// Writes file in dir with changes applied, a .json file as JSON, else as YAML; file "" creates create from empty.
func editValueFile(dir *os.Root, name, file, create, empty string, changes []execservice.ValueChange) error {
	var data []byte
	var err error
	if file == "" {
		file, data = create, []byte(empty)
	} else if data, err = readFile(dir, file); err != nil {
		return err
	}
	edit := editYAMLValues
	if filepath.Ext(file) == ".json" {
		edit = editJSONValues
	}
	out, err := edit(data, changes)
	if err != nil {
		return fmt.Errorf("project: %s/%s: %w", name, file, err)
	}
	return writeFileIn(dir, file, out)
}

// Edits the document's nodes, so that its comments and the order of its keys stay.
func editYAMLValues(data []byte, changes []execservice.ValueChange) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err //nolint:wrapcheck // the caller names the file
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("not a mapping")
	}
	spec := mappingOf(doc.Content[0], "spec")
	for _, c := range changes {
		i := keyIndex(spec, c.Name)
		switch {
		case c.Value == nil && i >= 0:
			spec.Content = append(spec.Content[:i], spec.Content[i+2:]...)
		case c.Value == nil:
		case i >= 0:
			node := scalarOf(c)
			node.LineComment = spec.Content[i+1].LineComment
			spec.Content[i+1] = node
		default:
			spec.Content = append(spec.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: c.Name}, scalarOf(c))
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err //nolint:wrapcheck // the caller names the file
	}
	if err := enc.Close(); err != nil {
		return nil, err //nolint:wrapcheck // the caller names the file
	}
	return buf.Bytes(), nil
}

// The mapping under key, added or put in place of a value that is not one (spec: with nothing after it).
func mappingOf(m *yaml.Node, key string) *yaml.Node {
	i := keyIndex(m, key)
	if i < 0 {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, nil)
		i = len(m.Content) - 2
	}
	value := m.Content[i+1]
	if value == nil || value.Kind != yaml.MappingNode {
		value = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		m.Content[i+1] = value
	}
	if len(value.Content) == 0 {
		value.Style = 0 // spec: {} grows as a block
	}
	return value
}

func keyIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func scalarOf(c execservice.ValueChange) *yaml.Node {
	tag, value := "!!str", *c.Value
	switch c.Type {
	case config.TypeBoolean:
		tag = "!!bool"
		if b, err := strconv.ParseBool(value); err == nil {
			value = strconv.FormatBool(b)
		}
	case config.TypeInteger:
		tag = "!!int"
	case config.TypeNumber:
		tag = "!!int"
		if strings.ContainsAny(value, ".eE") {
			tag = "!!float"
		}
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
}

// JSON has no comments to keep: the document is decoded, changed and written indented.
func editJSONValues(data []byte, changes []execservice.ValueChange) ([]byte, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var doc map[string]any
	if err := d.Decode(&doc); err != nil {
		return nil, err //nolint:wrapcheck // the caller names the file
	}
	spec, _ := doc["spec"].(map[string]any)
	if spec == nil {
		spec = map[string]any{}
	}
	for _, c := range changes {
		if c.Value == nil {
			delete(spec, c.Name)
			continue
		}
		spec[c.Name] = jsonValueOf(c)
	}
	doc["spec"] = spec
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller names the file
	}
	return append(out, '\n'), nil
}

func jsonValueOf(c execservice.ValueChange) any {
	switch c.Type {
	case config.TypeBoolean:
		if b, err := strconv.ParseBool(*c.Value); err == nil {
			return b
		}
	case config.TypeInteger, config.TypeNumber:
		if _, err := strconv.ParseFloat(*c.Value, 64); err == nil {
			return json.Number(*c.Value)
		}
	}
	return *c.Value
}

// Atomic, through root: a reader sees the old file or the new one. The file keeps its mode.
func writeFileIn(root *os.Root, name string, data []byte) error {
	mode := fs.FileMode(0o644)
	if info, err := root.Stat(name); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := "." + name + ".tmp"
	err := root.WriteFile(tmp, data, mode)
	if err == nil {
		err = root.Chmod(tmp, mode)
	}
	if err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		_ = root.Remove(tmp)
		return fmt.Errorf("project: write %s: %w", name, err)
	}
	return nil
}
