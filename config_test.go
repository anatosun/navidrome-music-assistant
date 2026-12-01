package main

import (
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

func withConfig(values map[string]string) {
	for k, v := range values {
		pdk.PDKMock.On("GetConfig", k).Return(v, true)
	}
	pdk.PDKMock.On("GetConfig", mock.Anything).Return("", false)
}

var _ = Describe("loadConfig", func() {
	It("requires the Music Assistant URL and token", func() {
		withConfig(map[string]string{"url": "https://ma.example"})
		_, err := loadConfig()
		Expect(err).To(MatchError(ContainSubstring("'token'")))
	})

	It("parses mappings, skipping entries without a provider", func() {
		withConfig(map[string]string{
			"url": "https://ma.example/", "token": "t",
			"mappings": `[{"providerId":" opensubsonic--a ","user":"alice"},{"providerId":"","user":"bob"},{"providerId":"opensubsonic--b"}]`,
		})
		cfg, err := loadConfig()
		Expect(err).ToNot(HaveOccurred())
		Expect(cfg.URL).To(Equal("https://ma.example"))
		Expect(cfg.Mappings).To(Equal([]mapping{
			{ProviderID: "opensubsonic--a", User: "alice"},
			{ProviderID: "opensubsonic--b"},
		}))
	})

	It("enforces the minimum poll interval", func() {
		withConfig(map[string]string{"url": "u", "token": "t", "pollInterval": "1"})
		cfg, _ := loadConfig()
		Expect(cfg.PollInterval).To(Equal(minPollInterval))
	})
})
