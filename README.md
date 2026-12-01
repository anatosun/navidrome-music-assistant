# Music Assistant Sync (Navidrome plugin)

Pushes albums added by a Navidrome library scan to [Music Assistant](https://music-assistant.io),
so they show up there right away instead of after Music Assistant's next scheduled sync.

## How it works

1. Every `pollInterval` seconds the plugin checks each library's last scan time.
   Nothing else happens until a scan finishes.
2. For each configured Music Assistant provider, it lists the albums added since the last push,
   as seen by that provider's Navidrome user (`getAlbumList2?type=newest`).
3. It adds each new album with Music Assistant's `music/library/add_item`. If a scan added more than
   `fullSyncThreshold` albums, or adding an album fails, it starts a `music/sync` of that provider instead.
4. Optionally, `fullSyncSchedule` runs a provider sync on a cron schedule. This also catches removed or
   changed items, which the album push does not.

On first run the plugin only records a baseline; it does not push your existing library.
If Music Assistant is unreachable, the next poll retries.

## Install

1. **Download** the latest release into Navidrome's plugins folder. By default this is
   `<DataFolder>/plugins`, e.g. `/data/plugins` in the Docker image:

   ```sh
   wget -P /path/to/plugins \
     https://github.com/Anatosun/navidrome-music-assistant/releases/latest/download/music-assistant-sync.ndp
   ```

   The file name is the plugin ID, so keep it as `music-assistant-sync.ndp`.
   To build it yourself instead, run `make` (needs Go 1.25+; TinyGo is used if installed).

2. **Enable plugins** if needed. They are enabled by default; to set things explicitly:

   ```toml
   [Plugins]
   Enabled = true
   Folder = "/path/to/plugins"
   ```

3. **Restart Navidrome** so it picks up the new package. With `Plugins.AutoReload = true`, Navidrome
   watches the folder and loads it without a restart.

4. **Configure** the plugin in the web UI, on the **Plugins** page (as an admin). Open *Music Assistant Sync*:
   - Fill in the Music Assistant URL and token, and the provider mappings (see below).
   - **Users permission**: allow the Navidrome users named in the mappings, or *Allow all users*.
     The plugin can only query the Subsonic API as allowed users.
   - **Library permission**: choose *Allow all libraries*, or the libraries to watch. The plugin
     only sees scans of the libraries it is allowed.
   - Enable the plugin.

5. **Check the log.** On startup Navidrome logs `Music Assistant sync: watching for scans every 60s`.
   After the first finished scan it logs `baseline recorded for <provider>`. From the next scan on,
   it logs `added album …` for each album it pushes.

## Configuration

| Key | Description |
|---|---|
| `url` | Music Assistant base URL, e.g. `https://mass.example.org` |
| `token` | Long-lived Music Assistant token. Needs to add library items and start syncs |
| `mappings` | List of `{providerId, user}`: each Music Assistant OpenSubsonic provider and the Navidrome user it logs in as. An empty `user` means the first admin allowed for the plugin. Leave the list empty to update every enabled OpenSubsonic provider as that admin; set mappings when providers log in as different users, since Music Assistant does not expose which user a provider uses |
| `pollInterval` | Seconds between scan checks (default 60, minimum 10) |
| `fullSyncThreshold` | Above this many new albums, run a provider sync instead (default 50) |
| `fullSyncSchedule` | Optional cron for a periodic provider sync, e.g. `0 4 * * *` |

The provider instance ID (e.g. `opensubsonic--AbCd1234`) is in the URL of the provider's settings page
in Music Assistant.

## Notes

- To have the tracks of an added album appear in Music Assistant's track list, enable the provider's
  option to sync album tracks in Music Assistant.
- Navidrome plugins can't reach private addresses unless the manifest allows them. If Music Assistant is
  on your LAN, set `permissions.http.requiredHosts` in `manifest.json` to its address, e.g.
  `["192.168.1.10"]`, and rebuild. Once that list is set, it is the only allowed list.

## Releasing

Bump `version` in `manifest.json` and commit, then push a matching tag:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

The Build workflow tests and packages the plugin, then attaches `music-assistant-sync.ndp` to a
GitHub release. It fails if the tag doesn't match the manifest version.

## License

[GPL-3.0](LICENSE)
