package repository

import "errors"

// ErrDuplicate indicates unique constraint violation.
var ErrDuplicate = errors.New("duplicate record")
