package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
)

const albumPageSize = 500

type album struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Artist  string    `json:"artist"`
	Created time.Time `json:"created"`
}

type albumListResponse struct {
	Response struct {
		Status string `json:"status"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
		AlbumList2 struct {
			Album []album `json:"album"`
		} `json:"albumList2"`
	} `json:"subsonic-response"`
}

// resolveUser picks the Navidrome user to query the Subsonic API as, preferring admins since they see every library.
func resolveUser(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}
	admins, err := host.UsersGetAdmins()
	if err != nil {
		return "", err
	}
	if len(admins) > 0 {
		return admins[0].UserName, nil
	}
	users, err := host.UsersGetUsers()
	if err != nil {
		return "", err
	}
	if len(users) == 0 {
		return "", errors.New("no Navidrome users are allowed for this plugin: enable one in the plugin's settings")
	}
	return users[0].UserName, nil
}

func newestAlbumPage(user string, size, offset int) ([]album, error) {
	uri := fmt.Sprintf("getAlbumList2?u=%s&type=newest&size=%d&offset=%d", url.QueryEscape(user), size, offset)
	raw, err := host.SubsonicAPICall(uri)
	if err != nil {
		return nil, err
	}
	var resp albumListResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return nil, fmt.Errorf("decoding getAlbumList2 response: %w", err)
	}
	if resp.Response.Status != "ok" {
		msg := "unknown error"
		if resp.Response.Error != nil {
			msg = resp.Response.Error.Message
		}
		return nil, fmt.Errorf("getAlbumList2 failed: %s", msg)
	}
	return resp.Response.AlbumList2.Album, nil
}

// albumsAddedSince returns albums added after since, newest first. It stops after limit+1 albums,
// so a result longer than limit means "too many to push one by one".
func albumsAddedSince(user string, since time.Time, limit int) ([]album, error) {
	var result []album
	for offset := 0; ; offset += albumPageSize {
		page, err := newestAlbumPage(user, albumPageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, a := range page {
			if !a.Created.After(since) || len(result) > limit {
				return result, nil
			}
			result = append(result, a)
		}
		if len(page) < albumPageSize {
			return result, nil
		}
	}
}

// latestAlbumTime returns when the most recently added album was added, or the zero time for an empty library.
func latestAlbumTime(user string) (time.Time, error) {
	page, err := newestAlbumPage(user, 1, 0)
	if err != nil || len(page) == 0 {
		return time.Time{}, err
	}
	return page[0].Created, nil
}
