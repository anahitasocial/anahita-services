package responses

import "anahita-libs/data/entities"

func NewAvatar(avatar map[string]entities.AnahitaNodeImage) map[string]Image {
	if avatar == nil {
		return nil
	}

	result := make(map[string]Image, len(avatar))
	for size, cv := range avatar {
		result[size] = newImage(cv)
	}
	return result
}
