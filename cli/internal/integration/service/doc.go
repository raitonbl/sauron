// Package service is the contract of the systems a scenario drives: the Repository
// (the one Git host, GitLab or GitHub), the Engine that runs workflows, and the
// GitEngine, an Engine that is the repository's own CI and also starts workflows on
// Git events, and the State roles each of them sees. It also holds the language's tables,
// and the model they read back (statuses, start modes). Built-in providers implement it
// in process. Its subpackages are the building blocks of a provider: lifecycle (undo,
// runs, worktree, manifests) and expect.
//
// A method owns its timeout: Sauron binds each sentence to its method and hands it the
// scenario's ctx as it is. A method that waits bounds the ctx with its own timeout
// and waits or keeps checking until that ctx is done.
package service
