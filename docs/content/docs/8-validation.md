---
title: "Validation & i18n"
weight: 8
---

# Request Validation & `rays/pkg/i18n`

## Default Validator Fallback

Out of the box, whenever no explicit `echo.Validator` is resolved for a server or `"primary"`, `EchoAppServerConfig.resolveValidator` creates a server-local fallback `echo.Validator` backed by `github.com/go-playground/validator/v10`. You can call `c.Validate(&payload)` in any controller immediately without manual setup.

Because this fallback is constructed per server inside `resolveValidator` rather than registered as a container Beam, it is not available for dependency injection — and registering a custom `echo.Validator` on a secondary server (`EchoServer`) does not disable the fallback on `"primary"`.

## Integrating `rays/pkg/i18n.MessageSourceValidator`

Because `rays/pkg/i18n.MessageSourceValidator` implements `Validate(data any) error`, it natively satisfies Echo v5's `echo.Validator` interface. Registering it as a Beam automatically takes precedence over the server-local fallback and wires it onto all Echo servers:

```go
type LocaleConfiguration struct {
	Configuration
	holder    *ThreadLocaleContextHolder
	source    *DefaultMessageSource
	validator *DefaultMessageSourceValidator
}

func (this LocaleConfiguration) New() *LocaleConfiguration {
	this.holder = ThreadLocaleContextHolder{}.New(Locales.EN)
	this.source = DefaultMessageSource{}.New(Locales.EN)
	this.validator = DefaultMessageSourceValidator{}.New(this.holder, this.source)
	return &this
}

func (this *LocaleConfiguration) PostConstruct() Error {
	if err := this.source.DefaultMessageBundle().LoadValidationTranslation(ValidationTranslations.EN); err != nil {
		return NewErrorFrom(err)
	}
	return nil
}

func (this *LocaleConfiguration) MessageSourceValidator() *DefaultMessageSourceValidator {
	return this.validator
}

var _, _ = any(&LocaleConfiguration{}).(Stereotype)
```

In controllers, call `c.Validate(&dto)` and translate errors with `msv.TranslateValidationErrors(validationErrors)` for the active locale. `rays-web-security`'s `FormLoginFilter` also uses this validator automatically via `EchoSecurityHandler.BindBody`.

## Precedence

1. Explicit `config.Validator` set inside an `EchoConfig` customizer.
2. Per-server `echo.Validator` Beam annotated with `EchoServer` (`Name:"<server>"`).
3. Global `echo.Validator` Beam (e.g., `MessageSourceValidator`), inherited by secondary servers.
4. Server-local `go-playground/validator/v10` fallback created by `EchoAppServerConfig.resolveValidator`.
