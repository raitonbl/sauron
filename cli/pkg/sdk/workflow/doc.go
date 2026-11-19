// Package workflow is the common service definition of the CI services Hecate drives:
// the GitAPI and WorkflowAPI ports, the Sentence each method implements, and the model
// they read back (workflows, jobs, statuses). Built-in
// adapters implement it in process; external ones are served over go-plugin through
// pkg/sdk/plugin.
//
// A timeout is never a method parameter: `within` and `once available within` belong
// to the language, not to each sentence. The engine sets the sentence's timeout (from
// the scenario or the CLI configuration) as the deadline of the ctx a method receives,
// and the method waits or keeps checking until ctx is done.
package workflow
