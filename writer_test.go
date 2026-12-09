package gost

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Тесты не требуют БД: проверяются только отказы до постановки в очередь.

func TestSubmitValidation(t *testing.T) {
	w, err := NewWriter(nil, WriterOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close(context.Background())

	cases := []struct {
		name string
		rec  Record
		want error
	}{
		{"без source", Record{}, ErrInvalidSource},
		{"неизвестный source", Record{Source: "x"}, ErrInvalidSource},
		{"без status", Record{Source: SourceLib}, ErrInvalidStatus},
		{"без finished_at", Record{Source: SourceLog, Status: StatusError}, ErrNoFinishedAt},
	}
	for _, c := range cases {
		if err := w.Submit(c.rec); !errors.Is(err, c.want) {
			t.Errorf("%s: получили %v, ожидали %v", c.name, err, c.want)
		}
	}
}

func TestSubmitAfterClose(t *testing.T) {
	w, err := NewWriter(nil, WriterOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	// повторный Close безопасен
	if err := w.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	ok := Record{Source: SourceLib, Status: StatusSuccess, FinishedAt: time.Now()}
	if err := w.Submit(ok); !errors.Is(err, ErrClosed) {
		t.Errorf("получили %v, ожидали ErrClosed", err)
	}
}

func TestMaskLiteralsNotImplemented(t *testing.T) {
	if _, err := NewWriter(nil, WriterOptions{Mask: MaskLiterals}); !errors.Is(err, ErrMaskNotImplemented) {
		t.Errorf("получили %v, ожидали ErrMaskNotImplemented", err)
	}
}
