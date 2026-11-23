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

// netrcParser builds a netrc from its tokens, one entry at a time.
type netrcParser struct {
	n netrc
	// name is the machine of the entry being read, "" for default.
	name string
	cur  *credential
}

// start commits the entry being read and starts the one of machine name.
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
