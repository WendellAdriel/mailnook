package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// FileName is the name Mailnook looks for in the current folder.
const FileName = "mailnook.yaml"

// Find returns the config file to read: explicit when set, then
// mailnook.yaml in the current folder, then the user's
// ~/.config/mailnook/mailnook.yaml. It returns an empty path when there's no
// file, and an error when explicit doesn't exist.
func Find(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("config: reading %s: %w", explicit, err)
		}

		return explicit, nil
	}
	if _, err := os.Stat(FileName); err == nil {
		return FileName, nil
	}
	if path := userFile(); path != "" {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}

	return "", nil
}

// userFile returns ~/.config/mailnook/mailnook.yaml, honoring
// XDG_CONFIG_HOME, on every platform.
func userFile() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(home, ".config")
	}

	return filepath.Join(base, "mailnook", FileName)
}

// Load reads and checks the file at path. Every problem names the file, the
// line, and the key, such as "mailnook.yaml:7: inboxes[1].port: 2525 is
// already the SMTP port of inbox Shop". Keys the file leaves out keep their
// defaults, and a file may list no inboxes. A relative storage path resolves
// against the file's folder, and a leading ~/ against the home folder.
func Load(path string) (Config, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: reading %s: %w", path, err)
	}

	var root yaml.Node
	if err := yaml.Unmarshal(source, &root); err != nil {
		if syntax, ok := errors.AsType[*yaml.LoadError](err); ok {
			return Config{}, fmt.Errorf("%s:%d: %s", path, syntax.Mark.Line, syntax.Message)
		}
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}

	cfg := Default()
	var ps problems
	if root.Kind != 0 {
		if err := root.Load(&cfg, yaml.WithKnownFields()); err != nil {
			decoded, ok := errors.AsType[*yaml.LoadErrors](err)
			if !ok {
				return Config{}, fmt.Errorf("%s: %w", path, err)
			}
			ps = decodeProblems(&root, decoded)
		}
	}
	cfg.File = path
	cfg.Storage.Path = ResolvePath(cfg.Storage.Path, filepath.Dir(path))
	cfg.fill()
	ps = append(ps, cfg.problems()...)

	return cfg, ps.err(func(p problem) string {
		at := p.line
		if at == 0 {
			at = line(&root, p.path)
		}

		return fmt.Sprintf("%s:%d: %s", path, at, p)
	})
}

// ResolvePath expands a leading ~/ to the home folder and makes a relative
// path start from dir. An empty path stays empty.
func ResolvePath(path, dir string) string {
	switch {
	case path == "":
		return ""
	case path == "~" || strings.HasPrefix(path, "~/"):
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[1:])
		}
	case !filepath.IsAbs(path):
		return filepath.Join(dir, path)
	}

	return filepath.Clean(path)
}

var (
	unknownField = regexp.MustCompile(`^field (\S+) not found`)
	wrongType    = regexp.MustCompile("^cannot construct !!\\w+(?: `(.*)`)? into (\\S+)")
)

// decodeProblems rewrites the YAML library's decode errors in Mailnook's
// words, keeping the line the library found each one on.
func decodeProblems(root *yaml.Node, decoded *yaml.LoadErrors) problems {
	var ps problems
	for _, e := range decoded.Errors {
		message := e.Message
		switch m := wrongType.FindStringSubmatch(message); {
		case unknownField.MatchString(message):
			message = "unknown key"
		case m != nil && m[1] != "":
			message = fmt.Sprintf("%q isn't %s", m[1], kind(m[2]))
		case m != nil:
			message = "must be " + kind(m[2])
		}
		ps.add(message, locate(root, e.Mark.Line, e.Mark.Column)...)
		ps[len(ps)-1].line = e.Mark.Line
	}

	return ps
}

// kind names a Go type the way the file's reader thinks of it.
func kind(goType string) string {
	switch {
	case strings.HasPrefix(goType, "[]"):
		return "a list"
	case strings.HasPrefix(goType, "int"), strings.HasPrefix(goType, "uint"):
		return "a number"
	case goType == "bool":
		return "true or false"
	case goType == "string":
		return "text"
	}

	return "a group of settings"
}

// line returns the line of the key at path, or of the deepest part of path
// the file has, such as the inboxes key when the list is empty.
func line(root *yaml.Node, path []any) int {
	node := document(root)
	if node == nil {
		return 1
	}
	at := node.Line
	for _, part := range path {
		switch part := part.(type) {
		case string:
			key, value := entry(node, part)
			if key == nil {
				return at
			}
			at, node = key.Line, value
		case int:
			if node.Kind != yaml.SequenceNode || part >= len(node.Content) {
				return at
			}
			node = node.Content[part]
			at = node.Line
		}
	}

	return at
}

// locate returns the key path of the node at line and column.
func locate(root *yaml.Node, line, column int) []any {
	var walk func(node *yaml.Node, path []any) []any
	walk = func(node *yaml.Node, path []any) []any {
		switch node.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(node.Content); i += 2 {
				key, value := node.Content[i], node.Content[i+1]
				here := append(path[:len(path):len(path)], key.Value)
				if key.Line == line && key.Column == column {
					return here
				}
				if found := walk(value, here); found != nil {
					return found
				}
			}
		case yaml.SequenceNode:
			for i, item := range node.Content {
				if found := walk(item, append(path[:len(path):len(path)], i)); found != nil {
					return found
				}
			}
		}
		if node.Line == line && node.Column == column {
			return path
		}

		return nil
	}

	if node := document(root); node != nil {
		return walk(node, nil)
	}

	return nil
}

func document(root *yaml.Node) *yaml.Node {
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		return root.Content[0]
	}

	return nil
}

func entry(node *yaml.Node, name string) (key, value *yaml.Node) {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == name {
			return node.Content[i], node.Content[i+1]
		}
	}

	return nil, nil
}
