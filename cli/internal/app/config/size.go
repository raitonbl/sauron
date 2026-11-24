package config

import "github.com/delfimarime/sauron/plugin-sdk/step"

type Size int64

func (s *Size) UnmarshalText(text []byte) error {
	v, err := step.ParseSize(string(text))
	if err != nil {
		return err
	}
	*s = Size(v)
	return nil
}
