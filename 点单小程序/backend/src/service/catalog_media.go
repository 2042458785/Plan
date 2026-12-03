package service

import (
	"Boutique/src/api"
	m "Boutique/src/model/http_model"
	"Boutique/src/utils"
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"regexp"

	"gorm.io/gorm"
)

const MaxImageSize = 4 << 20
const maxImageDimension = 8192
const maxImagePixels = 25_000_000
const cardImageMaxSide = 640
const cardImageQuality = 78
const originalThumbSentinel = "original"

var mediaID = regexp.MustCompile(`^[a-f0-9]{48}$`)
var mediaPath = regexp.MustCompile(`^/api/v1/media/[a-f0-9]{48}$`)

func (s *CatalogService) UploadImage(ctx context.Context, file io.Reader, adminID ...uint) (string, error) {
	data, err := io.ReadAll(io.LimitReader(file, MaxImageSize+1))
	if err != nil || len(data) == 0 || len(data) > MaxImageSize {
		return "", api.Problem(400, "图片读取失败或超过 4 MB")
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		return "", api.Problem(400, "请上传 JPG、PNG、WebP 或 GIF 图片")
	}
	productImage := m.ProductImage{ID: utils.RandomID(), ContentType: contentType, Data: data}
	if contentType == "image/webp" {
		// 标准库未内置 WebP 解码器，直接标记复用原图避免每次请求重复尝试解码。
		productImage.ThumbnailContentType = originalThumbSentinel
	} else {
		thumbnail, thumbErr := cardThumbnail(data)
		if thumbErr != nil {
			var p *api.BusinessError
			if errors.As(thumbErr, &p) {
				return "", thumbErr
			}
			return "", api.Problem(400, "图片格式无效或已损坏")
		}
		if len(thumbnail) > 0 {
			productImage.ThumbnailContentType = "image/jpeg"
			productImage.ThumbnailData = thumbnail
		} else {
			productImage.ThumbnailContentType = originalThumbSentinel
		}
	}
	var actor uint
	if len(adminID) > 0 {
		actor = adminID[0]
	}
	if err := s.Dao.CreateImage(ctx, &productImage, actor); err != nil {
		return "", err
	}
	return "/api/v1/media/" + productImage.ID, nil
}

func (s *CatalogService) Image(ctx context.Context, id string, card bool) (m.ProductImage, error) {
	if !mediaID.MatchString(id) {
		return m.ProductImage{}, api.Problem(404, "图片不存在")
	}
	if !card {
		img, err := s.Dao.FindImageFull(ctx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return m.ProductImage{}, api.Problem(404, "图片不存在")
		}
		return img, err
	}
	thumb, err := s.Dao.FindImageCardMeta(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return m.ProductImage{}, api.Problem(404, "图片不存在")
	}
	if err != nil {
		return m.ProductImage{}, err
	}
	if len(thumb.ThumbnailData) > 0 && thumb.ThumbnailContentType != "" && thumb.ThumbnailContentType != originalThumbSentinel {
		thumb.Data = thumb.ThumbnailData
		thumb.ContentType = thumb.ThumbnailContentType
		return thumb, nil
	}
	full, err := s.Dao.FindImageFull(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return m.ProductImage{}, api.Problem(404, "图片不存在")
	}
	if err != nil || thumb.ThumbnailContentType == originalThumbSentinel {
		return full, err
	}
	thumbnail, generateErr := cardThumbnail(full.Data)
	if generateErr == nil && len(thumbnail) > 0 {
		full.ThumbnailContentType = "image/jpeg"
		full.ThumbnailData = thumbnail
		_ = s.Dao.SaveImageThumbnail(ctx, &full)
		full.Data = full.ThumbnailData
		full.ContentType = full.ThumbnailContentType
	} else if generateErr == nil {
		full.ThumbnailContentType = originalThumbSentinel
		full.ThumbnailData = nil
		_ = s.Dao.SaveImageThumbnail(ctx, &full)
	}
	return full, nil
}

func cardThumbnail(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageDimension || cfg.Height > maxImageDimension || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, api.Problem(400, "图片分辨率过大，请压缩后再上传")
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	longest := max(width, height)
	if longest <= cardImageMaxSide {
		return nil, nil
	}
	scale := float64(cardImageMaxSide) / float64(longest)
	targetWidth := max(1, int(math.Round(float64(width)*scale)))
	targetHeight := max(1, int(math.Round(float64(height)*scale)))
	resized := resizeBilinear(source, targetWidth, targetHeight)
	var output bytes.Buffer
	if err := jpeg.Encode(&output, resized, &jpeg.Options{Quality: cardImageQuality}); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func resizeBilinear(source image.Image, targetWidth, targetHeight int) *image.RGBA {
	target := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	sourceBounds := source.Bounds()
	sourceWidth, sourceHeight := sourceBounds.Dx(), sourceBounds.Dy()
	for y := 0; y < targetHeight; y++ {
		sourceY := (float64(y)+0.5)*float64(sourceHeight)/float64(targetHeight) - 0.5
		y0, y1, yWeight := interpolationPoints(sourceY, sourceBounds.Min.Y, sourceHeight)
		for x := 0; x < targetWidth; x++ {
			sourceX := (float64(x)+0.5)*float64(sourceWidth)/float64(targetWidth) - 0.5
			x0, x1, xWeight := interpolationPoints(sourceX, sourceBounds.Min.X, sourceWidth)
			top := mixRGBA(rgbaAt(source, x0, y0), rgbaAt(source, x1, y0), xWeight)
			bottom := mixRGBA(rgbaAt(source, x0, y1), rgbaAt(source, x1, y1), xWeight)
			pixel := mixRGBA(top, bottom, yWeight)
			target.SetRGBA(x, y, pixel)
		}
	}
	return target
}

func interpolationPoints(value float64, minimum, size int) (int, int, float64) {
	lower := int(math.Floor(value))
	weight := value - float64(lower)
	if lower < 0 {
		lower, weight = 0, 0
	}
	if lower >= size-1 {
		lower, weight = size-1, 0
	}
	upper := min(lower+1, size-1)
	return minimum + lower, minimum + upper, weight
}

func rgbaAt(source image.Image, x, y int) color.RGBA {
	value := color.RGBAModel.Convert(source.At(x, y)).(color.RGBA)
	alpha := float64(value.A) / 255
	value.R = uint8(math.Round(float64(value.R) + 255*(1-alpha)))
	value.G = uint8(math.Round(float64(value.G) + 255*(1-alpha)))
	value.B = uint8(math.Round(float64(value.B) + 255*(1-alpha)))
	value.A = 255
	return value
}

func mixRGBA(left, right color.RGBA, weight float64) color.RGBA {
	mix := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a)*(1-weight) + float64(b)*weight))
	}
	return color.RGBA{R: mix(left.R, right.R), G: mix(left.G, right.G), B: mix(left.B, right.B), A: 255}
}
