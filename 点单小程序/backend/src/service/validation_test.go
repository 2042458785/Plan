package service

import (
	m "Boutique/src/model/http_model"
	"context"
	"testing"
)

func TestInvalidRequestsNeverReachDAO(t *testing.T) {
	catalog := CatalogService{}
	for _, input := range []m.ProductInput{{}, {Name: "测试", Category: "布包", Price: 100, Image: "javascript:alert(1)", SKUs: []m.SKUInput{{Variant: "标准", Color: "白", Stock: 1}}}, {Name: "测试", Category: "布包", Price: 100, Image: "/images/bag.jpg", SKUs: []m.SKUInput{{Variant: "标准", Color: "白", Stock: -1}}}} {
		if _, e := catalog.SaveProduct(context.Background(), "new", input, 1); e == nil {
			t.Fatal("非法商品未拒绝")
		}
	}
	order := OrderService{}
	if _, e := order.Create(context.Background(), m.CreateOrderInput{}); e == nil {
		t.Fatal("非法订单未拒绝")
	}
	// 同规格拆行不能绕过单规格 50 件上限
	dup := m.CreateOrderInput{
		Key:      "duplicate-sku-quantity-limit-test-key",
		Customer: "测试顾客",
		Contact:  "test_wx_01",
		Items: []m.OrderLineInput{
			{ProductID: "p1", Variant: "标准款", Color: "奶油白", Quantity: 30},
			{ProductID: "p1", Variant: "标准款", Color: "奶油白", Quantity: 25},
		},
	}
	if _, e := order.Create(context.Background(), dup); e == nil {
		t.Fatal("同规格拆行超过50件未拒绝")
	}
	// +86 后带空格的手机号应被正确标准化
	if got := customerContact("+86 13800138000"); got != "13800138000" {
		t.Fatalf("+86 带空格手机号标准化失败: %q", got)
	}
	// 配送费超出范围应被拒绝
	neg := int64(-1)
	if _, e := catalog.SaveSettings(context.Background(), m.ShopSettingInput{Name: "素序", DeliveryFee: &neg}, 1); e == nil {
		t.Fatal("负数配送费未拒绝")
	}
}
