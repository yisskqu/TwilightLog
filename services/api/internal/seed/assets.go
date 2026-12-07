package seed

import (
	"embed"
	"fmt"
)

// seedPhotoFS bundles the CC0 demo photographs used by the seed dataset.
// Files are named by media variant (v000.jpg, v020.jpg, ... see PHOTOS.json).
//
//go:embed assets/photos/*.jpg
var seedPhotoFS embed.FS

// loadSeedPhoto returns the bundled photograph for a media variant, if present.
func loadSeedPhoto(variant int) ([]byte, bool) {
	data, err := seedPhotoFS.ReadFile(fmt.Sprintf("assets/photos/v%03d.jpg", variant))
	if err != nil {
		return nil, false
	}
	return data, true
}
