package assets

import (
	"embed"
	"image"
	"image/draw"
	"image/jpeg"
)

// solarMaps embeds the licensed planetary maps without decoding them at startup.
//
//go:embed solar_*.jpg
var solarMaps embed.FS

// DecodeSolarTexture prepares one offline map for a reusable 2048×1024 GPU texture.
func DecodeSolarTexture(name string) (*image.RGBA, error) {
	file, err := solarMaps.Open("solar_" + name + ".jpg")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	img, err := jpeg.Decode(file)
	if err != nil {
		return nil, err
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba, nil
}
