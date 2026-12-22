package controllers

import (
	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"
)

type defaultEchoValidator struct {
	validate *validator.Validate
}

func newDefaultEchoValidator() echo.Validator {
	return &defaultEchoValidator{validate: validator.New()}
}

func (v *defaultEchoValidator) Validate(i any) error {
	//nolint:wrapcheck // Preserve validator.ValidationErrors for caller inspection.
	return v.validate.Struct(i)
}
