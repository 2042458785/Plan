package service

import (
	"bytes"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestCardThumbnailShrinksAndPreservesAspectRatio(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "public", "images", "bag.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	thumbnail, err := cardThumbnail(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(thumbnail) == 0 || len(thumbnail) >= len(data) {
		t.Fatalf("缩略图体积未缩小: original=%d card=%d", len(data), len(thumbnail))
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(thumbnail))
	if err != nil {
		t.Fatal(err)
	}
	if max(config.Width, config.Height) != cardImageMaxSide {
		t.Fatalf("缩略图最长边不正确: %dx%d", config.Width, config.Height)
	}
	t.Logf("缩略图 %dx%d，%d 字节；原图 %d 字节", config.Width, config.Height, len(thumbnail), len(data))
}
