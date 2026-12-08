package wire

import (
	"errors"
	"fmt"
	"slices"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
	"github.com/raitonbl/sauron/plugin-sdk/step"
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

// EncodeResponse is the wire form of resp, the response to req: the changes made
// through req's Values come first, then resp's own. Their values must be placeholders'
// values.
func EncodeResponse(req Request, resp Response) (*extensionpb.OperationResponse, error) {
	out := &extensionpb.OperationResponse{}
	if resp.Error != nil {
		out.Error = resp.Error.Error()
	}
	if mismatch, ok := errors.AsType[*step.MismatchError](resp.Error); ok {
		out.Expected, out.Actual = mismatch.Expected, mismatch.Actual
	}
	for i, c := range slices.Concat(req.Values.changes(), resp.Changes) {
		change := &extensionpb.ValueChange{Key: c.Key}
		switch c.Action {
		case ActionSet:
			v, err := encodeArgument(c.Value)
			if err != nil {
				return nil, fmt.Errorf("wire: change %d (%q): %w", i, c.Key, err)
			}
			change.Value, change.Action = v, extensionpb.ValueChange_ACTION_SET
		case ActionUnset:
			change.Action = extensionpb.ValueChange_ACTION_UNSET
		default:
			return nil, fmt.Errorf("wire: change %d (%q): no action", i, c.Key)
		}
		out.Changes = append(out.Changes, change)
	}
	for i, c := range slices.Concat(req.Files.changes(), resp.FileChanges) {
		change := &extensionpb.FileChange{Name: c.Name}
		switch c.Action {
		case ActionSet:
			change.Path, change.Action = c.Path, extensionpb.FileChange_ACTION_SET
		case ActionUnset:
			change.Action = extensionpb.FileChange_ACTION_UNSET
		default:
			return nil, fmt.Errorf("wire: file change %d (%q): no action", i, c.Name)
		}
		out.FileChanges = append(out.FileChanges, change)
	}
	return out, nil
}

// DecodeResponse is the Response resp carries. A change with no known action fails.
func DecodeResponse(resp *extensionpb.OperationResponse) (Response, error) {
	var out Response
	if resp.GetError() != "" {
		out.Error = errors.New(resp.GetError())
	}
	if resp.GetExpected() != "" || resp.GetActual() != "" {
		out.Error = &step.MismatchError{Expected: resp.GetExpected(), Actual: resp.GetActual(), Err: out.Error}
	}
	for i, c := range resp.GetChanges() {
		change := Change{Key: c.GetKey()}
		switch c.GetAction() {
		case extensionpb.ValueChange_ACTION_SET:
			change.Value, change.Action = decodeArgument(c.GetValue()), ActionSet
		case extensionpb.ValueChange_ACTION_UNSET:
			change.Action = ActionUnset
		default:
			return Response{}, fmt.Errorf("wire: change %d (%q): unknown action %v", i, c.GetKey(), c.GetAction())
		}
		out.Changes = append(out.Changes, change)
	}
	for i, c := range resp.GetFileChanges() {
		change := FileChange{Name: c.GetName()}
		switch c.GetAction() {
		case extensionpb.FileChange_ACTION_SET:
			change.Path, change.Action = c.GetPath(), ActionSet
		case extensionpb.FileChange_ACTION_UNSET:
			change.Action = ActionUnset
		default:
			return Response{}, fmt.Errorf("wire: file change %d (%q): unknown action %v", i, c.GetName(), c.GetAction())
		}
		out.FileChanges = append(out.FileChanges, change)
	}
	return out, nil
}

func encodeInput(in Input) (*extensionpb.Input, error) {
	snapshot := in.Values.Snapshot()
	out := &extensionpb.Input{GitRef: encodeGitRef(in.GitRef), Workflow: encodeWorkflow(in.Workflow), FilesDir: in.Files.Dir()}
	if files := in.Files.Files(); len(files) > 0 {
		out.Files = files
	}
	if len(snapshot) > 0 {
		out.Values = make(map[string]*extensionpb.Argument, len(snapshot))
	}
	for k, v := range snapshot {
		var err error
		if out.Values[k], err = encodeArgument(v); err != nil {
			return nil, fmt.Errorf("wire: value %q: %w", k, err)
		}
	}
	return out, nil
}

func decodeInput(in *extensionpb.Input) Input {
	values := make(map[string]any, len(in.GetValues()))
	for k, v := range in.GetValues() {
		values[k] = decodeArgument(v)
	}
	return Input{
		Values:   NewValues(values),
		GitRef:   decodeGitRef(in.GetGitRef()),
		Workflow: decodeWorkflow(in.GetWorkflow()),
		Files:    NewFiles(in.GetFilesDir(), in.GetFiles()),
	}
}

func encodeGitRef(ref *step.GitRef) *extensionpb.GitRef {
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

func decodeGitRef(ref *extensionpb.GitRef) *step.GitRef {
	if ref == nil {
		return nil
	}
	out := &step.GitRef{Branch: ref.GetBranch(), SHA: ref.GetSha(), Event: step.Event(ref.GetEvent())}
	if mr := ref.GetMergeRequest(); mr != nil {
		out.MergeRequest = step.MergeRequest{ID: mr.GetId(), URL: mr.GetUrl()}
	}
	if ref.GetAt() != nil {
		out.At = ref.GetAt().AsTime()
	}
	return out
}

func encodeWorkflow(w *step.Workflow) *extensionpb.Workflow {
	if w == nil {
		return nil
	}
	return &extensionpb.Workflow{Id: w.ID, Url: w.URL, Iid: w.IID}
}

func decodeWorkflow(w *extensionpb.Workflow) *step.Workflow {
	if w == nil {
		return nil
	}
	return &step.Workflow{ID: w.GetId(), URL: w.GetUrl(), IID: w.GetIid()}
}
