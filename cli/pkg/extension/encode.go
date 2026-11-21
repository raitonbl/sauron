package extension

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/delfimarime/hecate/cli/pkg/extension/extensionpb"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// EncodeInput is in's wire form. Its values and configuration must be JSON values.
func EncodeInput(in Input) (*extensionpb.Input, error) {
	values, err := structpb.NewStruct(in.Values)
	if err != nil {
		return nil, fmt.Errorf("extension: encode values: %w", err)
	}
	configuration, err := structpb.NewStruct(in.Configuration)
	if err != nil {
		return nil, fmt.Errorf("extension: encode configuration: %w", err)
	}
	return &extensionpb.Input{Values: values, Configuration: configuration, GitRef: encodeGitRef(in.GitRef)}, nil
}

// DecodeInput is the Input of in's wire form. Values and configuration come back as
// JSON values (numbers as float64), never nil.
func DecodeInput(in *extensionpb.Input) Input {
	return Input{
		Values:        in.GetValues().AsMap(),
		Configuration: in.GetConfiguration().AsMap(),
		GitRef:        decodeGitRef(in.GetGitRef()),
	}
}

func encodeGitRef(ref *plugin.GitRef) *extensionpb.GitRef {
	if ref == nil {
		return nil
	}
	out := &extensionpb.GitRef{Branch: ref.Branch, Sha: ref.SHA, MergeRequest: ref.MergeRequest, Event: string(ref.Event)}
	if !ref.At.IsZero() {
		out.At = timestamppb.New(ref.At)
	}
	return out
}

func decodeGitRef(ref *extensionpb.GitRef) *plugin.GitRef {
	if ref == nil {
		return nil
	}
	out := &plugin.GitRef{Branch: ref.GetBranch(), SHA: ref.GetSha(), MergeRequest: ref.GetMergeRequest(), Event: plugin.Event(ref.GetEvent())}
	if ref.GetAt() != nil {
		out.At = ref.GetAt().AsTime()
	}
	return out
}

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
