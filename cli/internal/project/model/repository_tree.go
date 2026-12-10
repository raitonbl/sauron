package model

type Tree struct {
	Commit  string
	Folders []Folder
}

type Folder struct {
	// '/' separated, "" for the repository's root.
	Path             string
	NumberOfFeatures int
	// Whether it holds an index; Name, Description and Tags are its prefill, empty when it cannot be read.
	Index             bool
	Name, Description string
	Tags              []string
	// The index's and the values file's names, "" when it holds none; with two of a pair, the first.
	IndexFile, ValuesFile string
	// What a folder with an index holds, zero without one: the scenarios of its feature files, each outline row as
	// one, a file that cannot be read counting none, and the parameters and custom types its index declares.
	NumberOfScenarios, NumberOfParameters, NumberOfTypes int
}
