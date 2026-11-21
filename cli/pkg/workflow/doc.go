// Package workflow is the contract of the systems a scenario drives: the Repository
// (the one Git host, GitLab or GitHub), the Engine that runs workflows, and the
// GitEngine, an Engine that is the repository's own CI and also starts workflows on
// Git events. It also holds NewState, the in-memory plugin.State of a scenario run in
// process, the Sentence each method implements, the language's tables, and the model
// they read back (statuses, start modes). Built-in providers implement it in process; external
// ones are served over go-plugin through pkg/plugin.
//
// A timeout is never a method parameter: `within` and `once available within` belong
// to the language, not to each sentence. The engine sets the sentence's timeout (from
// the scenario or the CLI configuration) as the deadline of the ctx a method receives,
// and the method waits or keeps checking until ctx is done.
package workflow
