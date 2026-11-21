package plugin

import "github.com/cucumber/godog"

type Registry interface {
	BindTo(*godog.ScenarioContext) error
}
