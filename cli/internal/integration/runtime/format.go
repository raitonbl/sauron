package runtime

import (
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// Format writes a placeholder's value, as step.Value takes it, in the notation, so that
// it converts back to the same value where a parameter of its type expects it. A list
// is written with its items separated by commas.
func Format(v any) (string, error) {
	v, err := step.Value(v)
	if err != nil {
		return "", err
	}
	switch x := v.(type) {
	case string:
		return x, nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case bool:
		return strconv.FormatBool(x), nil
	case time.Duration:
		return x.String(), nil
	case time.Time:
		return x.Format(time.RFC3339Nano), nil
	case step.Date:
		return x.String(), nil
	case step.Size:
		return strconv.FormatInt(int64(x), 10) + "B", nil
	}
	rv := reflect.ValueOf(v)
	items := make([]string, rv.Len())
	for i := range items {
		if items[i], err = Format(rv.Index(i).Interface()); err != nil {
			return "", err
		}
	}
	return strings.Join(items, ", "), nil
}
