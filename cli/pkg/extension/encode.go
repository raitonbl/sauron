package extension

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/delfimarime/hecate/cli/pkg/extension/extensionpb"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// EncodeRequest is req's wire form; Method is not part of it, it is the path the
// request is sent to. Its values and arguments must be placeholders' values.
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

// DecodeRequest is the Request that req, sent to method, carries. Its values and
// arguments come back as decodeArgument gives them, and its Values are never nil.
func DecodeRequest(method string, req *extensionpb.OperationRequest) Request {
	out := Request{Input: decodeInput(req.GetInput()), Method: method}
	for _, arg := range req.GetArguments() {
		out.Arguments = append(out.Arguments, decodeArgument(arg))
	}
	return out
}

// EncodeResponse is resp's wire form. The values of its changes must be placeholders'
// values.
func EncodeResponse(resp Response) (*extensionpb.OperationResponse, error) {
	out := &extensionpb.OperationResponse{}
	if resp.Error != nil {
		out.Error = resp.Error.Error()
	}
	for i, c := range resp.Changes {
		change := &extensionpb.ValueChange{Key: c.Key}
		switch c.Action {
		case ActionSet:
			v, err := encodeArgument(c.Value)
			if err != nil {
				return nil, fmt.Errorf("extension: change %d (%q): %w", i, c.Key, err)
			}
			change.Value, change.Action = v, extensionpb.ValueChange_ACTION_SET
		case ActionUnset:
			change.Action = extensionpb.ValueChange_ACTION_UNSET
		default:
			return nil, fmt.Errorf("extension: change %d (%q): no action", i, c.Key)
		}
		out.Changes = append(out.Changes, change)
	}
	return out, nil
}

// DecodeResponse is the Response resp carries. A change with no known action fails.
func DecodeResponse(resp *extensionpb.OperationResponse) (Response, error) {
	var out Response
	if resp.GetError() != "" {
		out.Error = errors.New(resp.GetError())
	}
	for i, c := range resp.GetChanges() {
		change := Change{Key: c.GetKey()}
		switch c.GetAction() {
		case extensionpb.ValueChange_ACTION_SET:
			change.Value, change.Action = decodeArgument(c.GetValue()), ActionSet
		case extensionpb.ValueChange_ACTION_UNSET:
			change.Action = ActionUnset
		default:
			return Response{}, fmt.Errorf("extension: change %d (%q): unknown action %v", i, c.GetKey(), c.GetAction())
		}
		out.Changes = append(out.Changes, change)
	}
	return out, nil
}

func encodeInput(in Input) (*extensionpb.Input, error) {
	snapshot, err := in.Values.Snapshot()
	if err != nil {
		return nil, err
	}
	out := &extensionpb.Input{GitRef: encodeGitRef(in.GitRef), Workflow: encodeWorkflow(in.Workflow)}
	if len(snapshot) > 0 {
		out.Values = make(map[string]*extensionpb.Argument, len(snapshot))
	}
	for k, v := range snapshot {
		if out.Values[k], err = encodeArgument(v); err != nil {
			return nil, fmt.Errorf("extension: value %q: %w", k, err)
		}
	}
	return out, nil
}

func decodeInput(in *extensionpb.Input) Input {
	values := make(map[string]any, len(in.GetValues()))
	for k, v := range in.GetValues() {
		values[k] = decodeArgument(v)
	}
	return Input{Values: NewValues(values), GitRef: decodeGitRef(in.GetGitRef()), Workflow: decodeWorkflow(in.GetWorkflow())}
}

func encodeGitRef(ref *plugin.GitRef) *extensionpb.GitRef {
	if ref == nil {
		return nil
	}
	out := &extensionpb.GitRef{Branch: ref.Branch, Sha: ref.SHA, Event: string(ref.Event)}
	if mr := ref.MergeRequest; mr.ID != 0 {
		out.MergeRequest = &extensionpb.MergeRequest{Id: mr.ID, Url: mr.URL}
	}
	if !ref.At.IsZero() {
		out.At = timestamppb.New(ref.At)
	}
	return out
}

func decodeGitRef(ref *extensionpb.GitRef) *plugin.GitRef {
	if ref == nil {
		return nil
	}
	out := &plugin.GitRef{Branch: ref.GetBranch(), SHA: ref.GetSha(), Event: plugin.Event(ref.GetEvent())}
	if mr := ref.GetMergeRequest(); mr != nil {
		out.MergeRequest = plugin.MergeRequest{ID: mr.GetId(), URL: mr.GetUrl()}
	}
	if ref.GetAt() != nil {
		out.At = ref.GetAt().AsTime()
	}
	return out
}

func encodeWorkflow(w *plugin.Workflow) *extensionpb.Workflow {
	if w == nil {
		return nil
	}
	return &extensionpb.Workflow{Id: w.ID, Url: w.URL}
}

func decodeWorkflow(w *extensionpb.Workflow) *plugin.Workflow {
	if w == nil {
		return nil
	}
	return &plugin.Workflow{ID: w.GetId(), URL: w.GetUrl()}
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
