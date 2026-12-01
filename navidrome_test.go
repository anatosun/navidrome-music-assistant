package main

import (
	"errors"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("resolveUser", func() {
	It("uses the configured user without asking the host", func() {
		Expect(resolveUser("alice")).To(Equal("alice"))
		host.UsersMock.AssertNotCalled(GinkgoT(), "GetAdmins")
	})

	It("prefers the first allowed admin", func() {
		host.UsersMock.On("GetAdmins").Return([]host.User{{UserName: "root"}}, nil)
		Expect(resolveUser("")).To(Equal("root"))
	})

	It("falls back to the first allowed user when no admin is allowed", func() {
		host.UsersMock.On("GetAdmins").Return([]host.User{}, nil)
		host.UsersMock.On("GetUsers").Return([]host.User{{UserName: "bob"}}, nil)
		Expect(resolveUser("")).To(Equal("bob"))
	})

	It("fails when the plugin is allowed no users", func() {
		host.UsersMock.On("GetAdmins").Return([]host.User{}, nil)
		host.UsersMock.On("GetUsers").Return([]host.User{}, nil)
		_, err := resolveUser("")
		Expect(err).To(MatchError(ContainSubstring("no Navidrome users")))
	})
})

var _ = Describe("albumsAddedSince", func() {
	It("returns only albums added after the checkpoint, newest first", func() {
		host.SubsonicAPIMock.On("Call", newestAlbumsURI("admin", albumPageSize, 0)).Return(albumListJSON(
			album{ID: "a3", Created: at(30)},
			album{ID: "a2", Created: at(20)},
			album{ID: "a1", Created: at(10)},
		), nil)

		albums, err := albumsAddedSince("admin", at(10), 50)
		Expect(err).ToNot(HaveOccurred())
		Expect(albums).To(HaveLen(2))
		Expect(albums[0].ID).To(Equal("a3"))
		Expect(albums[1].ID).To(Equal("a2"))
	})

	It("stops after limit+1 albums so callers can detect overflow", func() {
		host.SubsonicAPIMock.On("Call", newestAlbumsURI("admin", albumPageSize, 0)).Return(albumListJSON(
			album{ID: "a4", Created: at(40)},
			album{ID: "a3", Created: at(30)},
			album{ID: "a2", Created: at(20)},
			album{ID: "a1", Created: at(10)},
		), nil)

		albums, err := albumsAddedSince("admin", at(0), 2)
		Expect(err).ToNot(HaveOccurred())
		Expect(albums).To(HaveLen(3))
	})

	It("reads further pages while every album on a full page is new", func() {
		fullPage := make([]album, albumPageSize)
		for i := range fullPage {
			fullPage[i] = album{ID: "new", Created: at(50)}
		}
		host.SubsonicAPIMock.On("Call", newestAlbumsURI("admin", albumPageSize, 0)).Return(albumListJSON(fullPage...), nil)
		host.SubsonicAPIMock.On("Call", newestAlbumsURI("admin", albumPageSize, albumPageSize)).Return(albumListJSON(
			album{ID: "last-new", Created: at(5)},
			album{ID: "old", Created: at(1)},
		), nil)

		albums, err := albumsAddedSince("admin", at(1), 1000)
		Expect(err).ToNot(HaveOccurred())
		Expect(albums).To(HaveLen(albumPageSize + 1))
		Expect(albums[albumPageSize].ID).To(Equal("last-new"))
	})

	It("reports Subsonic API errors", func() {
		host.SubsonicAPIMock.On("Call", newestAlbumsURI("admin", albumPageSize, 0)).
			Return(`{"subsonic-response":{"status":"failed","error":{"code":50,"message":"not authorized"}}}`, nil)
		_, err := albumsAddedSince("admin", at(0), 50)
		Expect(err).To(MatchError(ContainSubstring("not authorized")))
	})

	It("reports host call failures", func() {
		host.SubsonicAPIMock.On("Call", newestAlbumsURI("admin", albumPageSize, 0)).Return("", errors.New("boom"))
		_, err := albumsAddedSince("admin", at(0), 50)
		Expect(err).To(MatchError("boom"))
	})
})
