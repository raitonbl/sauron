package plugin

type State interface {
	Set(string, any) error
	Get(string, any) error
}
