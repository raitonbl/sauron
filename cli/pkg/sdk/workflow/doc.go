// Package workflow is the common service definition of the CI services Hecate drives:
// the Adapter port and the model it reads back (workflows, jobs, statuses). Built-in
// adapters implement it in process; external ones are served over go-plugin through
// pkg/sdk/plugin.
package workflow
