package mcp

type Config struct {
	Name, Version string
	Mask          func(string) string
}
