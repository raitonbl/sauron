package extension

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/plugin-sdk/protocol/extensionpb"
)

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

// toDiagnostics turns what a Factory returned into diagnostics: one per joined error,
// keyed when it is a SettingError.
func toDiagnostics(err error) []*extensionpb.Diagnostic {
	errs := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok { //nolint:errorlint // errors.Join's own shape
		errs = joined.Unwrap()
	}
	out := make([]*extensionpb.Diagnostic, 0, len(errs))
	for _, e := range errs {
		if setting, ok := errors.AsType[*SettingError](e); ok {
			out = append(out, &extensionpb.Diagnostic{Key: setting.Key, Message: setting.Err.Error()})
			continue
		}
		out = append(out, &extensionpb.Diagnostic{Message: e.Error()})
	}
	return out
}
