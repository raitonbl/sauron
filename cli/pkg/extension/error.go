package extension

import "fmt"

// SettingError is a setting a Factory rejects. It reaches Hecate as a diagnostic that
// names the setting; any other error reaches it as a diagnostic without a key. Return
// several with errors.Join.
type SettingError struct {
	// Key is the setting's dotted path, such as "auth.token".
	Key string
	Err error
}

func (e *SettingError) Error() string { return fmt.Sprintf("%s: %v", e.Key, e.Err) }

func (e *SettingError) Unwrap() error { return e.Err }
