import { mount, flushPromises } from '@vue/test-utils';
import { beforeEach, afterEach, describe, it, expect, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import QuickStorefrontView from '@/views/QuickStorefrontView.vue';
import store from '@/store';
import { shopApi } from '@/api';
vi.mock('@/api', () => ({ shopApi: vi.fn() }));
const seed = JSON.parse(readFileSync(resolve(process.cwd(), 'src/test/catalog.fixture.json'), 'utf8'));
const makeCatalog = () => ({
  deliveryFee: 200,
  categories: [...new Set<string>(seed.products.map((p: any) => p.category))].map((name, i) => ({
    id: i + 1,
    name,
    position: i
  })),
  settings: { ...seed.settings, version: 1 },
  products: seed.products.map((p: any) => {
    const skus = [];
    let id = 1;
    for (const variant of p.options)
      for (const color of p.colors)
        skus.push({
          id: id++,
          productId: p.id,
          variant,
          color,
          stock: Math.floor(p.stock / (p.options.length * p.colors.length)),
          active: true,
          version: 1
        });
    return { ...p, options: [...p.options], colors: [...p.colors], version: 1, skus, stock: skus.reduce((n, s) => n + s.stock, 0) };
  })
});
let wrapper: any;
const api = vi.mocked(shopApi);
function button(label: string) {
  const node = wrapper.findAll('button').find((b: any) => b.text().trim() === label);
  expect(node, `找不到按钮 ${label}`).toBeTruthy();
  return node;
}
beforeEach(() => {
  localStorage.clear();
  store.commit('bag/setItems', []);
  store.commit('wishlist/setIds', []);
  vi.stubGlobal('matchMedia', () => ({ matches: true }));
  window.scrollTo = vi.fn();
  Element.prototype.scrollIntoView = vi.fn();
  Element.prototype.scrollTo = vi.fn();
  api.mockImplementation(async (path: string, options: any = {}) => {
    if (path === '/catalog') return makeCatalog();
    if (path === '/orders') {
      const body = JSON.parse(options.body);
      const itemProduct = (i: any) => seed.products.find(p => p.id === i.productId);
      return {
        id: 'fixture-order',
        number: 'SU-TEST-001',
        token: 'fixture-private-order-token',
        status: 'pending',
        paid: false,
        deliveryFee: body.fulfillment === 'delivery' ? 200 : 0,
        total: body.items.reduce(
          (n: any, i: any) => n + itemProduct(i).price * i.quantity,
          body.fulfillment === 'delivery' ? 200 : 0
        ),
        createdAt: new Date().toISOString(),
        version: 1,
        ...body,
        items: body.items.map((i: any) => ({
          ...i,
          name: itemProduct(i).name,
          price: itemProduct(i).price,
          image: itemProduct(i).image
        }))
      };
    }
    throw Error('未声明的测试请求');
  });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.clearAllMocks();
  vi.useRealTimers();
});
async function render() {
  wrapper = mount(QuickStorefrontView, { global: { plugins: [store], directives: { loading: {} } } });
  await flushPromises();
  return wrapper;
}
describe('快速小程序', () => {
  it('左侧分类来自目录，选定分类后通过原有预约流程加入购物袋', async () => {
    const catalog = makeCatalog();
    catalog.categories.find(c => c.name === catalog.products[1].category)!.name = '戒指专场';
    catalog.products[1].category = '戒指专场';
    api.mockResolvedValueOnce(catalog);
    await render();

    const categoryButton = wrapper.findAll('.quick-sidebar button').find(node => node.text() === '戒指专场');
    await categoryButton.trigger('click');
    expect(categoryButton.attributes('aria-pressed')).toBe('true');
    expect(wrapper.findAll('.quick-product')).toHaveLength(1);
    await wrapper.get('.quick-product').trigger('click');
    await button('港码 12').trigger('click');
    await wrapper.get('.detail-title button').trigger('click');
    await wrapper.get('button[aria-label="关闭窗口"]').trigger('click');
    await wrapper.get('button[aria-label="打开购物袋"]').trigger('click');
    expect(wrapper.get('.s-bag-line').text()).toContain('港码 12');
    expect(store.state.bag.items[0].productId).toBe('p2');
  });

  it('刷新后使用新价格、下架状态和预约开关', async () => {
    vi.useFakeTimers();
    const catalog = makeCatalog();
    api.mockResolvedValueOnce(catalog);
    await render();
    await wrapper.get('button[aria-label="查看初光 · 经典莫桑钻戒"]').trigger('click');
    const updated = makeCatalog();
    updated.products[0].available = false;
    updated.products[1].price = 76900;
    updated.settings.open = false;
    api.mockResolvedValueOnce(updated);

    await vi.advanceTimersByTimeAsync(5000);
    await flushPromises();
    expect(document.title).toContain('暂停预约 · 将日常交给心动');
    expect(wrapper.get('.detail-price').text()).toContain('769');
    expect(wrapper.get('.detail-add').attributes('disabled')).toBeDefined();
    expect(wrapper.find('button[aria-label="查看云游 · 弧形帆布包"]').exists()).toBe(false);
  });
});

it('空商城没有固定分类，后台新建的空分类也可以选择', async () => {
  vi.useFakeTimers();
  const settings = makeCatalog().settings;
  api.mockResolvedValueOnce({ products: [], categories: [], settings });
  await render();
  expect(wrapper.find('.quick-sidebar').exists()).toBe(false);
  expect(wrapper.findAll('.quick-product')).toHaveLength(0);
  api.mockResolvedValueOnce({
    products: [],
    categories: [{ id: 11, name: '新分类', position: 0 }],
    settings
  });
  await vi.advanceTimersByTimeAsync(5000);
  await flushPromises();
  await button('新分类').trigger('click');
  expect(wrapper.get('.quick-listing h2').text()).toBe('新分类');
  api.mockResolvedValueOnce({
    products: [],
    categories: [{ id: 11, name: '已改名', position: 0 }],
    settings
  });
  await vi.advanceTimersByTimeAsync(5000);
  await flushPromises();
  expect(wrapper.get('.quick-listing h2').text()).toBe('已改名');
});

it('页头不渲染封面、状态或封面文案，购物袋仍可提交预约', async () => {
  const catalog = makeCatalog();
  catalog.settings.quickCover = '/api/v1/media/fixture';
  api.mockResolvedValueOnce(catalog);
  await render();
  expect(wrapper.find('img[src="/api/v1/media/fixture"]').exists()).toBe(false);
  expect(wrapper.find('.quick-header [role="status"]').exists()).toBe(false);
  expect(wrapper.find('.quick-brand-note').exists()).toBe(false);
  expect(wrapper.get('.quick-header').text()).not.toContain('快速小程序');
  expect(document.title).toContain('接受预约 · 将日常交给心动');
  await wrapper.get('button[aria-label="查看初光 · 经典莫桑钻戒"]').trigger('click');
  await button('港码 12').trigger('click');
  await wrapper.get('.detail-title button').trigger('click');
  expect(store.state.bag.items[0].productId).toBe('p2');
  await wrapper.get('button[aria-label="关闭窗口"]').trigger('click');
  await wrapper.get('button[aria-label="打开购物袋"]').trigger('click');
  expect(wrapper.find('.checkout-information').exists()).toBe(false);
  await wrapper.get('.s-bag-line input[type="checkbox"]').setValue(true);
  await button('继续填写预约').trigger('click');
  expect(wrapper.find('.checkout-information select').exists()).toBe(false);
  expect(wrapper.findAll('.pickup-options label').map(option => option.text())).toEqual([
    '今日营业时间内自提',
    '明日营业时间内自提',
    '和店家商量时间'
  ]);
  await wrapper.get('input[value="delivery"]').setValue(true);
  expect(wrapper.get('input[autocomplete="street-address"]').attributes('placeholder')).toContain('寝室');
});

it('登录后显示顾客编号，并用账号会话读取预约', async () => {
  const account = { number: 'SU-EXAMPLE', name: '测试顾客', contact: 'fixture_wechat', dorm: '3 栋 508' };
  api.mockImplementation(async (path, options) => {
    if (path === '/catalog') return makeCatalog();
    if (path === '/customers/login') return { account, token: 'fixture-customer-session' };
    if (path === '/customers/orders' && options.headers.Authorization === 'Bearer fixture-customer-session')
      return [];
    throw Error('未声明的测试请求');
  });
  await render();
  await wrapper.get('button[aria-label="我的账号与预约"]').trigger('click');
  await wrapper.get('input[autocomplete="username"]').setValue('fixture_wechat');
  await wrapper.get('input[type="password"]').setValue('fixture-password');
  await wrapper.get('.account-form').trigger('submit');
  await flushPromises();
  expect(wrapper.get('.account-identity').text()).toContain('SU-EXAMPLE');
  expect(
    api.mock.calls.some(
      ([path, options]) =>
        path === '/customers/orders' && options.headers.Authorization === 'Bearer fixture-customer-session'
    )
  ).toBe(true);
});

it('仅结算勾选的行，未选和缺货商品继续留在购物袋', async () => {
  const catalog = makeCatalog();
  const products = [catalog.products[1], catalog.products[2], catalog.products[3]];
  products[2].skus[0].stock = 0;
  const entries = products.map((product, index) => ({
    key: 'line-' + index,
    productId: product.id,
    variant: product.skus[0].variant,
    color: product.skus[0].color,
    quantity: 1
  }));
  store.commit('bag/setItems', entries);
  api.mockResolvedValueOnce(catalog);
  await render();
  await wrapper.get('button[aria-label="打开购物袋"]').trigger('click');
  const selections = wrapper.findAll('.s-bag-line input[type="checkbox"]');
  const selectAll = wrapper.get('.bag-check-all input');
  expect(button('请勾选商品').attributes('disabled')).toBeDefined();
  expect(selections[2].attributes('disabled')).toBeDefined();
  await selectAll.setValue(true);
  expect(selections.map(item => item.element.checked)).toEqual([true, true, false]);
  await selections[1].setValue(false);
  expect(selectAll.element.indeterminate).toBe(true);
  expect(wrapper.get('.bag-subtotal strong').text()).toContain('699');
  await button('继续填写预约').trigger('click');
  expect(wrapper.findAll('.checkout-summary li')).toHaveLength(1);
  await wrapper.get('input[autocomplete="name"]').setValue('组件验收');
  await wrapper.get('input[name="wechat"]').setValue('fixture-contact');
  await wrapper.get('.pickup-options input[value="明日营业时间内自提"]').setValue(true);
  await wrapper.get('.consent-checkbox input').setValue(true);
  await button('提交预约').trigger('click');
  await flushPromises();
  const request = api.mock.calls.find(([path]) => path === '/orders')!;
  expect(JSON.parse(request[1].body)).toMatchObject({
    items: [
      { productId: entries[0].productId, variant: entries[0].variant, color: entries[0].color, quantity: 1 }
    ],
    pickup: '明日营业时间内自提'
  });
  expect(store.state.bag.items).toEqual(entries.slice(1));
});

it('商品细节和材质养护分别显示商家填写的内容', async () => {
  const catalog = makeCatalog();
  catalog.products[1] = {
    ...catalog.products[1],
    details: '商品细节第一行\n第二行',
    material: '银色戒托',
    care: '单独收纳\n避免摩擦'
  };
  api.mockResolvedValueOnce(catalog);
  await render();
  await wrapper.get('button[aria-label="查看初光 · 经典莫桑钻戒"]').trigger('click');
  expect(wrapper.get('.detail-accordions p').element.textContent).toBe('商品细节第一行\n第二行');
  await button('材质与养护').trigger('click');
  expect(wrapper.get('.detail-accordions p').element.textContent).toBe('银色戒托\n\n单独收纳\n避免摩擦');
});

it('详情页点爱心不会替换成另一个有货规格', async () => {
  const catalog = makeCatalog();
  const ring = catalog.products[1];
  ring.skus.forEach((sku, index) => {
    sku.stock = index === 0 ? 1 : 0;
  });
  ring.stock = 1;
  api.mockResolvedValueOnce(catalog);
  await render();
  await wrapper.get('button[aria-label="查看初光 · 经典莫桑钻戒"]').trigger('click');
  await button('港码 12').trigger('click');
  await wrapper.get('.detail-title button').trigger('click');
  expect(store.state.bag.items).toEqual([]);
  expect(button('港码 12').attributes('aria-pressed')).toBe('true');
  expect(wrapper.text()).toContain('暂不可预约');
});

it('当前颜色没有该规格时，保留购物袋中的其他规格', async () => {
  const catalog = makeCatalog();
  const ring = catalog.products[1];
  const color = ring.colors[0];
  ring.colors.push('另一个颜色');
  ring.skus = ring.skus.filter(sku => sku.variant !== '港码 12' || sku.color !== color);
  ring.skus.push({ ...ring.skus[0], id: 100, variant: '港码 12', color: '另一个颜色' });
  const entry = { key: 'ring', productId: ring.id, variant: '港码 10', color, quantity: 1 };
  store.commit('bag/setItems', [entry]);
  api.mockResolvedValueOnce(catalog);
  await render();
  await wrapper.get('button[aria-label="查看初光 · 经典莫桑钻戒"]').trigger('click');
  await button('港码 12').trigger('click');
  expect(wrapper.get('.detail-title button').attributes('aria-pressed')).toBe('false');
  await wrapper.get('.detail-title button').trigger('click');
  expect(store.state.bag.items).toEqual([entry]);
  expect(wrapper.text()).toContain('当前选择的颜色和规格无法购买');
});

it('选中 31 个规格时在购物袋提示上限，可以取消一项继续', async () => {
  const catalog = makeCatalog();
  const ring = catalog.products[1];
  ring.skus = Array.from({ length: 31 }, (_, i) => ({
    ...ring.skus[0],
    id: i + 1,
    variant: '规格 ' + (i + 1),
    stock: 1
  }));
  ring.options = ring.skus.map(sku => sku.variant);
  ring.stock = ring.skus.length;
  store.commit(
    'bag/setItems',
    ring.skus.map(sku => ({
      key: String(sku.id),
      productId: ring.id,
      variant: sku.variant,
      color: sku.color,
      quantity: 1
    }))
  );
  api.mockResolvedValueOnce(catalog);
  await render();
  await wrapper.get('button[aria-label="打开购物袋"]').trigger('click');
  await wrapper.get('.bag-check-all input').setValue(true);
  expect(button('单次最多结算 30 个规格').attributes('disabled')).toBeDefined();
  await wrapper.findAll('.s-bag-line input[type="checkbox"]')[0].setValue(false);
  await button('继续填写预约').trigger('click');
  expect(wrapper.findAll('.checkout-summary li')).toHaveLength(30);
});

it('最后一件已售出且原响应丢失时，仍可取回原预约并保留未选商品', async () => {
  const initial = makeCatalog();
  const ring = initial.products[1];
  ring.skus[0].stock = 1;
  const chosen = {
    key: 'ring',
    productId: ring.id,
    variant: ring.skus[0].variant,
    color: ring.skus[0].color,
    quantity: 1
  };
  const other = initial.products[2];
  const unselected = {
    key: 'other',
    productId: other.id,
    variant: other.skus[0].variant,
    color: other.skus[0].color,
    quantity: 1
  };
  store.commit('bag/setItems', [chosen, unselected]);
  const request = api.getMockImplementation()!;
  let catalog = initial;
  let acceptedOrder;
  let originalBody: string;
  api.mockImplementation(async (path, options) => {
    if (path === '/catalog') return catalog;
    if (path === '/orders') {
      if (!acceptedOrder) {
        originalBody = options.body;
        acceptedOrder = await request(path, options);
        const refreshed = makeCatalog();
        refreshed.products = refreshed.products.filter(product => product.id !== chosen.productId);
        refreshed.settings.open = false;
        catalog = refreshed;
        throw new Error('连接中断，未收到服务器响应');
      }
      expect(options.body).toBe(originalBody);
      return acceptedOrder;
    }
    return request(path, options);
  });
  await render();
  await wrapper.get('button[aria-label="打开购物袋"]').trigger('click');
  await wrapper.findAll('.s-bag-line input[type="checkbox"]')[0].setValue(true);
  await button('继续填写预约').trigger('click');
  await wrapper.get('input[autocomplete="name"]').setValue('组件验收');
  await wrapper.get('input[name="wechat"]').setValue('fixture-contact');
  await wrapper.get('.consent-checkbox input').setValue(true);
  await button('提交预约').trigger('click');
  await flushPromises();
  expect(wrapper.find('.checkout-summary').exists()).toBe(false);
  expect(button('重试原预约').attributes('disabled')).toBeUndefined();
  await button('重试原预约').trigger('click');
  await flushPromises();
  expect(wrapper.get('.reservation-id strong').text()).toBe('SU-TEST-001');
  expect(store.state.bag.items).toEqual([unselected]);
});

it('在相册和颜色图之间切换，购物袋和预约采用所选颜色首图', async () => {
  const catalog = makeCatalog();
  const product = catalog.products[1];
  const color = '玫瑰金';
  product.gallery = ['/api/v1/media/shared-front', '/api/v1/media/shared-detail'];
  product.colors = [...product.colors, color];
  product.colorImages = { [color]: ['/api/v1/media/rose-front', '/api/v1/media/rose-detail'] };
  product.skus.push({ ...product.skus.find(sku => sku.variant === '港码 12'), id: 999, color });
  api.mockResolvedValueOnce(catalog);
  await render();

  await wrapper.get('button[aria-label="查看初光 · 经典莫桑钻戒"]').trigger('click');
  const mainImage = () => wrapper.get('.detail-image > img').attributes('src');
  expect(mainImage()).toBe(product.gallery[0]);
  await wrapper.get('button[aria-label="下一张商品图"]').trigger('click');
  expect(mainImage()).toBe(product.gallery[1]);
  await wrapper.get('button[aria-label="选择颜色玫瑰金"]').trigger('click');
  expect(mainImage()).toBe(product.colorImages[color][0]);
  await wrapper.get('button[aria-label="查看商品图 2"]').trigger('click');
  expect(mainImage()).toBe(product.colorImages[color][1]);

  await button('港码 12').trigger('click');
  await wrapper.get('.detail-title button').trigger('click');
  await wrapper.get('button[aria-label="关闭窗口"]').trigger('click');
  await wrapper.get('button[aria-label="打开购物袋"]').trigger('click');
  expect(wrapper.get('.bag-line-image img').attributes('src')).toBe(
    product.colorImages[color][0] + '?size=card'
  );
  await wrapper.get('.s-bag-line input[type=checkbox]').setValue(true);
  await button('继续填写预约').trigger('click');
  expect(wrapper.get('.checkout-summary img').attributes('src')).toBe(
    product.colorImages[color][0] + '?size=card'
  );

  await wrapper.get('button[aria-label="关闭窗口"]').trigger('click');
  await wrapper.get('button[aria-label="查看云游 · 弧形帆布包"]').trigger('click');
  expect(wrapper.get('.detail-image > img').attributes('src')).toContain('/images/');
  expect(wrapper.find('.gallery-thumbnails').exists()).toBe(false);
});

it('快速前台支持关键词搜索与价格排序', async () => {
  await render();
  await wrapper.get('.quick-search-box input').setValue('帆布包');
  expect(wrapper.findAll('.quick-product')).toHaveLength(1);
  await wrapper.get('button[aria-label="清除搜索"]').trigger('click');
  expect(wrapper.findAll('.quick-product').length).toBeGreaterThan(1);
  await button('价格↑').trigger('click');
  const prices = wrapper
    .findAll('.quick-product-bottom span:first-child')
    .map((n: any) => Number(n.text().replace(/[^\d.]/g, '')));
  expect(prices[0]).toBeLessThanOrEqual(prices[prices.length - 1]);
});
