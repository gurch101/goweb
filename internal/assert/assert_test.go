package assert

import (
	"errors"
	"fmt"
	"testing"
)

type equalString string

func (e equalString) Equal(other equalString) bool {
	return e == other
}

func TestAssertionsPassForExpectedValues(t *testing.T) {
	t.Parallel()

	Equal(t, "got", "got")
	NotEqual(t, "got", "want")
	True(t, true)
	False(t, false)
	Nil(t, []string(nil))
	NotNil(t, []string{})

	sentinel := errors.New("sentinel")
	err := fmt.Errorf("wrapped: %w", sentinel)
	ErrorIs(t, err, sentinel)

	var target interface{ Unwrap() error }
	ErrorAs(t, err, &target)

	MatchesRegexp(t, "order-123", `^order-\d+$`)
}

func TestIsEqualUsesEqualMethod(t *testing.T) {
	t.Parallel()

	var got []string
	var want []string
	True(t, isEqual(got, want))
	True(t, isEqual(equalString("a"), equalString("a")))
	False(t, isEqual(equalString("a"), equalString("b")))
}

func TestIsNil(t *testing.T) {
	t.Parallel()

	var ptr *string
	var fn func()
	True(t, isNil(nil))
	True(t, isNil(ptr))
	True(t, isNil(fn))
	False(t, isNil(""))
}
