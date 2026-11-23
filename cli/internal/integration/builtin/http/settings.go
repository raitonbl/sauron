package http

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/afero"
)

var errNoServer = errors.New("no <server>")

var envReference = regexp.MustCompile(`\$\{env\.([^}]+)\}`)

// settings holds the <server> and <mirror> entries of a Maven settings file, as written:
// ${env.X} is expanded only in the entry that is used, so an entry nobody asks for never
// fails the run.
type settings struct {
	Servers []settingsServer `xml:"servers>server"`
	Mirrors []settingsMirror `xml:"mirrors>mirror"`
}

type settingsServer struct {
	ID       string `xml:"id"`
	Username string `xml:"username"`
	Password string `xml:"password"`
}

type settingsMirror struct {
	ID       string `xml:"id"`
	MirrorOf string `xml:"mirrorOf"`
	URL      string `xml:"url"`
}

// mirror is a repository that replaces Maven Central.
type mirror struct {
	id, url string
}

// settingsFile is the settings file, $MAVEN_SETTINGS or else ~/.m2/settings.xml.
type settingsFile struct {
	path string
	settings
}

func readSettings(fs afero.Fs) (*settingsFile, error) {
	p := os.Getenv("MAVEN_SETTINGS")
	if p == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("maven settings file: %w", err)
		}
		p = filepath.Join(home, ".m2", "settings.xml")
	}
	data, err := afero.ReadFile(fs, p)
	if err != nil {
		return nil, fmt.Errorf("maven settings file %q: %w", p, err)
	}
	s, err := parseSettings(data)
	if err != nil {
		return nil, fmt.Errorf("maven settings file %q: %w", p, err)
	}
	return &settingsFile{path: p, settings: s}, nil
}

func parseSettings(data []byte) (settings, error) {
	var s settings
	if err := xml.Unmarshal(data, &s); err != nil {
		return settings{}, fmt.Errorf("%w", err)
	}
	return s, nil
}

// credential is the login of the <server> with id. It never quotes the password.
func (f *settingsFile) credential(id string) (credential, error) {
	c, err := f.settings.credential(id)
	if err != nil {
		return credential{}, fmt.Errorf("maven settings file %q: %w", f.path, err)
	}
	return c, nil
}

func (s settings) credential(id string) (credential, error) {
	i := slices.IndexFunc(s.Servers, func(v settingsServer) bool { return v.ID == id })
	if i < 0 {
		return credential{}, fmt.Errorf("%w %q", errNoServer, id)
	}
	login, err := expand(s.Servers[i].Username)
	if err != nil {
		return credential{}, fmt.Errorf("<server> %q: %w", id, err)
	}
	password, err := expand(s.Servers[i].Password)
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

// mirror is the first <mirror> of Maven Central: one whose mirrorOf is * or central,
// unless it excludes central with !central.
func (s settings) mirror() (mirror, bool, error) {
	for _, m := range s.Mirrors {
		of := strings.Split(m.MirrorOf, ",")
		for i := range of {
			of[i] = strings.TrimSpace(of[i])
		}
		if slices.Contains(of, "!central") || (!slices.Contains(of, "*") && !slices.Contains(of, "central")) {
			continue
		}
		u, err := expand(m.URL)
		if err != nil {
			return mirror{}, false, fmt.Errorf("<mirror> %q: %w", m.ID, err)
		}
		return mirror{id: m.ID, url: u}, true, nil
	}
	return mirror{}, false, nil
}

// expand replaces each ${env.NAME}; one that is not set is an error, never an empty value.
func expand(value string) (string, error) {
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
