// Package workflow is the contract of the systems a scenario drives: the Repository
// (the one Git host, GitLab or GitHub), the Engine that runs workflows, and the
// GitEngine, an Engine that is the repository's own CI and also starts workflows on
// Git events. It also holds NewState, the in-memory plugin.State of a scenario run in
// process, the language's tables, and the model
// they read back (statuses, start modes). Built-in providers implement it in process; external
// ones are served over go-plugin through pkg/plugin.
//
// A method owns its timeout: Hecate binds each sentence to its method and hands it the
// scenario's ctx as it is. A method that waits bounds the ctx with its own timeout
// and waits or keeps checking until that ctx is done.
package workflow
