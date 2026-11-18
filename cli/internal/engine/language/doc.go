// Package language is the thin Gherkin layer: it parses feature files and compiles each
// scenario (Scenario Outline rows included) into gherkin's pickles. Finding feature
// files, and what a book is, belongs to the orchestrator. The closed vocabulary, core sentences plus those the
// enabled extensions describe, is matched here.
//
// language never imports its parent package engine.
package language
