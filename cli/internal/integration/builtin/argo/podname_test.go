package argo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPodName(t *testing.T) {
	long := strings.Repeat("t", 300)
	tests := []struct {
		name   string
		format string
		node   Node
		want   string
	}{
		{name: "v2, a step", node: Node{ID: "ci-x7k2p-1", Name: "ci-x7k2p.build", TemplateName: "build"}, want: "ci-x7k2p-build-1696979478"},
		{name: "v2, a step from a template ref", node: Node{Name: "ci-x7k2p.build", TemplateRef: &TemplateRef{Name: "lib", Template: "compile"}}, want: "ci-x7k2p-compile-1696979478"},
		{name: "v2, an inline template", node: Node{Name: "ci-x7k2p.approve.inline", TemplateName: "x"}, want: "ci-x7k2p-3962405394"},
		{name: "v2, the workflow's own pod", node: Node{Name: "ci-x7k2p"}, want: "ci-x7k2p"},
		{name: "v2, a long prefix", node: Node{Name: "ci-x7k2p.build", TemplateName: long}, want: ("ci-x7k2p-" + long)[:maxPodNamePrefix] + "-1696979478"},
		{name: "v1", format: "v1", node: Node{ID: "ci-x7k2p-1234", Name: "ci-x7k2p.build", TemplateName: "build"}, want: "ci-x7k2p-1234"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := wf("Running")
			if tt.format != "" {
				w.Metadata.Annotations = map[string]string{annotationPodNameFormat: tt.format}
			}

			// Act
			got := podName(w, tt.node)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
