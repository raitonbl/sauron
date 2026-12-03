package http

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const settingsXML = `<?xml version="1.0" encoding="UTF-8"?>
<settings xmlns="http://maven.apache.org/SETTINGS/1.2.0">
  <servers>
    <server><id>releases</id><username>ann</username><password>one</password></server>
    <server><id>env</id><username>${env.NEXUS_USER}</username><password>${env.NEXUS_PASSWORD}</password></server>
    <server><id>encrypted</id><username>ann</username><password>{jSMOWnoPFgsHVpMvz5VrIt5kRbzGpI8u+9EF1iFQyJQ=}</password></server>
    <server><id>anonymous</id><password>one</password></server>
  </servers>
  <mirrors>
  </mirrors>
</settings>`

func settingsWithMirrors(mirrors string) string {
	return "<?xml version=\"1.0\"?><settings><mirrors>" + mirrors + "</mirrors>" +
		"<servers><server><id>nexus</id><username>ann</username><password>one</password></server></servers></settings>"
}

func TestMavenSettingsCredential(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		env     map[string]string
		want    credential
		wantMsg string
	}{
		{name: "a server", id: "releases", want: credential{login: "ann", password: "one"}},
		{name: "expands the environment", id: "env", env: map[string]string{"NEXUS_USER": "bob", "NEXUS_PASSWORD": "two"}, want: credential{login: "bob", password: "two"}},
		{name: "an unset variable", id: "env", env: map[string]string{"NEXUS_USER": "bob"}, wantMsg: "${env.NEXUS_PASSWORD} is not set"},
		{name: "an encrypted password", id: "encrypted", wantMsg: "encrypted password"},
		{name: "a server without a username", id: "anonymous", wantMsg: "has no username"},
		{name: "an unknown server", id: "other", wantMsg: `no <server> "other"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			s, err := parseMavenSettings([]byte(settingsXML))
			require.NoError(t, err)

			// Act
			got, err := s.credential(tt.id)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				assert.NotContains(t, err.Error(), "one")
				assert.NotContains(t, err.Error(), "jSMOWno")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMavenSettingsMirror(t *testing.T) {
	tests := []struct {
		name    string
		mirrors string
		env     map[string]string
		want    mavenMirror
		wantErr error
		wantMsg string
	}{
		{name: "no mirror", wantErr: errNoMirror},
		{name: "a mirror of everything", mirrors: `<mirror><id>nexus</id><mirrorOf>*</mirrorOf><url>https://nexus.local/maven</url></mirror>`, want: mavenMirror{id: "nexus", url: "https://nexus.local/maven"}},
		{name: "a mirror of central", mirrors: `<mirror><id>nexus</id><mirrorOf>central</mirrorOf><url>https://nexus.local/maven</url></mirror>`, want: mavenMirror{id: "nexus", url: "https://nexus.local/maven"}},
		{name: "central among others", mirrors: `<mirror><id>nexus</id><mirrorOf>snapshots,central</mirrorOf><url>https://nexus.local/maven</url></mirror>`, want: mavenMirror{id: "nexus", url: "https://nexus.local/maven"}},
		{name: "everything but central", mirrors: `<mirror><id>nexus</id><mirrorOf>*,!central</mirrorOf><url>https://nexus.local/maven</url></mirror>`, wantErr: errNoMirror},
		{name: "another repository is ignored", mirrors: `<mirror><id>other</id><mirrorOf>snapshots</mirrorOf><url>https://other.local/maven</url></mirror>`, wantErr: errNoMirror},
		{
			name:    "the first mirror that replaces central",
			mirrors: `<mirror><id>other</id><mirrorOf>snapshots</mirrorOf><url>https://other.local</url></mirror><mirror><id>nexus</id><mirrorOf>*</mirrorOf><url>https://nexus.local/maven</url></mirror>`,
			want:    mavenMirror{id: "nexus", url: "https://nexus.local/maven"},
		},
		{name: "expands the environment", mirrors: `<mirror><id>nexus</id><mirrorOf>*</mirrorOf><url>${env.NEXUS_URL}</url></mirror>`, env: map[string]string{"NEXUS_URL": "https://nexus.local/maven"}, want: mavenMirror{id: "nexus", url: "https://nexus.local/maven"}},
		{name: "an unset variable", mirrors: `<mirror><id>nexus</id><mirrorOf>*</mirrorOf><url>${env.NEXUS_URL}</url></mirror>`, wantMsg: "${env.NEXUS_URL} is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			s, err := parseMavenSettings([]byte(settingsWithMirrors(tt.mirrors)))
			require.NoError(t, err)

			// Act
			got, err := s.mirror()

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseMavenSettings(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantMsg string
	}{
		{name: "without a namespace", data: `<settings/>`},
		{name: "malformed", data: `<settings>`, wantMsg: "XML syntax error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := parseMavenSettings([]byte(tt.data))

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
		})
	}
}
