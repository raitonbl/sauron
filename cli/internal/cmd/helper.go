package cmd

func ran(err error) error {
	if err == nil {
		return nil
	}
	return ranError{err}
}
