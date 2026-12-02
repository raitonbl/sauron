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
}
