package internal_test

import (
	_ "github.com/BeamFoundry/rays"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type sampleMwSettings struct {
	name string
}

type sampleMwConfig struct {
	sample sampleMwSettings
}

type unannotatedParent struct {
	Component
}

type secondaryParent struct {
	Component
	Server `Name:"secondary"`
}

type unknownServerParent struct {
	Component
	Server `Name:"unknown"`
}

type addressOnlyServerParent struct {
	Component
	Server `Name:"addressOnly"`
}

type dynamicServerParent struct {
	server string
}

func (p *dynamicServerParent) ServerName() string {
	return p.server
}

var _ = Describe("EchoMwConfig", func() {
	It("resolves primary, named server, and fallback configurations", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"sample": map[string]any{"name": "from-primary"},
				},
				"secondary": map[string]any{
					"sample": map[string]any{"name": "from-secondary"},
				},
				"addressOnly": map[string]any{
					"address": ":1324",
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		_, _ = any(&EchoMwConfig[sampleMwConfig]{}).(Stereotype)
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		cfg := GetBeamScopedInstance[*EchoMwConfig[sampleMwConfig]]()
		Expect(cfg.GetConfig(&unannotatedParent{}).sample.name).To(Equal("from-primary"))
		Expect(cfg.GetConfig(&secondaryParent{}).sample.name).To(Equal("from-secondary"))
		Expect(cfg.GetConfig(&unknownServerParent{}).sample.name).To(Equal("from-primary"))
		Expect(cfg.GetConfig(&addressOnlyServerParent{}).sample.name).To(Equal("from-primary"))
		Expect(cfg.GetConfig(&dynamicServerParent{server: "secondary"}).sample.name).To(Equal("from-secondary"))
		Expect(cfg.GetConfig(&dynamicServerParent{server: ""}).sample.name).To(Equal("from-primary"))
	})
})
