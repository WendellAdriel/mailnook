// Package config reads mailnook.yaml and checks the settings Mailnook runs
// with, whether they come from the file, the command line, or the defaults.
package config

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// The defaults Mailnook runs with when neither the file nor a flag sets a
// value.
const (
	DefaultHost        = "127.0.0.1"
	DefaultSMTPPort    = 2525
	DefaultWebPort     = 9025
	DefaultMaxMessages = 500
)

// Template is the commented mailnook.yaml that `mailnook init` writes.
//
//go:embed mailnook.yaml
var Template []byte

// Config holds every setting Mailnook runs with.
type Config struct {
	// File is the mailnook.yaml the settings came from, or empty.
	File    string  `yaml:"-"`
	Host    string  `yaml:"host"`
	Web     Web     `yaml:"web"`
	Storage Storage `yaml:"storage"`
	Inboxes []Inbox `yaml:"inboxes"`
}

// Web configures the web UI and JSON API.
type Web struct {
	Port int `yaml:"port"`
}

// Storage configures where messages are kept. An empty Path keeps them in
// memory.
type Storage struct {
	Path        string `yaml:"path"`
	MaxMessages int    `yaml:"max_messages"`
}

// Inbox is one SMTP listener and the messages it received.
type Inbox struct {
	Name string `yaml:"name"`
	Port int    `yaml:"port"`
	// Auth, when set, is the only login the inbox accepts. When nil, any
	// login or none is accepted.
	Auth        *Auth `yaml:"auth"`
	MaxMessages int   `yaml:"max_messages"`
}

// Slug returns the inbox's name as it appears in web addresses: lowercase
// letters and numbers, with a dash for each run of anything else, so "Inbox 1"
// becomes inbox-1.
func (i Inbox) Slug() string {
	var slug strings.Builder
	dash := false
	for _, r := range strings.ToLower(i.Name) {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			dash = slug.Len() > 0
			continue
		}
		if dash {
			slug.WriteByte('-')
			dash = false
		}
		slug.WriteRune(r)
	}

	return slug.String()
}

// Auth is the login an inbox requires.
type Auth struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// Default returns the settings Mailnook runs with when there's no file.
func Default() Config {
	return Config{Host: DefaultHost, Web: Web{Port: DefaultWebPort}, Storage: Storage{MaxMessages: DefaultMaxMessages}}
}

// Numbered returns count inboxes named Inbox 1 to count, listening on
// consecutive ports from first.
func Numbered(count, first int) []Inbox {
	inboxes := make([]Inbox, count)
	for i := range inboxes {
		inboxes[i] = Inbox{Name: "Inbox " + strconv.Itoa(i+1), Port: first + i}
	}

	return inboxes
}

// Check fills each inbox's message limit from the storage limit and reports
// every problem with the settings at once, including a missing inbox, which
// a file may leave to the --inboxes flag.
func (c *Config) Check() error {
	c.fill()
	ps := c.problems()
	if len(c.Inboxes) == 0 {
		ps.add("list at least one inbox", "inboxes")
	}

	return ps.err(func(p problem) string { return p.String() })
}

func (c *Config) fill() {
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		c.Host = DefaultHost
	}
	for i := range c.Inboxes {
		if c.Inboxes[i].MaxMessages == 0 {
			c.Inboxes[i].MaxMessages = c.Storage.MaxMessages
		}
	}
}

type problem struct {
	// path locates the key in the file, such as ["inboxes", 1, "port"].
	path    []any
	key     string
	message string
	// line is where the YAML library found the problem, or zero to look the
	// key up by path.
	line int
}

// String returns "key: message", or the message alone for the whole file.
func (p problem) String() string {
	if p.key == "" {
		return p.message
	}

	return p.key + ": " + p.message
}

type problems []problem

func (ps *problems) add(message string, path ...any) {
	var key strings.Builder
	for _, part := range path {
		switch part := part.(type) {
		case int:
			fmt.Fprintf(&key, "[%d]", part)
		default:
			if key.Len() > 0 {
				key.WriteByte('.')
			}
			fmt.Fprint(&key, part)
		}
	}
	*ps = append(*ps, problem{path: path, key: key.String(), message: message})
}

func (ps problems) err(format func(p problem) string) error {
	if len(ps) == 0 {
		return nil
	}
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = format(p)
	}

	return &Error{Problems: lines}
}

// Error lists every problem with the settings, one per line.
type Error struct {
	Problems []string
}

func (e *Error) Error() string {
	return strings.Join(e.Problems, "\n")
}

func (c *Config) problems() problems {
	var ps problems
	checkPort(&ps, c.Web.Port, "web", "port")
	if c.Storage.MaxMessages < 1 {
		ps.add("must be 1 or more", "storage", "max_messages")
	}

	names := map[string]string{}
	ports := map[int]string{}
	for i, inbox := range c.Inboxes {
		name, slug := strings.TrimSpace(inbox.Name), inbox.Slug()
		switch first, taken := names[slug]; {
		case name == "":
			ps.add("give the inbox a name", "inboxes", i, "name")
		case slug == "":
			ps.add("use at least one letter or number in the name", "inboxes", i, "name")
		case taken:
			ps.add(fmt.Sprintf("%s and %s share the web address /inboxes/%s: rename one", first, name, slug), "inboxes", i, "name")
		default:
			names[slug] = name
		}

		switch first, taken := ports[inbox.Port]; {
		case !checkPort(&ps, inbox.Port, "inboxes", i, "port"):
		case inbox.Port == c.Web.Port:
			ps.add(strconv.Itoa(inbox.Port)+" is already the web port", "inboxes", i, "port")
		case taken:
			ps.add(fmt.Sprintf("%d is already the SMTP port of inbox %s", inbox.Port, first), "inboxes", i, "port")
		default:
			ports[inbox.Port] = name
		}

		if inbox.Auth != nil && (inbox.Auth.Username == "" || inbox.Auth.Password == "") {
			ps.add("set both username and password", "inboxes", i, "auth")
		}
		if inbox.MaxMessages < 0 {
			ps.add("must be 1 or more", "inboxes", i, "max_messages")
		}
	}

	return ps
}

func checkPort(ps *problems, port int, path ...any) bool {
	if port < 1 || port > 65535 {
		ps.add(strconv.Itoa(port)+" isn't a port: use 1 to 65535", path...)
		return false
	}

	return true
}
