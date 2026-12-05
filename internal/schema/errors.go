package schema

import "fmt"

type Error struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details,omitempty"`
	Retryable bool           `json:"retryable"`
	ExitCode  int            `json:"-"`
	Changed   bool           `json:"-"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func NewError(exit int, code, message string, retryable bool, details map[string]any) *Error {
	if details == nil {
		details = map[string]any{}
	}
	return &Error{
		Code:      code,
		Message:   message,
		Details:   details,
		Retryable: retryable,
		ExitCode:  exit,
	}
}

func Usage(code, message string, details map[string]any) *Error {
	return NewError(ExitUsage, code, message, false, details)
}

func Validation(code, message string, details map[string]any) *Error {
	return NewError(ExitValidation, code, message, false, details)
}

func Conflict(code, message string, details map[string]any) *Error {
	return NewError(ExitConflict, code, message, true, details)
}

func Operational(code, message string, details map[string]any) *Error {
	return NewError(ExitOperational, code, message, true, details)
}

func Incompatible(code, message string, details map[string]any) *Error {
	return NewError(ExitIncompatible, code, message, false, details)
}

func Internal(message string, err error) *Error {
	details := map[string]any{}
	if err != nil {
		details["cause"] = err.Error()
	}
	return NewError(ExitInternal, "internal_error", message, false, details)
}

func WrapChanged(err *Error, changed bool) *Error {
	if err == nil {
		return nil
	}
	err.Changed = changed
	return err
}

func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		return e
	}
	return Internal(fmt.Sprintf("%v", err), err)
}
