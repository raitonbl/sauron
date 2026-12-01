package http

import (
	"fmt"
	"strings"
)

// The credentials of a netrc file: machine, login, password and default are read, account is
// ignored and macdef is skipped.
type netrc struct {
	machines     map[string]credential
	defaultEntry *credential
}

type credential struct {
	login, password string
}

type netrcFile struct {
	path string
	netrc
}

func (f *netrcFile) credential(host string) (credential, error) {
	c, ok := f.lookup(host)
	if !ok {
		return credential{}, fmt.Errorf("netrc file %q has no machine %q", f.path, host)
	}
	if c.login == "" {
		return credential{}, fmt.Errorf("netrc file %q: machine %q has no login", f.path, host)
	}
	return c, nil
}

func (n netrc) lookup(host string) (credential, bool) {
	if c, ok := n.machines[host]; ok {
		return c, true
	}
	if n.defaultEntry != nil {
		return *n.defaultEntry, true
	}
	return credential{}, false
}

type netrcParser struct {
	parsed netrc
	// "" for the default entry.
	machine string
	current *credential
}

func (p *netrcParser) start(name string) {
	p.commit()
	p.machine, p.current = name, &credential{}
}

func (p *netrcParser) set(tok, value string) {
	switch {
	case tok == "machine":
		p.start(value)
	case p.current == nil:
	case tok == "login":
		p.current.login = value
	case tok == "password":
		p.current.password = value
	}
}

// The first entry of a machine, and the first default, win.
func (p *netrcParser) commit() {
	switch {
	case p.current == nil:
	case p.machine == "":
		if p.parsed.defaultEntry == nil {
			p.parsed.defaultEntry = p.current
		}
	default:
		if _, seen := p.parsed.machines[p.machine]; !seen {
			p.parsed.machines[p.machine] = *p.current
		}
	}
}

type netrcScanner struct {
	data string
	pos  int
}

// "" at the end.
func (s *netrcScanner) nextToken() string {
	rest := s.data[s.pos:]
	trimmed := strings.TrimLeft(rest, " \t\n")
	start := s.pos + len(rest) - len(trimmed)
	end := strings.IndexAny(trimmed, " \t\n")
	if end < 0 {
		end = len(trimmed)
	}
	s.pos = start + end
	return trimmed[:end]
}

// Skips a macro's body, which ends at the first blank line.
func (s *netrcScanner) skipMacro() {
	nl := strings.IndexByte(s.data[s.pos:], '\n')
	if nl < 0 {
		s.pos = len(s.data)
		return
	}
	s.pos += nl
	end := strings.Index(s.data[s.pos:], "\n\n")
	if end < 0 {
		s.pos = len(s.data)
		return
	}
	s.pos += end + 2
}

func parseNetrcFile(path string, data []byte) (*netrcFile, error) {
	n, err := parseNetrc(string(data))
	if err != nil {
		return nil, err
	}
	return &netrcFile{path: path, netrc: n}, nil
}

func parseNetrc(data string) (netrc, error) {
	p := &netrcParser{parsed: netrc{machines: map[string]credential{}}}
	s := &netrcScanner{data: strings.ReplaceAll(data, "\r\n", "\n")}
	for tok := s.nextToken(); tok != ""; tok = s.nextToken() {
		switch tok {
		case "default":
			p.start("")
		case "machine", "login", "password", "account", "macdef":
			value := s.nextToken()
			if value == "" {
				return netrc{}, fmt.Errorf("netrc: %q needs a value", tok)
			}
			if tok == "macdef" {
				s.skipMacro()
				continue
			}
			p.set(tok, value)
		}
	}
	p.commit()
	return p.parsed, nil
}
