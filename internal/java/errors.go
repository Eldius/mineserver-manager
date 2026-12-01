package java

import "errors"

var (
	// ErrJavaInstallFailed is returned when java installation fails
	ErrJavaInstallFailed = errors.New("java installation failed")
)
