package service

import "errors"

// ErrTripNotFound は指定の便が存在しない。
var ErrTripNotFound = errors.New("bus trip not found")
