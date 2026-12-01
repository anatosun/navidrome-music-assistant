package main

import (
	"encoding/json"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

// expectMACommand stubs one Music Assistant API command and returns a pointer to the args it receives.
func expectMACommand(command string, status int32, body string) *map[string]any {
	var args map[string]any
	host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
		var msg struct {
			Command string         `json:"command"`
			Args    map[string]any `json:"args"`
		}
		if json.Unmarshal(req.Body, &msg) != nil || msg.Command != command {
			return false
		}
		args = msg.Args
		return true
	})).Return(&host.HTTPResponse{StatusCode: status, Body: []byte(body)}, nil)
	return &args
}

var _ = Describe("musicAssistant", func() {
	ma := musicAssistant{url: "https://ma.example", token: "secret"}

	It("sends commands to /api with the bearer token", func() {
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.Method == "POST" && req.URL == "https://ma.example/api" &&
				req.Headers["Authorization"] == "Bearer secret"
		})).Return(&host.HTTPResponse{StatusCode: 200, Body: []byte("null")}, nil)

		Expect(ma.addAlbum("opensubsonic--x", "al-1")).To(Succeed())
	})

	It("addresses albums with Music Assistant provider URIs", func() {
		args := expectMACommand("music/library/add_item", 200, "{}")
		Expect(ma.addAlbum("opensubsonic--x", "al-1")).To(Succeed())
		Expect(*args).To(HaveKeyWithValue("item", "opensubsonic--x://album/al-1"))
	})

	It("limits provider syncs to the given provider", func() {
		args := expectMACommand("music/sync", 200, "[]")
		Expect(ma.syncProviders("opensubsonic--x")).To(Succeed())
		Expect(*args).To(HaveKeyWithValue("providers", ConsistOf("opensubsonic--x")))
	})

	It("surfaces Music Assistant error details", func() {
		expectMACommand("music/sync", 403, `{"message_id":"navidrome","error_code":12,"details":"Insufficient scope"}`)
		Expect(ma.syncProviders("p")).To(MatchError(ContainSubstring("HTTP 403: Insufficient scope (code 12)")))
	})

	It("surfaces non-JSON error bodies", func() {
		expectMACommand("music/sync", 502, "Bad Gateway")
		Expect(ma.syncProviders("p")).To(MatchError(ContainSubstring("HTTP 502: Bad Gateway")))
	})

	Describe("subsonicProviders", func() {
		It("returns only enabled OpenSubsonic providers", func() {
			args := expectMACommand("config/providers", 200, `[
				{"instance_id":"opensubsonic--a","enabled":true,"name":"Navidrome [a]"},
				{"instance_id":"opensubsonic--off","enabled":false}]`)

			Expect(ma.subsonicProviders()).To(Equal([]mapping{{ProviderID: "opensubsonic--a"}}))
			Expect(*args).To(HaveKeyWithValue("provider_domain", "opensubsonic"))
		})

		It("fails when there is no enabled OpenSubsonic provider", func() {
			expectMACommand("config/providers", 200, `[]`)
			_, err := ma.subsonicProviders()
			Expect(err).To(MatchError(ContainSubstring("no enabled opensubsonic provider")))
		})
	})
})
