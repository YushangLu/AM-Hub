package model

// All durations in seconds. Kinds are singular, e.g. song, album, artist, playlist, music-video.
type Track struct {
	Released, Added                                                                      string `json:"-"`
	LibraryID                                                                            string `json:"-"`
	ArtWidth, ArtHeight                                                                  int
	ID, Title, Artist, Album, Cover, URL, AlbumURL, Preview, Region, Path, Quality, Info string
	Seconds                                                                              float64
	Number, Disc                                                                         int
	Available                                                                            bool
}

// PlaylistArt exists only for a user's library playlists. Keep artwork
// candidates in the current view/session and out of persisted library data.
type PlaylistArt struct {
	ID, Revision    string
	Direct, Samples []string
	Complete        bool
}
type Card struct {
	Released, Added, Modified, Genre            string
	PlaylistArt                                 *PlaylistArt `json:"-"`
	ID, Kind, Title, Artist, Cover, URL, Detail string
	Count                                       int
}

// Editorial rails retain storefront order without copying album and song data.
type Shelf struct {
	Title, ID string
	Cards     []Card
	Songs     []Track
}

type Page struct {
	Shelves                                            []Shelf
	Cities, Daily, Categories, Collection              []Card
	Editable                                           bool
	LibraryVersion                                     uint64
	PlaylistArt                                        *PlaylistArt `json:"-"`
	Title, Subtitle, Kind, Region, Cover, URL, FullURL string
	Songs                                              []Track
	Albums, Artists, Playlists, Videos                 []Card
	Next                                               map[string]int
}
type Settings struct {
	Folder, Quality, Region, Naming, Subdir, Convert, LyricFormat, LyricType, Extra, MVAudio string
	MaxHz, Port, Parallel, CoverSize, MVHeight, AtmosMax                                     int
	Tags, Motion                                                                             bool
}

func Defaults() Settings {
	return Settings{Quality: "hires", Region: "auto", Naming: "artist", Subdir: "none", LyricFormat: "lrc", LyricType: "lyrics", MVAudio: "aac", MaxHz: 192000, Port: 12340, Parallel: 2, CoverSize: 1500, MVHeight: 2160, AtmosMax: 2768, Tags: true}
}

type Job struct {
	ID, Group, URL string
	Track          Track
	Index          int
	Settings       Settings
}
