package internal_test

import (
	"testing"

	_ "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSessionsInternal(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Rays-Echo/Sessions/Internal Suite")
}
