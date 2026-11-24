package http

import (
	"fmt"
	"strings"
)

// netrc holds the credentials of a netrc file: machine, login, password and default are
// read, account is ignored and macdef is skipped.
type netrc struct {
	machines map[string]credential
	fallback *credential
}

type credential struct {
	login, password string
}

type netrcFile struct {
	path string
	netrc
}

func parseNetrcFile(path string, data []byte) (*netrcFile, error) {
	n, err := parseNetrc(string(data))
	if err != nil {
		return nil, err
	}
	return &netrcFile{path: path, netrc: n}, nil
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

func parseNetrc(data string) (netrc, error) {
	p := &netrcParser{n: netrc{machines: map[string]credential{}}}
	s := &netrcScanner{data: strings.ReplaceAll(data, "\r\n", "\n")}
	for tok := s.next(); tok != ""; tok = s.next() {
		switch tok {
		case "default":
			p.start("")
		case "machine", "login", "password", "account", "macdef":
			value := s.next()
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
	return p.n, nil
}

func (n netrc) lookup(host string) (credential, bool) {
	if c, ok := n.machines[host]; ok {
		return c, true
	}
	if n.fallback != nil {
		return *n.fallback, true
	}
	return credential{}, false
}

type netrcParser struct {
	n netrc
	// name is the machine of the entry being read, "" for default.
	name string
	cur  *credential
}

func (p *netrcParser) start(name string) {
	p.commit()
	p.name, p.cur = name, &credential{}
}

func (p *netrcParser) set(tok, value string) {
	switch {
	case tok == "machine":
		p.start(value)
	case p.cur == nil:
	case tok == "login":
		p.cur.login = value
	case tok == "password":
		p.cur.password = value
	}
}

// commit stores the entry being read; the first entry of a machine, and the first
// default, win.
func (p *netrcParser) commit() {
	switch {
	case p.cur == nil:
	case p.name == "":
		if p.n.fallback == nil {
			p.n.fallback = p.cur
		}
	default:
		if _, seen := p.n.machines[p.name]; !seen {
			p.n.machines[p.name] = *p.cur
		}
	}
}

type netrcScanner struct {
	data string
	pos  int
}

// next returns the next whitespace-separated token, or "" at the end.
func (s *netrcScanner) next() string {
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

// skipMacro skips a macro's body, which ends at the first blank line.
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
