package http

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

var (
	errNoServer = errors.New("no <server>")
	errNoMirror = errors.New("no <mirror> of Maven Central")
)

var envReference = regexp.MustCompile(`\$\{env\.([^}]+)\}`)

// The <server> and <mirror> entries of a Maven settings file, as written: ${env.X} is expanded only
// in the entry that is used, so an entry nobody asks for never fails the run.
type mavenSettings struct {
	Servers []mavenSettingsServer `xml:"servers>server"`
	Mirrors []mavenSettingsMirror `xml:"mirrors>mirror"`
}

type mavenSettingsServer struct {
	ID       string `xml:"id"`
	Username string `xml:"username"`
	Password string `xml:"password"`
}

type mavenSettingsMirror struct {
	ID       string `xml:"id"`
	MirrorOf string `xml:"mirrorOf"`
	URL      string `xml:"url"`
}

type mavenMirror struct {
	id, url string
}

type mavenSettingsFile struct {
	path string
	mavenSettings
}

// Its errors never quote the password.
func (f *mavenSettingsFile) credential(id string) (credential, error) {
	c, err := f.mavenSettings.credential(id)
	if err != nil {
		return credential{}, fmt.Errorf("maven settings file %q: %w", f.path, err)
	}
	return c, nil
}

func (s mavenSettings) credential(id string) (credential, error) {
	i := slices.IndexFunc(s.Servers, func(v mavenSettingsServer) bool { return v.ID == id })
	if i < 0 {
		return credential{}, fmt.Errorf("%w %q", errNoServer, id)
	}
	login, err := s.expandEnv(s.Servers[i].Username)
	if err != nil {
		return credential{}, fmt.Errorf("<server> %q: %w", id, err)
	}
	password, err := s.expandEnv(s.Servers[i].Password)
	if err != nil {
		return credential{}, fmt.Errorf("<server> %q: %w", id, err)
	}
	switch {
	case login == "":
		return credential{}, fmt.Errorf("<server> %q has no username", id)
	case strings.HasPrefix(password, "{") && strings.HasSuffix(password, "}"):
		return credential{}, fmt.Errorf("<server> %q: encrypted password: set it in clear text or as ${env.NAME}", id)
	}
	return credential{login: login, password: password}, nil
}

// Returns the first <mirror> of Maven Central: one whose mirrorOf is * or central, unless it
// excludes central with !central; errNoMirror when there is none.
func (s mavenSettings) mirror() (mavenMirror, error) {
	for _, m := range s.Mirrors {
		of := strings.Split(m.MirrorOf, ",")
		for i := range of {
			of[i] = strings.TrimSpace(of[i])
		}
		if slices.Contains(of, "!central") || (!slices.Contains(of, "*") && !slices.Contains(of, "central")) {
			continue
		}
		u, err := s.expandEnv(m.URL)
		if err != nil {
			return mavenMirror{}, fmt.Errorf("<mirror> %q: %w", m.ID, err)
		}
		return mavenMirror{id: m.ID, url: u}, nil
	}
	return mavenMirror{}, errNoMirror
}

// Replaces each ${env.NAME}; one that is not set is an error, never an empty value.
func (s mavenSettings) expandEnv(value string) (string, error) {
	var err error
	out := envReference.ReplaceAllStringFunc(value, func(ref string) string {
		name := envReference.FindStringSubmatch(ref)[1]
		v, ok := os.LookupEnv(name)
		if !ok {
			err = errors.Join(err, fmt.Errorf("${env.%s} is not set", name))
		}
		return v
	})
	return out, err
}

func parseMavenSettingsFile(path string, data []byte) (*mavenSettingsFile, error) {
	s, err := parseMavenSettings(data)
	if err != nil {
		return nil, err
	}
	return &mavenSettingsFile{path: path, mavenSettings: s}, nil
}

func parseMavenSettings(data []byte) (mavenSettings, error) {
	var s mavenSettings
	if err := xml.Unmarshal(data, &s); err != nil {
		return mavenSettings{}, err //nolint:wrapcheck // readHostFile names the file
	}
	return s, nil
}
