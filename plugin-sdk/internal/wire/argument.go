package wire

import (
	"encoding"
	"fmt"
	"reflect"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/delfimarime/hecate/plugin-sdk/protocol/extensionpb"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// encodeArgument is v's wire form. v is a placeholder's value: a string, an int or
// int64, a float64, a bool, a time.Duration, a time.Time, a Date, a Size, a Table, a
// DocString, an encoding.TextMarshaler such as a Glob or a *regexp.Regexp, sent as its
// text, or a slice of them.
func encodeArgument(v any) (*extensionpb.Argument, error) {
	switch v := v.(type) {
	case string:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Text{Text: v}}, nil
	case int:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Integer{Integer: int64(v)}}, nil
	case int64:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Integer{Integer: v}}, nil
	case float64:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Number{Number: v}}, nil
	case bool:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Boolean{Boolean: v}}, nil
	case time.Duration:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Duration{Duration: durationpb.New(v)}}, nil
	case time.Time:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Timestamp{Timestamp: timestamppb.New(v)}}, nil
	case step.Date:
		date := &extensionpb.Date{Year: int32(v.Year), Month: int32(v.Month), Day: int32(v.Day)}
		return &extensionpb.Argument{Value: &extensionpb.Argument_Date{Date: date}}, nil
	case step.Size:
		return &extensionpb.Argument{Value: &extensionpb.Argument_Size{Size: int64(v)}}, nil
	case step.Table:
		table := &extensionpb.Table{Header: v.Header}
		for _, row := range v.Rows {
			table.Rows = append(table.Rows, &extensionpb.TableRow{Cells: row})
		}
		return &extensionpb.Argument{Value: &extensionpb.Argument_Table{Table: table}}, nil
	case step.DocString:
		doc := &extensionpb.DocString{Content: v.Content, MediaType: v.MediaType}
		return &extensionpb.Argument{Value: &extensionpb.Argument_DocString{DocString: doc}}, nil
	case encoding.TextMarshaler:
		text, err := v.MarshalText()
		if err != nil {
			return nil, fmt.Errorf("wire: a %T: %w", v, err)
		}
		return &extensionpb.Argument{Value: &extensionpb.Argument_Text{Text: string(text)}}, nil
	}
	list := reflect.ValueOf(v)
	if list.Kind() != reflect.Slice {
		return nil, fmt.Errorf("wire: a %T is not a placeholder's value", v)
	}
	out := &extensionpb.ArgumentList{}
	for i := range list.Len() {
		item, err := encodeArgument(list.Index(i).Interface())
		if err != nil {
			return nil, err
		}
		out.Values = append(out.Values, item)
	}
	return &extensionpb.Argument{Value: &extensionpb.Argument_List{List: out}}, nil
}

// decodeArgument is the value arg carries: an int64 for an integer, a []any for a list,
// and otherwise the type encodeArgument takes.
func decodeArgument(arg *extensionpb.Argument) any {
	switch v := arg.GetValue().(type) {
	case *extensionpb.Argument_Text:
		return v.Text
	case *extensionpb.Argument_Integer:
		return v.Integer
	case *extensionpb.Argument_Number:
		return v.Number
	case *extensionpb.Argument_Boolean:
		return v.Boolean
	case *extensionpb.Argument_Duration:
		return v.Duration.AsDuration()
	case *extensionpb.Argument_Timestamp:
		return v.Timestamp.AsTime()
	case *extensionpb.Argument_Date:
		return step.Date{Year: int(v.Date.GetYear()), Month: time.Month(v.Date.GetMonth()), Day: int(v.Date.GetDay())}
	case *extensionpb.Argument_Size:
		return step.Size(v.Size)
	case *extensionpb.Argument_List:
		out := make([]any, 0, len(v.List.GetValues()))
		for _, item := range v.List.GetValues() {
			out = append(out, decodeArgument(item))
		}
		return out
	case *extensionpb.Argument_Table:
		out := step.Table{Header: v.Table.GetHeader()}
		for _, row := range v.Table.GetRows() {
			out.Rows = append(out.Rows, row.GetCells())
		}
		return out
	case *extensionpb.Argument_DocString:
		return step.DocString{Content: v.DocString.GetContent(), MediaType: v.DocString.GetMediaType()}
	default:
		return nil
	}
}
