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
// already the SMTP port of inbox Shop". A relative storage path resolves
// against the file's folder, and a leading ~/ against the home folder.
func Load(path string) (Config, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: reading %s: %w", path, err)
	}

	var root yaml.Node
	if err := yaml.Load(source, &root); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	cfg := Config{}
	if root.Kind != 0 {
		if err := root.Load(&cfg, yaml.WithKnownFields()); err != nil {
			return Config{}, decodeError(path, &root, err)
		}
	}
	cfg.File = path
	cfg.Storage.Path = resolve(cfg.Storage.Path, filepath.Dir(path))

	cfg.fill()

	return cfg, cfg.problems().err(func(p problem) string {
		return fmt.Sprintf("%s:%d: %s: %s", path, line(&root, p.path), p.key, p.message)
	})
}

func resolve(path, dir string) string {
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
	wrongType    = regexp.MustCompile("^cannot construct !!\\w+ `(.*)` into (\\w+)")
)

// decodeError rewrites the YAML library's decode errors into Mailnook's
// file:line: key: message form.
func decodeError(path string, root *yaml.Node, err error) error {
	var loadErrors *yaml.LoadErrors
	if !errors.As(err, &loadErrors) {
		return fmt.Errorf("%s: %w", path, err)
	}

	var ps problems
	for _, e := range loadErrors.Errors {
		keys := locate(root, e.Mark.Line, e.Mark.Column)
		message := e.Message
		switch m := wrongType.FindStringSubmatch(message); {
		case unknownField.MatchString(message):
			message = "unknown key"
		case m != nil && strings.HasPrefix(m[2], "int"):
			message = fmt.Sprintf("%q isn't a number", m[1])
		case m != nil:
			message = fmt.Sprintf("%q isn't a %s", m[1], m[2])
		}
		ps.add(message, keys...)
	}

	return ps.err(func(p problem) string {
		return fmt.Sprintf("%s:%d: %s: %s", path, line(root, p.path), p.key, p.message)
	})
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
