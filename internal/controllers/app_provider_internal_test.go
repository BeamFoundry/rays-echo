package controllers

import (
	"context"
	"errors"

	"github.com/BeamFoundry/rays-echo/internal/security"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-web-security/pkg/config"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type noopLogging struct {
	Logging
}

func (noopLogging) Debug(_ string, _ ...any) {}

type mockSecurityChain struct {
	Component
	hasSecErr Error
	initErr   Error
}

func (m *mockSecurityChain) HasHttpSecurity(_ string) (bool, Error) {
	if m.hasSecErr != nil {
		return false, m.hasSecErr
	}
	return true, nil
}

func (m *mockSecurityChain) Initialize(_ string, _ SecurityAppHandler) Error {
	return m.initErr
}

var _ = Describe("DefaultEchoAppProvider error propagation", func() {
	newProvider := func(chain SecurityFilterChain, foundry Foundry[*security.EchoSecurityAppHandler]) *DefaultEchoAppProvider {
		props := &EchoServersConfigurationProperties{
			servers: map[string]EchoServerConfiguration{
				"primary": {address: ":0"},
			},
		}
		return &DefaultEchoAppProvider{
			appsConfig:          &EchoAppServerConfig{config: props},
			logger:              noopLogging{},
			echoHttpSecurity:    map[string][]*HttpSecurity{"primary": {nil}},
			filters:             map[string][]EchoPathFilter{},
			securityFilterChain: OptionalOf[SecurityFilterChain](chain),
			securityMiddlewares: foundry,
		}
	}

	It("propagates HasHttpSecurity, Forge, and Initialize errors through PostConstruct", func() {
		p1 := newProvider(&mockSecurityChain{hasSecErr: NewError("SecErr", "has-sec-failed")}, Foundry[*security.EchoSecurityAppHandler]{})
		Expect(p1.PostConstruct()).To(MatchError(ContainSubstring("has-sec-failed")))

		p2 := newProvider(&mockSecurityChain{}, Foundry[*security.EchoSecurityAppHandler]{})
		Expect(p2.PostConstruct()).To(MatchError(ContainSubstring("FoundryError")))

		okFoundry := NewFoundry[*security.EchoSecurityAppHandler](func(_ context.Context) (any, Error) {
			return &security.EchoSecurityAppHandler{}, nil
		})
		p3 := newProvider(&mockSecurityChain{initErr: NewError("InitErr", "init-failed")}, okFoundry)
		Expect(p3.PostConstruct()).To(MatchError(ContainSubstring("init-failed")))

		Expect(matchesError(nil, errors.New("target"))).To(BeFalse())
	})
})
