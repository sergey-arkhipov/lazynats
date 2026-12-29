package format // замените на имя своего пакета

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestYAMLToJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string // подстрока ошибки, пусто — ошибки нет
	}{
		// объекты и массивы
		{name: "object", input: "name: test\ncount: 2", want: `{"count":2,"name":"test"}`},
		{name: "nested", input: "a:\n  b:\n    - 1\n    - c: true", want: `{"a":{"b":[1,{"c":true}]}}`},
		{name: "array", input: "- a\n- b", want: `["a","b"]`},
		{name: "json input is compacted", input: `{ "b": 1, "a": [ 2 ] }`, want: `{"a":[2],"b":1}`},
		{name: "empty object", input: "{}", want: `{}`},
		{name: "empty array", input: "[]", want: `[]`},
		{name: "null value", input: "a:", want: `{"a":null}`},
		{name: "html chars are not escaped", input: `a: "<b>&</b>"`, want: `{"a":"<b>&</b>"}`},
		{name: "unicode", input: "a: привет", want: `{"a":"привет"}`},
		{name: "date becomes timestamp", input: "d: 2024-01-02", want: `{"d":"2024-01-02T00:00:00Z"}`},

		// скаляры возвращаются без изменений
		{name: "plain string", input: "hello world", want: "hello world"},
		{name: "quoted string keeps quotes", input: `"hello"`, want: `"hello"`},
		{name: "number", input: "42", want: "42"},
		{name: "bool", input: "true", want: "true"},
		{name: "null", input: "null", want: "null"},
		{name: "empty string", input: "", want: ""},
		{name: "spaces are preserved", input: "  text  ", want: "  text  "},

		// ошибки
		{name: "invalid yaml", input: "a: [1, 2", wantErr: "invalid value"},
		{name: "duplicate key", input: "a: 1\na: 2", wantErr: "invalid value"},
		{name: "non-string key", input: "1: a", want: `{"1":"a"}`},
		{name: "NaN", input: "a: .nan", wantErr: "cannot convert to JSON"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := YAMLToJSON(tt.input)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.Empty(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
