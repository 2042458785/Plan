import { ref, computed, onMounted, onUnmounted, watch, nextTick } from 'vue';
import store from '@/store';
import { useCustomer } from '@/composables/useCustomer';
import { shopApi as api } from '@/api';
import { randomKey } from '@/utils/request';
import type { Product, Category, ShopSetting, BagLine } from '@/types/catalog';

export function useStorefront() {
  const products = ref<Product[]>([]),
    settings = ref<ShopSetting>({
      name: '素序 SUXU',
      announcement: '将日常，交给心动。',
      location: '',
      hours: '',
      open: false,
      version: 0
    }),
    loading = ref(true),
    error = ref(''),
    toast = ref('');
  const category = ref('全部商品'),
    sort = ref('curated'),
    search = ref(''),
    view = ref('home'),
    overlay = ref(''),
    variant = ref(''),
    color = ref(''),
    quantity = ref(1),
    accordion = ref('detail');
  const selectedId = ref('');
  const selected = computed(() => products.value.find(product => product.id === selectedId.value) ?? null);
  const cart = computed<BagLine[]>({
      get: () => store.state.bag.items,
      set: v => store.commit('bag/setItems', v)
    }),
    favorites = computed<string[]>({
      get: () => store.state.wishlist.ids,
      set: v => store.commit('wishlist/setIds', v)
    }),
    history = ref(load('suxu-orders-v1', [])),
    historyData = ref([]),
    current = ref(null);
  const guestProfile = load('suxu-guest-checkout-v1', null);
  const customer = ref(guestProfile?.customer || ''),
    contact = ref(guestProfile?.contact || ''),
    note = ref(''),
    pickup = ref('今日营业时间内自提'),
    busy = ref(false),
    cancelling = ref(false),
    consent = ref(false),
    service = ref('about');
  const fulfillment = ref<'pickup' | 'delivery'>('pickup'),
    address = ref(guestProfile?.address || ''),
    deliveryRate = ref(200);
  const collection = ref<HTMLElement | null>(null),
    searchInput = ref<HTMLInputElement | null>(null),
    sheet = ref<HTMLElement | null>(null);
  const checkout = ref(false),
    returnToCheckout = ref(false),
    historyLoading = ref(false),
    historyError = ref('');
  const wechatID = /^[A-Za-z][A-Za-z0-9_-]{5,19}$/;
  const pickupOptions = ['今日营业时间内自提', '明日营业时间内自提', '和店家商量时间'];
  const {
    account,
    secure: accountSecure,
    loading: accountLoading,
    authError,
    signedIn,
    request: accountRequest,
    restore: restoreAccount,
    authenticate,
    save: saveAccount,
    logout
  } = useCustomer(notify);
  let interval, toastTimer;
  let focusBefore: HTMLElement | null = null;
  let catalogRequest: Promise<void> | null = null;
  let polling = false;
  let disposed = false;
  type CheckoutField = 'customer' | 'wechat' | 'address' | 'consent';
  const checkoutError = ref<{ field: CheckoutField; message: string } | null>(null);
  function load(k, d) {
    try {
      return JSON.parse(localStorage.getItem(k)) ?? d;
    } catch {
      return d;
    }
  }
  function persist(k, v) {
    try {
      k === 'suxu-bag-v1'
        ? store.commit('bag/setItems', JSON.parse(JSON.stringify(v)))
        : k === 'suxu-favorites-v1'
        ? store.commit('wishlist/setIds', [...v])
        : localStorage.setItem(k, JSON.stringify(v));
    } catch {
      notify('浏览器存储不可用，请保留本次订单页面');
    }
  }
  const money = n => new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2 }).format(n / 100);
  const catalogCategories = ref<Category[]>([]);
  const listedProducts = computed(() => products.value.filter(product => product.available));
  const categories = computed(() => [
    '全部商品',
    ...catalogCategories.value.map(item => item.name).filter(name => name !== '全部商品')
  ]);
  const categoryInfo = computed(() => {
    const covers = new Map<string, string>();
    for (const product of listedProducts.value) {
      if (product.image && !covers.has(product.category)) covers.set(product.category, product.image);
    }
    return catalogCategories.value
      .filter(item => covers.has(item.name))
      .map(item => ({ ...item, image: covers.get(item.name) }));
  });
  const visible = computed(() => {
    let data = listedProducts.value.filter(
      p =>
        (category.value === '全部商品' || p.category === category.value) &&
        (!search.value ||
          (p.name + p.description + p.category + p.english)
            .toLowerCase()
            .includes(search.value.toLowerCase()))
    );
    if (sort.value === 'low') data.sort((a, b) => a.price - b.price);
    if (sort.value === 'high') data.sort((a, b) => b.price - a.price);
    return data;
  });
  function resolveLine(line: BagLine) {
    const product = products.value.find(item => item.id === line.productId);
    return product ? { ...line, product } : null;
  }

  const lines = computed(() => cart.value.map(resolveLine).filter(Boolean));
  type ResolvedLine = NonNullable<ReturnType<typeof resolveLine>>;
  const checkedKeys = ref(new Set<string>());
  const directLine = ref<BagLine | null>(null);

  function lineUnavailable(line: ResolvedLine) {
    const sku = line.product.skus.find(item => item.variant === line.variant && item.color === line.color);
    return !line.product.available || !sku || line.quantity > sku.stock;
  }

  const selectedLines = computed(() => lines.value.filter(line => checkedKeys.value.has(line.key)));
  const eligibleLines = computed(() => lines.value.filter(line => !lineUnavailable(line)));
  const allChecked = computed(
    () => eligibleLines.value.length > 0 && eligibleLines.value.every(line => checkedKeys.value.has(line.key))
  );
  const someChecked = computed(() => selectedLines.value.length > 0 && !allChecked.value);
  const checkoutLines = computed(() => {
    if (!directLine.value) return selectedLines.value;
    const line = resolveLine(directLine.value);
    return line ? [line] : [];
  });

  function toggleLine(line: ResolvedLine) {
    if (checkedKeys.value.has(line.key)) checkedKeys.value.delete(line.key);
    else if (!lineUnavailable(line)) checkedKeys.value.add(line.key);
  }

  function toggleAll() {
    checkedKeys.value = new Set(allChecked.value ? [] : eligibleLines.value.map(line => line.key));
  }
  const bagProducts = computed(() => new Set(lines.value.map(line => line.productId)));
  const legacySaved = computed(() =>
    listedProducts.value.filter(
      product => favorites.value.includes(product.id) && !bagProducts.value.has(product.id)
    )
  );
  const count = computed(() => lines.value.reduce((n, line) => n + line.quantity, 0));
  const checkoutTooLarge = computed(() => checkoutLines.value.length > 30);
  const checkoutCount = computed(() => checkoutLines.value.reduce((n, line) => n + line.quantity, 0));
  const subtotal = computed(() =>
    checkoutLines.value.reduce((n, line) => n + line.quantity * line.product.price, 0)
  );
  const deliveryFee = computed(() =>
    checkoutCount.value && fulfillment.value === 'delivery' ? deliveryRate.value : 0
  );
  const total = computed(() => subtotal.value + deliveryFee.value);
  const selectedSKU = computed(() =>
    selected.value?.skus?.find(s => s.variant === variant.value && s.color === color.value)
  );
  function variantStock(v: string) {
    if (!selected.value) return 0;
    if (color.value) {
      return selected.value.skus.find(s => s.variant === v && s.color === color.value)?.stock ?? 0;
    }
    return selected.value.skus.filter(s => s.variant === v).reduce((sum, s) => sum + s.stock, 0);
  }
  function colorStock(c: string) {
    if (!selected.value) return 0;
    return selected.value.skus.filter(s => s.color === c).reduce((sum, s) => sum + s.stock, 0);
  }
  watch(
    () => selectedSKU.value?.stock,
    stock => {
      quantity.value = Math.min(quantity.value, Math.max(1, Math.min(stock ?? 0, 50)));
    }
  );
  const detailInBag = computed(() =>
    variant.value && color.value
      ? lines.value.some(
          line =>
            line.productId === selectedId.value &&
            line.variant === variant.value &&
            line.color === color.value
        )
      : bagProducts.value.has(selectedId.value)
  );
  const unavailable = computed(() => checkoutLines.value.some(lineUnavailable));
  const productSections = computed(() => {
    const product = selected.value;
    if (!product) return [];
    return [
      { key: 'detail', name: '商品细节', text: product.details },
      {
        key: 'care',
        name: '材质与养护',
        text: [product.material, product.care].filter(value => value?.trim()).join('\n\n')
      },
      { key: 'delivery', name: '取货方式', text: '提交预约时可选择自提或送货上门，商家确认后安排备货。' }
    ].filter(section => section.text?.trim());
  });
  const statusLabels = {
    pending: '待商家确认',
    confirmed: '备货中',
    ready: '待自提',
    completed: '已完成',
    cancelled: '已取消'
  };
  function orderStatus(order) {
    return order.status === 'ready' && order.fulfillment === 'delivery'
      ? '待配送'
      : statusLabels[order.status];
  }
  watch(
    [fulfillment, total],
    () => {
      consent.value = false;
    },
    { flush: 'sync' }
  );
  watch(account, (active, previous) => {
    if (active && previous?.number === active.number && address.value === previous.dorm)
      address.value = active.dorm;
  });
  const year = new Date().getFullYear();
  function notify(t) {
    toast.value = t;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => (toast.value = ''), 3800);
  }

  function updateTitle() {
    document.title = settings.value.name + ' · 日常之上，自有光芒';
  }

  function refresh() {
    if (!catalogRequest) {
      catalogRequest = loadCatalog().finally(() => {
        catalogRequest = null;
      });
    }
    return catalogRequest;
  }

  async function loadCatalog() {
    const catalog = await api('/catalog');
    if (disposed) return;
    const activeCategory = catalogCategories.value.find(item => item.name === category.value);
    catalogCategories.value = catalog.categories;
    if (activeCategory)
      category.value =
        catalogCategories.value.find(item => item.id === activeCategory.id)?.name ?? '全部商品';
    products.value = catalog.products;
    const activeIDs = new Set(products.value.map(product => product.id));
    const remaining = cart.value.filter(line => activeIDs.has(line.productId));
    if (remaining.length !== cart.value.length) {
      for (const line of cart.value) if (!activeIDs.has(line.productId)) checkedKeys.value.delete(line.key);
      persist('suxu-bag-v1', remaining);
      notify('已从购物袋移除下架商品');
    }
    deliveryRate.value = catalog.deliveryFee ?? 200;
    settings.value = catalog.settings;
    if (!categories.value.includes(category.value)) category.value = '全部商品';
    if (overlay.value === 'product' && !selected.value) close();
    updateTitle();
    error.value = '';
  }

  function close() {
    if (busy.value) return;
    if (overlay.value === 'orders' && returnToCheckout.value) {
      returnToBag();
      return;
    }
    overlay.value = '';
  }
  function open(name) {
    if (name === 'bag') {
      pendingOrder.value = null;
      toast.value = '';
      checkout.value = false;
      directLine.value = null;
    }
    overlay.value = name;
  }
  function setCheckout(value: boolean) {
    if (
      busy.value ||
      (value && (!checkoutCount.value || checkoutTooLarge.value || unavailable.value || !settings.value.open))
    )
      return;
    pendingOrder.value = null;
    if (!value && directLine.value) {
      directLine.value = null;
      checkout.value = false;
      overlay.value = selected.value ? 'product' : '';
      return;
    }
    checkout.value = value;
    checkoutError.value = null;
    toast.value = '';
    consent.value = false;
    if (value) fillFromAccount();
    nextTick(() => {
      sheet.value?.scrollTo({ top: 0 });
      sheet.value?.querySelector<HTMLElement>('[data-checkout-heading]')?.focus({ preventScroll: true });
    });
  }
  function fillFromAccount() {
    if (!account.value) return;
    customer.value = account.value.name;
    if (!contact.value && wechatID.test(account.value.contact)) contact.value = account.value.contact;
    if (!address.value) address.value = account.value.dorm;
  }
  function openProduct(product: Product, line?: BagLine) {
    selectedId.value = product.id;
    variant.value = line?.variant ?? (product.options.length === 1 ? product.options[0] : '');
    color.value = line?.color ?? product.colors[0] ?? '';
    quantity.value = 1;
    accordion.value = product.details?.trim() ? 'detail' : '';
    overlay.value = 'product';
  }
  function goCollection(c = '全部商品', v = 'home') {
    category.value = c;
    view.value = v;
    search.value = '';
    close();
    nextTick(() =>
      collection.value?.scrollIntoView({
        behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth',
        block: 'start'
      })
    );
  }
  function runSearch() {
    category.value = '全部商品';
    view.value = 'home';
    close();
    nextTick(() => collection.value?.scrollIntoView({ behavior: 'smooth' }));
  }
  function home() {
    view.value = 'home';
    category.value = '全部商品';
    search.value = '';
    close();
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }
  function putInBag(product: Product, sku: Product['skus'][number], amount: number) {
    if (!product.available || !sku?.stock || !settings.value.open) {
      notify('这件商品或规格暂不可预约');
      return false;
    }
    const line = cart.value.find(
      item => item.productId === product.id && item.variant === sku.variant && item.color === sku.color
    );
    if ((line?.quantity ?? 0) + amount > Math.min(sku.stock, 50)) {
      notify('已达到当前规格的可选数量');
      return false;
    }
    const key = JSON.stringify([product.id, sku.variant, sku.color]);
    if (line) line.quantity += amount;
    else
      cart.value.push({
        key,
        productId: product.id,
        variant: sku.variant,
        color: sku.color,
        quantity: amount
      });
    checkedKeys.value.add(line ? line.key : key);
    persist('suxu-bag-v1', cart.value);
    if (favorites.value.includes(product.id))
      persist(
        'suxu-favorites-v1',
        favorites.value.filter(id => id !== product.id)
      );
    notify('已加入购物袋');
    return true;
  }

  function addToBag() {
    const product = selected.value;
    const sku = selectedSKU.value;
    if (!variant.value || !color.value) {
      notify('请先选择颜色和规格');
      return;
    }
    if (!product?.available || !settings.value.open || !sku || !sku.stock) {
      notify('所选规格暂不可预约');
      return;
    }
    putInBag(product, sku, quantity.value);
  }

  function bagHeart(product: Product) {
    const productLines = lines.value.filter(line => line.productId === product.id);
    const choosingSpecs = overlay.value === 'product' && selectedId.value === product.id;
    const hasSelection = choosingSpecs && Boolean(variant.value && color.value);
    const matching = hasSelection
      ? productLines.find(line => line.variant === variant.value && line.color === color.value)
      : productLines.length === 1
      ? productLines[0]
      : undefined;
    if (matching) {
      remove(matching);
      notify('已从购物袋移除');
      return;
    }
    if (hasSelection) {
      if (selectedSKU.value) putInBag(product, selectedSKU.value, 1);
      else notify('当前选择的颜色和规格无法购买');
      return;
    }
    if (productLines.length) {
      open('bag');
      return;
    }
    const available = product.skus.filter(option => option.stock > 0);
    if (!product.available || !available.length || !settings.value.open) {
      notify('这件商品暂不可预约');
      return;
    }
    if (!choosingSpecs && available.length === 1) {
      putInBag(product, available[0], 1);
    } else {
      if (!choosingSpecs) openProduct(product);
      notify('请选择颜色和规格后加入购物袋');
      nextTick(() =>
        sheet.value?.querySelector<HTMLElement>('.detail-information')?.scrollIntoView({ block: 'start' })
      );
    }
  }

  function buyNow() {
    const product = selected.value;
    const sku = selectedSKU.value;
    if (!variant.value || !color.value) {
      notify('请先选择颜色和规格');
      return;
    }
    if (!product?.available || !settings.value.open || !sku || quantity.value > Math.min(50, sku.stock)) {
      notify('所选规格库存不足，请调整数量或规格');
      return;
    }
    directLine.value = {
      key: JSON.stringify([product.id, sku.variant, sku.color]),
      productId: product.id,
      variant: sku.variant,
      color: sku.color,
      quantity: quantity.value
    };
    overlay.value = 'bag';
    setCheckout(true);
  }
  function changeQuantity(l, d) {
    const item = cart.value.find(v => v.key === l.key);
    if (!item) return;
    const n = item.quantity + d;
    if (n < 1) {
      remove(l);
      return;
    }
    const sum = cart.value.filter(v => v.key === l.key).reduce((s, v) => s + v.quantity, 0);
    const sku = l.product.skus.find(s => s.variant === l.variant && s.color === l.color);
    if (d > 0 && (sum >= (sku?.stock || 0) || n > 50)) {
      notify('已达到当前可选数量');
      return;
    }
    item.quantity = n;
    persist('suxu-bag-v1', cart.value);
  }
  type PendingOrder = {
    accountNumber: string;
    data: {
      items: Pick<BagLine, 'productId' | 'quantity' | 'variant' | 'color'>[];
      customer: string;
      contact: string;
      wechat: string;
      note: string;
      pickup: string;
      fulfillment?: string;
      address?: string;
      key: string;
      expectedTotal: number;
    };
    bagLines: Pick<BagLine, 'key' | 'quantity'>[];
  };
  const pendingOrder = ref<PendingOrder | null>(null);
  const canRetryOrder = computed(
    () => pendingOrder.value !== null && pendingOrder.value.accountNumber === (account.value?.number ?? '')
  );

  function remove(line: BagLine) {
    checkedKeys.value.delete(line.key);
    persist(
      'suxu-bag-v1',
      cart.value.filter(item => item.key !== line.key)
    );
  }
  function invalidCheckout(field: CheckoutField, message: string) {
    checkoutError.value = { field, message };
    const control = sheet.value?.querySelector<HTMLElement>(`[name="${field}"]`);
    control?.focus({ preventScroll: true });
    control?.scrollIntoView({ block: 'center' });
  }
  watch(customer, () => {
    if (checkoutError.value?.field === 'customer') checkoutError.value = null;
  });
  watch(contact, () => {
    if (checkoutError.value?.field === 'wechat') checkoutError.value = null;
  });
  watch([address, fulfillment], () => {
    if (checkoutError.value?.field === 'address') checkoutError.value = null;
  });
  watch(consent, checked => {
    if (checked && checkoutError.value?.field === 'consent') checkoutError.value = null;
  });

  async function submit() {
    if (busy.value) return;
    if (canRetryOrder.value && pendingOrder.value) {
      await sendOrder(pendingOrder.value);
      return;
    }
    if (checkoutTooLarge.value || unavailable.value || !settings.value.open || !checkoutLines.value.length)
      return;
    if (!customer.value.trim()) {
      invalidCheckout('customer', '请填写联系人称呼');
      return;
    }
    const delivering = fulfillment.value === 'delivery';
    if (!wechatID.test(contact.value.trim())) {
      invalidCheckout('wechat', '请输入 6–20 位微信号，以字母开头');
      return;
    }
    if (delivering && !address.value.trim()) {
      invalidCheckout('address', '请填写寝室楼栋和寝室号');
      return;
    }
    if (!consent.value) {
      invalidCheckout('consent', '请确认取货安排');
      return;
    }

    const submitted = checkoutLines.value;
    const payload = {
      items: submitted.map(({ productId, quantity, variant, color }) => ({
        productId,
        quantity,
        variant,
        color
      })),
      customer: customer.value,
      contact: contact.value.trim(),
      note: note.value,
      pickup: delivering ? '' : pickup.value,
      ...(delivering ? { fulfillment: 'delivery', address: address.value } : {})
    };
    const accountNumber = account.value?.number ?? '';
    const signature = JSON.stringify([accountNumber, payload]);
    let attempt = load('suxu-checkout-v1', null);
    if (!attempt || attempt.signature !== signature) {
      attempt = { key: randomKey(), signature };
      persist('suxu-checkout-v1', attempt);
    }
    await sendOrder({
      accountNumber,
      data: { ...payload, wechat: payload.contact, key: attempt.key, expectedTotal: total.value },
      bagLines: directLine.value ? [] : submitted.map(({ key, quantity }) => ({ key, quantity }))
    });
  }

  async function sendOrder(attempt: PendingOrder) {
    busy.value = true;
    checkoutError.value = null;
    toast.value = '';
    (document.activeElement as HTMLElement | null)?.blur();
    try {
      const order = signedIn.value
        ? await accountRequest('/orders', 'POST', attempt.data)
        : await api('/orders', { method: 'POST', body: JSON.stringify(attempt.data) });
      if (order.token) {
        history.value = [
          { id: order.id, token: order.token },
          ...history.value.filter(item => item.id !== order.id)
        ].slice(0, 40);
        persist('suxu-orders-v1', history.value);
      }
      current.value = order;
      if (attempt.bagLines.length) {
        const purchased = new Map(attempt.bagLines.map(line => [line.key, line.quantity]));
        const remaining = cart.value
          .map(line => ({ ...line, quantity: line.quantity - (purchased.get(line.key) ?? 0) }))
          .filter(line => line.quantity > 0);
        persist('suxu-bag-v1', remaining);
        for (const key of purchased.keys()) checkedKeys.value.delete(key);
      }
      pendingOrder.value = null;
      directLine.value = null;
      persist('suxu-checkout-v1', null);
      if (!signedIn.value) {
        persist('suxu-guest-checkout-v1', {
          customer: customer.value.trim(),
          contact: contact.value.trim(),
          address: address.value.trim()
        });
      }
      consent.value = false;
      note.value = '';
      open('success');
    } catch (error) {
      if (!error.status || error.status >= 500 || error.status === 408 || error.status === 429) {
        pendingOrder.value = attempt;
      } else {
        pendingOrder.value = null;
        if (error.status === 409) consent.value = false;
      }
      notify(error.message);
    } finally {
      busy.value = false;
    }
    await catalogRequest?.catch(() => {});
    if (!disposed) await refresh().catch(() => {});
  }
  function discardRetry() {
    pendingOrder.value = null;
    persist('suxu-checkout-v1', null);
    consent.value = false;
  }

  function orderToken(order) {
    return order?.token || history.value.find(item => item.id === order?.id)?.token || '';
  }

  async function getOrder(order) {
    const token = orderToken(order);
    return token
      ? api('/orders/' + order.id, { headers: { 'X-Order-Token': token } })
      : accountRequest('/orders/' + order.id);
  }

  async function cancelOrder(order) {
    if (!order || cancelling.value || order.status !== 'pending' || order.paid) return;
    cancelling.value = true;
    try {
      const token = orderToken(order);
      const updated = signedIn.value
        ? await accountRequest('/orders/' + order.id + '/cancel', 'POST', {})
        : await api('/orders/' + order.id + '/cancel', {
            method: 'POST',
            headers: token ? { 'X-Order-Token': token } : {},
            body: '{}'
          });
      current.value = updated;
      historyData.value = historyData.value.map(item => (item.id === updated.id ? updated : item));
      notify('预约已取消，库存已自动释放');
      await refresh().catch(() => {});
    } catch (error) {
      notify(error.message || '取消预约失败，请联系商家处理');
    } finally {
      cancelling.value = false;
    }
  }

  async function copyText(text: string, label = '内容') {
    if (!text) return;
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        const area = document.createElement('textarea');
        area.value = text;
        area.style.position = 'fixed';
        area.style.opacity = '0';
        document.body.appendChild(area);
        area.select();
        document.execCommand('copy');
        document.body.removeChild(area);
      }
      notify(`${label}已复制`);
    } catch {
      notify('复制失败，请长按手动复制');
    }
  }

  async function track(order) {
    try {
      current.value = await getOrder(order);
      open('success');
    } catch (error) {
      notify(error.message);
    }
  }

  let historyRequest = 0;
  async function loadOrders() {
    const requestID = ++historyRequest;
    historyData.value = [];
    historyLoading.value = true;
    historyError.value = '';
    try {
      let orders;
      if (signedIn.value) {
        orders = await accountRequest('/orders');
      } else {
        const results = await Promise.allSettled(history.value.map(getOrder));
        orders = results.filter(result => result.status === 'fulfilled').map(result => result.value);
        if (requestID === historyRequest && results.some(result => result.status === 'rejected'))
          historyError.value = '部分预约暂时无法读取';
      }
      if (requestID === historyRequest) historyData.value = orders;
    } catch (error) {
      if (requestID === historyRequest) historyError.value = error.message;
    } finally {
      if (requestID === historyRequest) historyLoading.value = false;
    }
  }

  function openOrders(fromCheckout = false) {
    returnToCheckout.value = fromCheckout === true;
    open('orders');
    void loadOrders();
  }

  function returnToBag() {
    overlay.value = 'bag';
    fillFromAccount();
    returnToCheckout.value = false;
  }

  async function signIn(register: boolean, input) {
    if (await authenticate(register, input)) {
      fillFromAccount();
      if (returnToCheckout.value) returnToBag();
    }
  }

  watch(signedIn, (active, wasActive) => {
    if (pendingOrder.value && !canRetryOrder.value) pendingOrder.value = null;
    if (wasActive && !active) {
      customer.value = '';
      contact.value = '';
      address.value = '';
      current.value = null;
    }
    consent.value = false;
    if (overlay.value === 'orders') void loadOrders();
  });
  function showService(name) {
    service.value = name;
    open('service');
  }
  const serviceContent = {
    about: {
      en: 'THE WORLD OF SUXU',
      title: '素，是本真。序，是日常。',
      text: '我们偏爱有温度的织物、恰到好处的光泽，以及值得留在身边的小物。在这里，可以浏览商家上架的商品并提交预约。'
    },
    pickup: {
      en: 'CLICK & COLLECT',
      title: '自提与送货上门',
      text: '下单时可选择自提或送货上门。自提请等商家备货后到店领取。送货上门需填写地址和联系方式，每单加收配送费，具体送达时间由商家确认。'
    },
    care: {
      en: 'CARE & KEEP',
      title: '用心佩戴，长久相伴。',
      text: '织物建议局部轻柔清洁，避免暴晒。首饰避免接触香水、清洁剂，佩戴后擦拭并独立存放。莫桑石并非天然钻石，选购时请确认戒托材质、主石参数和戒围。实际材质与售后约定由主理人确认。'
    }
  };
  function keydown(event: KeyboardEvent) {
    if (!overlay.value || !sheet.value) return;
    if (event.key === 'Escape') {
      close();
      return;
    }
    if (event.key !== 'Tab') return;
    const focusable = [
      ...sheet.value.querySelectorAll<HTMLElement>('button, a[href], input, textarea, [tabindex="0"]')
    ].filter(
      control => !control.matches(':disabled') && control.tabIndex >= 0 && control.getClientRects().length
    );
    const first = focusable[0];
    const last = focusable.at(-1);
    if (!first || !last) return;
    const active = document.activeElement;
    if (!sheet.value.contains(active) || active === (event.shiftKey ? first : last)) {
      event.preventDefault();
      (event.shiftKey ? last : first).focus();
    }
  }
  watch(overlay, async (v, old) => {
    document.body.style.overflow = v ? 'hidden' : '';
    if (v && !old) focusBefore = document.activeElement as HTMLElement;
    await nextTick();
    if (v) {
      sheet.value?.scrollTo({ top: 0 });
      sheet.value?.querySelector<HTMLElement>('button,input')?.focus({ preventScroll: true });
      if (v === 'search') searchInput.value?.focus();
    } else focusBefore?.focus?.({ preventScroll: true });
  });
  async function pollVisible() {
    if (document.hidden || disposed || polling || busy.value || (typeof navigator !== 'undefined' && navigator.onLine === false)) return;
    polling = true;
    try {
      await refresh();
      if (!disposed && current.value && overlay.value === 'success') {
        const shown = current.value;
        const updated = await getOrder(shown).catch(() => null);
        if (!disposed && updated && current.value === shown) current.value = updated;
      }
    } catch {
      if (!disposed) error.value = '连接暂时中断，正在重试…';
    } finally {
      polling = false;
    }
  }

  onMounted(async () => {
    document.addEventListener('keydown', keydown);
    document.addEventListener('visibilitychange', pollVisible);
    void restoreAccount();
    try {
      await refresh();
    } catch {
      if (!disposed) error.value = '暂时无法连接精品店，请稍后重试';
    } finally {
      if (!disposed) {
        loading.value = false;
        interval = setInterval(pollVisible, 5000);
      }
    }
  });
  onUnmounted(() => {
    disposed = true;
    clearInterval(interval);
    clearTimeout(toastTimer);
    document.removeEventListener('keydown', keydown);
    document.removeEventListener('visibilitychange', pollVisible);
    document.body.style.overflow = '';
  });
  return {
    categoryInfo,
    categories,
    visible,
    products,
    settings,
    loading,
    error,
    toast,
    category,
    sort,
    search,
    view,
    overlay,
    selected,
    variant,
    color,
    quantity,
    accordion,
    cart,
    bagProducts,
    detailInBag,
    legacySaved,
    productSections,
    history,
    historyData,
    historyLoading,
    historyError,
    current,
    account,
    accountSecure,
    accountLoading,
    authError,
    signIn,
    saveAccount,
    logout,
    checkout,
    setCheckout,
    pickupOptions,
    returnToCheckout,
    returnToBag,
    loadOrders,
    customer,
    contact,
    checkoutError,
    note,
    pickup,
    busy,
    cancelling,
    consent,
    service,
    fulfillment,
    address,
    deliveryRate,
    deliveryFee,
    orderStatus,
    collection,
    searchInput,
    sheet,
    lines,
    count,
    subtotal,
    checkoutCount,
    checkoutTooLarge,
    checkoutLines,
    directLine,
    eligibleLines,
    checkedKeys,
    canRetryOrder,
    allChecked,
    someChecked,
    lineUnavailable,
    toggleLine,
    toggleAll,
    total,
    unavailable,
    selectedSKU,
    variantStock,
    colorStock,
    statusLabels,
    year,
    serviceContent,
    money,
    close,
    open,
    openProduct,
    goCollection,
    runSearch,
    home,
    bagHeart,
    addToBag,
    buyNow,
    changeQuantity,
    remove,
    submit,
    discardRetry,
    cancelOrder,
    copyText,
    track,
    openOrders,
    showService
  };
}
