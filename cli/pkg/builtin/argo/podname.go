package argo

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// The pod name format a workflow records in this annotation; v2 when it is missing.
const (
	annotationPodNameFormat = "workflows.argoproj.io/pod-name-format"
	podNameV1               = "v1"
	// maxPodNamePrefix keeps a pod name, its prefix, a dash and a hash, within the 253
	// characters of a Kubernetes name.
	maxPodNamePrefix = 253 - 10 - 1
)

// podName is the name of the pod Argo runs node n of wf in, as Argo names it: the
// node's ID in the v1 format; in v2, the workflow and template names and a hash of
// the node's name.
func podName(wf *Workflow, n Node) string {
	if wf.Metadata.Annotations[annotationPodNameFormat] == podNameV1 {
		return n.ID
	}
	name := wf.Metadata.Name
	if n.Name == name {
		return name
	}
	prefix := name
	if !strings.Contains(n.Name, ".inline") {
		prefix = name + "-" + templateName(n)
	}
	if len(prefix) > maxPodNamePrefix {
		prefix = prefix[:maxPodNamePrefix]
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(n.Name))
	return fmt.Sprintf("%s-%d", prefix, h.Sum32())
}
