package config

import "github.com/delfimarime/sauron/plugin-sdk/step"

// Size is a number of bytes, written as text with its unit, such as 1GiB.
type Size int64

func (s *Size) UnmarshalText(text []byte) error {
	v, err := step.ParseSize(string(text))
	if err != nil {
		return err
	}
	*s = Size(v)
	return nil
}
