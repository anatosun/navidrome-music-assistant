package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

func TestPlugin(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Music Assistant Sync Plugin Suite")
}

var _ = BeforeEach(func() {
	pdk.ResetMock()
	host.LibraryMock.ExpectedCalls, host.LibraryMock.Calls = nil, nil
	host.KVStoreMock.ExpectedCalls, host.KVStoreMock.Calls = nil, nil
	host.SubsonicAPIMock.ExpectedCalls, host.SubsonicAPIMock.Calls = nil, nil
	host.UsersMock.ExpectedCalls, host.UsersMock.Calls = nil, nil
	host.HTTPMock.ExpectedCalls, host.HTTPMock.Calls = nil, nil
	host.SchedulerMock.ExpectedCalls, host.SchedulerMock.Calls = nil, nil
	pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
})

func albumListJSON(albums ...album) string {
	resp := albumListResponse{}
	resp.Response.Status = "ok"
	resp.Response.AlbumList2.Album = albums
	b, _ := json.Marshal(resp)
	return string(b)
}

func newestAlbumsURI(user string, size, offset int) string {
	return fmt.Sprintf("getAlbumList2?u=%s&type=newest&size=%d&offset=%d", user, size, offset)
}

func at(minute int) time.Time {
	return time.Date(2026, 12, 1, 10, minute, 0, 0, time.UTC)
}
