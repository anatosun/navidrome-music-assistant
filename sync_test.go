package main

import (
	"errors"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

const (
	provA = "opensubsonic--a"
	provB = "opensubsonic--b"
)

// fakeKV backs the KVStore mock with a map so tests can observe what poll persisted.
func fakeKV(initial map[string][]byte) map[string][]byte {
	store := map[string][]byte{}
	for k, v := range initial {
		store[k] = v
	}
	get := host.KVStoreMock.On("Get", mock.Anything)
	get.Run(func(args mock.Arguments) {
		v, ok := store[args.String(0)]
		get.ReturnArguments = mock.Arguments{v, ok, nil}
	})
	host.KVStoreMock.On("Set", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		store[args.String(0)] = args.Get(1).([]byte)
	}).Return(nil)
	return store
}

func checkpointBytes(minute int) []byte {
	b, _ := at(minute).MarshalText()
	return b
}

func libraryState(lastScanAt int64) []byte {
	return scanState([]host.Library{{ID: 1, LastScanAt: lastScanAt}})
}

func newestFor(user string, albums ...album) {
	host.SubsonicAPIMock.On("Call", newestAlbumsURI(user, albumPageSize, 0)).Return(albumListJSON(albums...), nil)
}

// maRequests records every Music Assistant request body and answers each with the given status.
func maRequests(status int32) *[]string {
	var bodies []string
	host.HTTPMock.On("Send", mock.Anything).Run(func(args mock.Arguments) {
		bodies = append(bodies, string(args.Get(0).(host.HTTPRequest).Body))
	}).Return(&host.HTTPResponse{StatusCode: status, Body: []byte("{}")}, nil)
	return &bodies
}

