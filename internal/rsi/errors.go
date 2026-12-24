package rsi

import "errors"

// ErrNotFound indica lição inexistente ou já revisada.
var ErrNotFound = errors.New("rsi: lição não encontrada")
