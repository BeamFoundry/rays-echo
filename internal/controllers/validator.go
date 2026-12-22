package controllers

import (
	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays/pkg/core"
)

type defaultEchoValidator struct {
	validate *validator.Validate
}

func (v *defaultEchoValidator) Validate(i any) error {
	//nolint:wrapcheck // Preserve validator.ValidationErrors for caller inspection.
	return v.validate.Struct(i)
}

// DefaultValidatorAutoConfig provides a fallback [echo.Validator] backed by
// go-playground/validator/v10 whenever no other [echo.Validator] (such as
// rays/pkg/i18n.MessageSourceValidator) is registered in the container.
type DefaultValidatorAutoConfig struct {
	Configuration
}

var _, _ = any(&DefaultValidatorAutoConfig{}).(Stereotype)

// DefaultValidator registers the default [echo.Validator] Beam when none is already registered.
func (this *DefaultValidatorAutoConfig) DefaultValidator(
	_ struct {
		ConditionalOnMissingBeam
	},
) echo.Validator {
	return &defaultEchoValidator{validate: validator.New()}
}