var _ = Describe("syncer", func() {
	var s syncer

	BeforeEach(func() {
		s = newSyncer(config{
			URL: "https://ma.example", Token: "t", FullSyncThreshold: 2,
			Mappings: []mapping{{ProviderID: provA, User: "alice"}},
		})
		host.LibraryMock.On("GetAllLibraries").Return([]host.Library{{ID: 1, LastScanAt: 200}}, nil)
	})

	Describe("poll", func() {
		It("does nothing while no scan has finished since the last poll", func() {
			fakeKV(map[string][]byte{keyScanState: libraryState(200)})

			Expect(s.poll()).To(Succeed())
			host.SubsonicAPIMock.AssertNotCalled(GinkgoT(), "Call", mock.Anything)
			host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
		})

		It("records a baseline on first run instead of pushing the existing library", func() {
			store := fakeKV(nil)
			host.SubsonicAPIMock.On("Call", newestAlbumsURI("alice", 1, 0)).
				Return(albumListJSON(album{ID: "a1", Created: at(10)}), nil)

			Expect(s.poll()).To(Succeed())
			host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
			Expect(store[keyCheckpointPrefix+provA]).To(Equal(checkpointBytes(10)))
			Expect(store[keyScanState]).To(Equal(libraryState(200)))
		})

		It("adds each album from a finished scan and advances the checkpoint", func() {
			store := fakeKV(map[string][]byte{
				keyScanState:                libraryState(100),
				keyCheckpointPrefix + provA: checkpointBytes(10),
			})
			newestFor("alice",
				album{ID: "new2", Created: at(30)},
				album{ID: "new1", Created: at(20)},
				album{ID: "old", Created: at(10)},
			)
			bodies := maRequests(200)

			Expect(s.poll()).To(Succeed())
			Expect(*bodies).To(ConsistOf(
				And(ContainSubstring("music/library/add_item"), ContainSubstring(provA+"://album/new2")),
				And(ContainSubstring("music/library/add_item"), ContainSubstring(provA+"://album/new1")),
			))
			Expect(store[keyCheckpointPrefix+provA]).To(Equal(checkpointBytes(30)))
			Expect(store[keyScanState]).To(Equal(libraryState(200)))
		})

		It("pushes to each provider the albums its own user can see", func() {
			s.cfg.Mappings = []mapping{{ProviderID: provA, User: "alice"}, {ProviderID: provB, User: "bob"}}
			fakeKV(map[string][]byte{
				keyScanState:                libraryState(100),
				keyCheckpointPrefix + provA: checkpointBytes(10),
				keyCheckpointPrefix + provB: checkpointBytes(10),
			})
			newestFor("alice", album{ID: "alice-only", Created: at(20)})
			newestFor("bob", album{ID: "bob-only", Created: at(25)})
			bodies := maRequests(200)

			Expect(s.poll()).To(Succeed())
			Expect(*bodies).To(ConsistOf(
				ContainSubstring(provA+"://album/alice-only"),
				ContainSubstring(provB+"://album/bob-only"),
			))
		})

		It("starts one provider sync when a scan adds more albums than the threshold", func() {
			fakeKV(map[string][]byte{keyScanState: libraryState(100), keyCheckpointPrefix + provA: checkpointBytes(0)})
			newestFor("alice",
				album{ID: "n3", Created: at(30)},
				album{ID: "n2", Created: at(20)},
				album{ID: "n1", Created: at(10)},
			)
			bodies := maRequests(200)

			Expect(s.poll()).To(Succeed())
			Expect(*bodies).To(ConsistOf(And(ContainSubstring("music/sync"), ContainSubstring(provA))))
		})

		It("falls back to a provider sync when adding an album fails", func() {
			fakeKV(map[string][]byte{keyScanState: libraryState(100), keyCheckpointPrefix + provA: checkpointBytes(0)})
			newestFor("alice", album{ID: "n1", Created: at(10)})
			expectMACommand("music/library/add_item", 500, `{"error_code":999,"details":"boom"}`)
			syncArgs := expectMACommand("music/sync", 200, "[]")

			Expect(s.poll()).To(Succeed())
			Expect(*syncArgs).To(HaveKeyWithValue("providers", ConsistOf(provA)))
		})

		It("retries a failed provider on the next poll without re-pushing to the ones that succeeded", func() {
			s.cfg.Mappings = []mapping{{ProviderID: provA, User: "alice"}, {ProviderID: provB, User: "bob"}}
			store := fakeKV(map[string][]byte{
				keyScanState:                libraryState(100),
				keyCheckpointPrefix + provA: checkpointBytes(0),
				keyCheckpointPrefix + provB: checkpointBytes(0),
			})
			newestFor("alice", album{ID: "n1", Created: at(10)})
			host.SubsonicAPIMock.On("Call", newestAlbumsURI("bob", albumPageSize, 0)).
				Return("", errors.New("user bob is not authorized for this plugin"))
			maRequests(200)

			Expect(s.poll()).To(MatchError(ContainSubstring("provider " + provB)))
			Expect(store[keyScanState]).To(Equal(libraryState(100)))
			Expect(store[keyCheckpointPrefix+provA]).To(Equal(checkpointBytes(10)))
			Expect(store[keyCheckpointPrefix+provB]).To(Equal(checkpointBytes(0)))
		})

		It("keeps the checkpoint when Music Assistant is unreachable", func() {
			store := fakeKV(map[string][]byte{keyScanState: libraryState(100), keyCheckpointPrefix + provA: checkpointBytes(0)})
			newestFor("alice", album{ID: "n1", Created: at(10)})
			host.HTTPMock.On("Send", mock.Anything).Return(nil, errors.New("connection refused"))

			Expect(s.poll()).To(MatchError(ContainSubstring("connection refused")))
			Expect(store[keyCheckpointPrefix+provA]).To(Equal(checkpointBytes(0)))
		})

		It("uses every Music Assistant provider, queried as the first admin, when no mappings are set", func() {
			s.cfg.Mappings = nil
			fakeKV(map[string][]byte{keyScanState: libraryState(100), keyCheckpointPrefix + provB: checkpointBytes(0)})
			expectMACommand("config/providers", 200, `[{"instance_id":"`+provB+`","enabled":true}]`)
			host.UsersMock.On("GetAdmins").Return([]host.User{{UserName: "root"}}, nil)
			newestFor("root", album{ID: "n1", Created: at(10)})
			addArgs := expectMACommand("music/library/add_item", 200, "{}")

			Expect(s.poll()).To(Succeed())
			Expect(*addArgs).To(HaveKeyWithValue("item", provB+"://album/n1"))
		})
	})

	Describe("fullSync", func() {
		It("syncs every mapped provider in one request", func() {
			s.cfg.Mappings = []mapping{{ProviderID: provA}, {ProviderID: provB}}
			args := expectMACommand("music/sync", 200, "[]")

			Expect(s.fullSync()).To(Succeed())
			Expect(*args).To(HaveKeyWithValue("providers", ConsistOf(provA, provB)))
		})
	})
})
