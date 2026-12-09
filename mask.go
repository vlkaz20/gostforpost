package gost

import "errors"

// MaskMode задаёт, как обрабатывать текст SQL перед записью.
// Значения аргументов запроса не сохраняются ни в одном режиме.
type MaskMode int

const (
	// MaskOff — текст пишется как есть.
	MaskOff MaskMode = iota
	// MaskLiterals — строковые и числовые литералы в тексте заменяются на «?».
	// Пока не реализовано: NewWriter вернёт ErrMaskNotImplemented.
	MaskLiterals
)

// ErrMaskNotImplemented возвращается, пока режим MaskLiterals не готов,
// чтобы защита не выглядела включённой, ничего не делая.
var ErrMaskNotImplemented = errors.New("gost: режим MaskLiterals ещё не реализован")

// applyMask изменяет запись согласно режиму. Вызывается из Writer.Submit,
// поэтому действует одинаково для source = lib и source = log.
func applyMask(mode MaskMode, r *Record) {
	switch mode {
	case MaskLiterals:
		// TODO: сканер литералов (пропускать "идентификаторы" и комментарии,
		// обрабатывать '...', E'...', $$...$$) и усечение error_message до первого «:».
	}
}
