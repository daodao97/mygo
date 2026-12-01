// Package imagepicker lets the user choose photos and videos from their
// library, or take one with the camera, on phones and tablets: the system's
// own pickers (PHPickerViewController and UIImagePickerController on iOS, the
// Photo Picker and the camera app on Android), which ask the user for no
// permission to read the library. Elsewhere its functions report
// errors.ErrUnsupported.
package imagepicker

import (
	"context"

	"github.com/egoist/mygo"
)

const pluginID = "imagepicker"

// Kind is what a picker shows.
type Kind string

const (
	Images Kind = "images"
	Videos Kind = "videos"
	// Any shows both.
	Any Kind = "any"
)

// Options are what Pick lets the user choose.
type Options struct {
	// Kind is what it shows: Images by default.
	Kind Kind
	// Limit is how many the user may choose: 1 by default, 0 meaning 1, and
	// negative as many as they like.
	Limit int
}

// Pick shows the system's picker of the user's library, and returns the paths
// of copies of what they chose in the app's temporary directory: none when
// they went back. Call it off the main goroutine, as it waits for the user.
func Pick(ctx context.Context, o Options) ([]string, error) {
	if o.Kind == "" {
		o.Kind = Images
	}
	if o.Limit == 0 {
		o.Limit = 1
	}
	var r struct {
		Paths []string `json:"paths"`
	}
	err := mygo.Native(pluginID).Call(ctx, "pick", map[string]any{"kind": o.Kind, "limit": o.Limit}, &r)
	return r.Paths, err
}

// Access is what the user lets Recent read of their library.
type Access string

const (
	// Full is the whole library.
	Full Access = "full"
	// Limited is the photos the user chose to share with the app.
	Limited Access = "limited"
	// Denied is none: the user declined, or the device restricts it.
	Denied Access = "denied"
)

// RecentOptions are what Recent lists.
type RecentOptions struct {
	// Kind is what it lists: Images by default.
	Kind Kind
	// Limit is how many at most, the newest first: 30 by default.
	Limit int
	// Size is the side of the thumbnails in points: 200 by default.
	Size float64
}

// Item is a photo or video of the user's library.
type Item struct {
	// ID names it to Export.
	ID string `json:"id"`
	// Thumbnail is the path of a square JPEG of it in the app's temporary
	// directory.
	Thumbnail string `json:"thumbnail"`
	// Video is whether it is a video, Duration its length in seconds.
	Video    bool    `json:"video"`
	Duration float64 `json:"duration"`
}

// Recent lists the newest photos and videos of the user's library, as a
// chat's composer offers them to attach. The first call asks the user for
// the library (NSPhotoLibraryUsageDescription says why); when they decline
// it returns Denied and no items. Unlike Pick, it needs that permission.
// iOS only: elsewhere it reports errors.ErrUnsupported.
func Recent(ctx context.Context, o RecentOptions) ([]Item, Access, error) {
	if o.Kind == "" {
		o.Kind = Images
	}
	if o.Limit <= 0 {
		o.Limit = 30
	}
	if o.Size <= 0 {
		o.Size = 200
	}
	var r struct {
		Access Access `json:"access"`
		Items  []Item `json:"items"`
	}
	err := mygo.Native(pluginID).Call(ctx, "recent", map[string]any{"kind": o.Kind, "limit": o.Limit, "size": o.Size}, &r)
	return r.Items, r.Access, err
}

// Export writes the photo or video Recent listed as id to the app's
// temporary directory, as it is in the library, and returns its path.
func Export(ctx context.Context, id string) (string, error) {
	var r struct {
		Path string `json:"path"`
	}
	err := mygo.Native(pluginID).Call(ctx, "export", map[string]any{"id": id}, &r)
	return r.Path, err
}

// Capture shows the camera, for a photo, and returns the path of a JPEG of it
// in the app's temporary directory, "" when the user went back.
func Capture(ctx context.Context) (string, error) {
	var r struct {
		Path string `json:"path"`
	}
	err := mygo.Native(pluginID).Call(ctx, "capture", nil, &r)
	return r.Path, err
}
