package extension

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/delfimarime/hecate/cli/pkg/extension/extensionpb"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// EncodeRequest is req's wire form; Method is not part of it, it is the path the
// request is sent to. Its values and configuration must be JSON values, and its
// arguments placeholders' values.
func EncodeRequest(req Request) (*extensionpb.OperationRequest, error) {
	input, err := encodeInput(req.Input)
	if err != nil {
		return nil, err
	}
	out := &extensionpb.OperationRequest{Input: input}
	for i, v := range req.Arguments {
		arg, err := encodeArgument(v)
		if err != nil {
			return nil, fmt.Errorf("argument %d: %w", i, err)
		}
		out.Arguments = append(out.Arguments, arg)
	}
	return out, nil
}

// DecodeRequest is the Request that req, sent to method, carries. Its values come back
// as JSON values (numbers as float64), and its arguments as decodeArgument gives them;
// maps are never nil.
func DecodeRequest(method string, req *extensionpb.OperationRequest) Request {
	out := Request{Input: decodeInput(req.GetInput()), Method: method}
	for _, arg := range req.GetArguments() {
		out.Arguments = append(out.Arguments, decodeArgument(arg))
	}
	return out
}

// EncodeResponse is resp's wire form. Its values and configuration must be JSON values.
func EncodeResponse(resp Response) (*extensionpb.OperationResponse, error) {
	input, err := encodeInput(resp.Input)
	if err != nil {
		return nil, err
	}
	out := &extensionpb.OperationResponse{Input: input}
	if resp.Error != nil {
		out.Error = resp.Error.Error()
	}
	return out, nil
}

// DecodeResponse is the Response resp carries.
func DecodeResponse(resp *extensionpb.OperationResponse) Response {
	out := Response{Input: decodeInput(resp.GetInput())}
	if resp.GetError() != "" {
		out.Error = errors.New(resp.GetError())
	}
	return out
}

func encodeInput(in Input) (*extensionpb.Input, error) {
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

func decodeInput(in *extensionpb.Input) Input {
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
