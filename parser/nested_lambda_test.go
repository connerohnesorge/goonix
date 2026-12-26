package parser

import (
	"testing"
)

func TestParseNestedLambdaLet(t *testing.T) {
	expr, err := ParseString(`x: def: let a = 1; in a`)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(Print(expr))
}
