package responses

import (
	"anahita-libs/data/entities"
	"anahita-libs/focal"
)

// ImageSize is how big an image is.
type ImageSize struct {
	// In pixels.
	Width int `json:"width"`
	// In pixels.
	Height int `json:"height"`
}

// Image is one size of a picture.
type Image struct {
	// Where it is read from.
	Url string `json:"url"`
	// How big it is.
	Size ImageSize `json:"size"`
	// Where its subject is, [x, y], each from -1 to 1, across and up, as
	// Mastodon's focalPoint: whatever cuts the picture to a shape of its
	// own keeps it in view (roadmap row 136 of anahita-web). Left out for
	// the middle.
	FocalPoint []float64 `json:"focal_point,omitempty"`
}

// newImage is one size of a picture as it is sent.
func newImage(image entities.AnahitaNodeImage) Image {
	return Image{
		Url: image.Url,
		Size: ImageSize{
			Width:  image.Size.Width,
			Height: image.Size.Height,
		},
		FocalPoint: focal.Parse(image.FocalPoint).Pair(),
	}
}
