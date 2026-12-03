package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

// The SDK turns a returned error into a result with isError set and the error's text as its content.
func tool[In, R, O any](uc appusecase.UseCase[R, O], mask func(string) string, convert func(In) R) mcp.ToolHandlerFor[In, O] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, O, error) {
		out, err := uc.Execute(ctx, convert(in))
		if err != nil {
			var zero O
			return nil, zero, maskedError(mask, err)
		}
		return nil, out, nil
	}
}

// A page drops the event id, which only the web app's event stream reads.
func listTool[In, R, T any](uc appusecase.UseCase[R, *appusecase.Page[T]], mask func(string) string, convert func(In) R) mcp.ToolHandlerFor[In, page[T]] {
	handle := tool(uc, mask, convert)
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, page[T], error) {
		_, out, err := handle(ctx, req, in)
		if err != nil {
			return nil, page[T]{}, err
		}
		return nil, page[T]{Items: out.Items, Total: out.Total}, nil
	}
}

// Answers with text content and no structured content.
func textTool[In, R, O any](uc appusecase.UseCase[R, O], mask func(string) string, convert func(In) R, text func(O) (string, error)) mcp.ToolHandlerFor[In, any] {
	handle := tool(uc, mask, convert)
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		_, out, err := handle(ctx, req, in)
		if err != nil {
			return nil, nil, err
		}
		s, err := text(out)
		if err != nil {
			return nil, nil, maskedError(mask, err)
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}, nil, nil
	}
}

// With the client's progress token, reports how many scenarios have finished after each change of a scenario's state.
// A notification is best effort: a failed one does not end the wait.
func waitTool(uc appusecase.UseCase[executionusecase.WaitExecutionRequest, *executionusecase.WaitExecutionResult], mask func(string) string) mcp.ToolHandlerFor[waitExecutionInput, *executionusecase.Execution] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in waitExecutionInput) (*mcp.CallToolResult, *executionusecase.Execution, error) {
		wait := executionusecase.WaitExecutionRequest{ID: in.ID, Timeout: in.timeout()}
		if token := req.Params.GetProgressToken(); token != nil {
			wait.Progress = func(e executionusecase.Execution) {
				count := e.ScenarioCount
				_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
					ProgressToken: token,
					Progress:      float64(count.Total() - count.Pending - count.Running),
					Total:         float64(count.Total()),
					Message:       string(e.State),
				})
			}
		}
		out, err := uc.Execute(ctx, wait)
		if err != nil {
			return nil, nil, maskedError(mask, err)
		}
		return nil, out, nil
	}
}

// A refusal's text is its JSON, the web API's error body, with its message and detail reasons masked before encoding:
// masking the encoded text would miss a secret holding a character the encoder escapes. Any other error's text is
// masked whole. It repeats rest's masking, which this package may not import.
func maskedError(mask func(string) string, err error) error {
	e, ok := errors.AsType[*appusecase.Error](err)
	if !ok {
		return errors.New(mask(err.Error()))
	}
	masked := *e
	masked.Message = mask(e.Message)
	masked.Detail = slices.Clone(e.Detail)
	for i := range masked.Detail {
		masked.Detail[i].Reason = mask(masked.Detail[i].Reason)
	}
	text, encodeErr := json.Marshal(&masked)
	if encodeErr != nil {
		return errors.New(mask(e.Error()))
	}
	return errors.New(string(text))
}
