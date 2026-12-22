package internal_test

import (
	"testing"

	_ "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestMiddlewareInternal(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Rays-Echo/Middleware/Internal Suite")
}
