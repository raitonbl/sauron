// Package lifecycle is what a scenario does on the systems it drives, for any service
// that implements the contract of package service: Undo keeps what the scenario must
// undo once it has run; Runs locates the run its expectations refer to, the one an
// action started or the one the last Git event caused, and implements `using
// workflow`; Worktree implements the repository sentences for any Git host (the
// branch, the merge request, the changes it stages and the one commit it makes), with
// the editors of each ecosystem's manifest file to set a version (npm's package.json,
// Maven's pom.xml, Go's go.mod) and the rules for branch names.
//
// A service implements what only it knows how to do (RunRecorder, RunFinder,
// WorktreeHost), so services differ only in their API.
package lifecycle
