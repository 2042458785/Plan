package service

import (
	"Boutique/src/api"
	"Boutique/src/dao"
	m "Boutique/src/model/http_model"
	"context"
	"net/url"
	"strings"
	"unicode/utf8"
)

type CatalogService struct{ Dao *dao.CatalogDao }

func (s *CatalogService) Catalog(ctx context.Context, admin bool) (map[string]any, error) {
	products, categories, setting, e := s.Dao.Catalog(ctx, admin)
	return map[string]any{"products": products, "categories": categories, "settings": setting, "deliveryFee": setting.DeliveryFee}, e
}
func (s *CatalogService) SaveProduct(ctx context.Context, id string, p m.ProductInput, adminID uint) (m.ProductView, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Category = strings.TrimSpace(p.Category)
	p.English = strings.TrimSpace(p.English)
	p.Description = strings.TrimSpace(p.Description)
	p.Material = strings.TrimSpace(p.Material)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 100 || (p.CategoryID == 0 && p.Category == "") || utf8.RuneCountInString(p.Category) > 60 || p.Price < 1 || p.Price > 1000000 || utf8.RuneCountInString(p.Description) > 500 || utf8.RuneCountInString(p.Material) > 300 || utf8.RuneCountInString(p.Details) > 3000 || (p.Care != nil && utf8.RuneCountInString(*p.Care) > 3000) || utf8.RuneCountInString(p.English) > 200 || len(p.Image) > 1000 || len(p.SKUs) < 1 || len(p.SKUs) > 120 {
		return m.ProductView{}, api.Problem(400, "请检查名称、分类、价格、规格和描述长度")
	}
	if p.Gallery == nil && !validCatalogImage(p.Image) {
		return m.ProductView{}, api.Problem(400, "请上传图片，或填写站内图片路径及 HTTPS 图片地址")
	}
	keys := map[string]bool{}
	colors := map[string]bool{}
	for i, sku := range p.SKUs {
		sku.Variant = strings.TrimSpace(sku.Variant)
		sku.Color = strings.TrimSpace(sku.Color)
		p.SKUs[i] = sku
		key := strings.ToLower(sku.Variant) + "\x00" + strings.ToLower(sku.Color)
		if sku.Variant == "" || sku.Color == "" || utf8.RuneCountInString(sku.Variant) > 100 || utf8.RuneCountInString(sku.Color) > 100 || sku.Stock < 0 || sku.Stock > 100000 || keys[key] {
			return m.ProductView{}, api.Problem(400, "规格、颜色或库存无效，不能出现重复规格")
		}
		keys[key] = true
		colors[sku.Color] = true
	}
	if !validPhotoGroup(p.Gallery) {
		return m.ProductView{}, api.Problem(400, "商品相册最多 8 张，图片地址须有效且不重复")
	}
	for color, images := range p.ColorImages {
		if !colors[color] || !validPhotoGroup(images) {
			return m.ProductView{}, api.Problem(400, "颜色须与规格一致，每种颜色最多 8 张不同的图片")
		}
	}
	return s.Dao.SaveProduct(ctx, id, p, adminID)
}
func (s *CatalogService) DeleteProduct(ctx context.Context, id string, adminID uint) error {
	if id == "" || len(id) > 48 {
		return api.Problem(400, "商品编号不正确")
	}
	return s.Dao.DeleteProduct(ctx, id, adminID)
}
func (s *CatalogService) SaveSettings(ctx context.Context, v m.ShopSettingInput, adminID uint) (m.ShopSetting, error) {
	v.QuickCover = strings.TrimSpace(v.QuickCover)
	v.Name = strings.TrimSpace(v.Name)
	v.Announcement = strings.TrimSpace(v.Announcement)
	v.Location = strings.TrimSpace(v.Location)
	v.Hours = strings.TrimSpace(v.Hours)
	if v.QuickCover != "" && (len(v.QuickCover) > 1000 || !validCatalogImage(v.QuickCover)) {
		return m.ShopSetting{}, api.Problem(400, "请上传封面图片或填写有效的 HTTPS 图片地址")
	}
	if v.Name == "" || utf8.RuneCountInString(v.Name) > 100 || utf8.RuneCountInString(v.Announcement) > 1000 || utf8.RuneCountInString(v.Location) > 300 || utf8.RuneCountInString(v.Hours) > 100 {
		return m.ShopSetting{}, api.Problem(400, "店铺信息长度不正确")
	}
	if v.DeliveryFee != nil && (*v.DeliveryFee < 0 || *v.DeliveryFee > 10000) {
		return m.ShopSetting{}, api.Problem(400, "配送费须在 0 至 100 元之间")
	}
	return s.Dao.SaveSettings(ctx, v, adminID)
}

func (s *CatalogService) Dashboard(ctx context.Context, summaryOnly bool) (map[string]any, error) {
	return s.Dao.Dashboard(ctx, summaryOnly)
}

func (s *CatalogService) SaveCategory(ctx context.Context, id uint, name string, adminID uint) (m.Category, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "全部商品" || utf8.RuneCountInString(name) > 60 {
		return m.Category{}, api.Problem(400, "请输入 1 至 60 字的分类名称，不能使用“全部商品”")
	}
	return s.Dao.SaveCategory(ctx, id, name, adminID)
}

func (s *CatalogService) DeleteCategory(ctx context.Context, id, adminID uint) error {
	return s.Dao.DeleteCategory(ctx, id, adminID)
}

func validPhotoGroup(images []string) bool {
	if len(images) > 8 {
		return false
	}
	seen := make(map[string]bool, len(images))
	for _, image := range images {
		if len(image) > 1000 || !validCatalogImage(image) || seen[image] {
			return false
		}
		seen[image] = true
	}
	return true
}

func validCatalogImage(path string) bool {
	if (strings.HasPrefix(path, "/images/") && !strings.Contains(path, "..")) || mediaPath.MatchString(path) {
		return true
	}
	u, err := url.Parse(path)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}
