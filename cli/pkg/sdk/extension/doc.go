// Package extension is the contract of the extensions that extend the vocabulary with
// side-effect checks: an image pushed, a package published, an analysis recorded.
// Built-in extensions implement it in process; external ones are served over go-plugin
// through pkg/sdk/plugin.
package extension
