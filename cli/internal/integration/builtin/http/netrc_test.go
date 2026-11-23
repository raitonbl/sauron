package http

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseNetrc(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		host    string
		want    credential
		wantOK  bool
		wantErr string
	}{
		{
			name:   "finds the machine",
			data:   "machine a.local login ann password one\nmachine b.local login bob password two\n",
			host:   "b.local",
			want:   credential{login: "bob", password: "two"},
			wantOK: true,
		},
		{
			name:   "reads tokens across lines",
			data:   "machine a.local\n\tlogin ann\n\tpassword one\n",
			host:   "a.local",
			want:   credential{login: "ann", password: "one"},
			wantOK: true,
		},
		{
			name:   "keeps the first entry of a machine",
			data:   "machine a.local login ann password one\nmachine a.local login bob password two\n",
			host:   "a.local",
			want:   credential{login: "ann", password: "one"},
			wantOK: true,
		},
		{
			name:   "falls back to default",
			data:   "machine a.local login ann password one\ndefault login anon password guest\n",
			host:   "c.local",
			want:   credential{login: "anon", password: "guest"},
			wantOK: true,
		},
		{
			name:   "ignores account",
			data:   "machine a.local login ann account acme password one",
			host:   "a.local",
			want:   credential{login: "ann", password: "one"},
			wantOK: true,
		},
		{
			name:   "skips a macdef up to the blank line",
			data:   "macdef init\ncd /pub\nmachine fake.local login no password no\n\nmachine a.local login ann password one\n",
			host:   "a.local",
			want:   credential{login: "ann", password: "one"},
			wantOK: true,
		},
		{
			name: "a macdef hides the machines it holds",
			data: "macdef init\nmachine fake.local login no password no\n\nmachine a.local login ann password one\n",
			host: "fake.local",
		},
		{
			name:   "reads CRLF line ends",
			data:   "macdef init\r\nput x\r\n\r\nmachine a.local login ann password one\r\n",
			host:   "a.local",
			want:   credential{login: "ann", password: "one"},
			wantOK: true,
		},
		{
			name: "no machine and no default",
			data: "machine a.local login ann password one\n",
			host: "c.local",
		},
		{
			name:    "a machine without a name",
			data:    "machine",
			wantErr: `netrc: "machine" needs a value`,
		},
		{
			name:    "a login without a value",
			data:    "machine a.local login",
			wantErr: `netrc: "login" needs a value`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			data := tt.data

			// Act
			n, err := parseNetrc(data)

			// Assert
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			got, ok := n.lookup(tt.host)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
