package httpx

import (
	"encoding"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

var textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()

// WriteRequest renders an error oapi-codegen's strict handler raises before the handler runs: a body
// it could not decode is the caller's, a 422 naming the field, never the catch-all 500.
func (x *Errors) WriteRequest(w http.ResponseWriter, r *http.Request, err error) {
	if _, unhandled := x.Resolve(err); unhandled {
		err = Validation(bodyFieldError(err))
	}
	x.Write(w, r, err)
}

// bodyFieldError is the field error a body decode failure stands for.
func bodyFieldError(err error) FieldError {
	if te, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		loc := []any{"body"}
		if te.Field != "" {
			for _, f := range strings.Split(te.Field, ".") {
				loc = append(loc, f)
			}
		}
		return typeMismatch(te, loc)
	}
	if se, ok := errors.AsType[*json.SyntaxError](err); ok {
		return FieldError{
			Type: "json_invalid", Loc: []any{"body", max(se.Offset-1, 0)}, Msg: "JSON decode error",
			Ctx: wirejson.Object{{Key: "error", Value: se.Error()}},
		}
	}
	switch {
	case errors.Is(err, io.ErrUnexpectedEOF):
		return FieldError{
			Type: "json_invalid", Loc: []any{"body"}, Msg: "JSON decode error",
			Ctx: wirejson.Object{{Key: "error", Value: "unexpected end of JSON input"}},
		}
	case errors.Is(err, io.EOF):
		return Missing("body")
	}
	msg := err.Error()
	if inner := errors.Unwrap(err); inner != nil {
		msg = inner.Error()
	}
	return ValueError(msg, "body")
}

func typeMismatch(te *json.UnmarshalTypeError, loc []any) FieldError {
	t := te.Type
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return ValueError(te.Error(), loc...)
	}
	if reflect.PointerTo(t).Implements(textUnmarshaler) {
		return StringType(loc...)
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		number, isNumber := strings.CutPrefix(te.Value, "number ")
		switch {
		case isNumber && strings.ContainsAny(number, ".eE"):
			return IntFromFloat(loc...)
		case isNumber:
			return FieldError{Type: "int_out_of_range", Loc: loc, Msg: "Input should be an integer that fits in 64 bits"}
		}
		return IntType(loc...)
	case reflect.Float32, reflect.Float64:
		return FloatType(loc...)
	case reflect.String:
		return StringType(loc...)
	case reflect.Bool:
		return BoolType(loc...)
	case reflect.Slice, reflect.Array:
		return ListType(loc...)
	case reflect.Map:
		return DictType(loc...)
	case reflect.Struct:
		return ModelAttributesType(loc...)
	}
	return ValueError(te.Error(), loc...)
}

// storageRefusal is a database refusal of text the caller sent: Postgres stores no NUL character and
// no value longer than its column.
func storageRefusal(state string) (FieldError, bool) {
	switch state {
	case "22021", "22P05":
		return FieldError{Type: "string_nul", Loc: []any{"body"}, Msg: "Text should not contain a NUL character (\\u0000)"}, true
	case "22001":
		return FieldError{Type: "string_too_long", Loc: []any{"body"}, Msg: "A value is too long for the field that stores it"}, true
	}
	return FieldError{}, false
}
