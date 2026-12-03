<script setup lang="ts">
import Icon from '@/components/Icon.vue';
import ProductGallery from '@/components/ProductGallery.vue';
import { mediaThumbnail, productImages } from '@/utils/productImages';
import CustomerAccount from '@/components/CustomerAccount.vue';
import { quickShopURL } from '@/config';
import { useStorefront } from '@/composables/useStorefront';
const {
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
  bagProducts,
  detailInBag,
  legacySaved,
  productSections,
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
} = useStorefront();
</script>
<template>
  <div class="boutique">
    <div v-if="loading" class="s-loading"><span>SUXU</span><small role="status">正在加载商品</small></div>
    <template v-else>
      <div v-if="error" class="s-connection" role="alert">{{ error }}</div>
      <div class="announcement-bar">
        <span>{{ settings.announcement }}</span
        ><button @click="showService('pickup')">自提 · 送货上门 <Icon name="chevron" :size="11" /></button>
      </div>
      <header class="s-header">
        <div class="header-left">
          <button class="icon-button menu-button" aria-label="打开系列导航" @click="open('navigation')">
            <Icon name="menu" />
          </button>
        </div>
        <a class="s-logo" href="/" @click.prevent="home" aria-label="素序 SUXU 首页"
          >SUXU<small>{{ settings.name?.split(' ')[0] || '素序' }} · 生活选物</small></a
        >
        <div class="header-actions">
          <button class="icon-button" aria-label="搜索商品" @click="open('search')">
            <Icon name="search" /></button
          ><button class="icon-button" aria-label="我的账号与预约" @click="openOrders()">
            <Icon name="user" /></button
          ><button class="icon-button bag-button" aria-label="打开购物袋" @click="open('bag')">
            <Icon name="bag" /><span v-if="count" class="bag-count">{{ count }}</span>
          </button>
        </div>
      </header>
      <nav class="s-nav" aria-label="商品系列">
        <button :class="{ active: view === 'home' && category === '全部商品' }" @click="home">首页</button
        ><button
          v-for="name in categories.slice(1)"
          :key="name"
          :class="{ active: category === name }"
          @click="goCollection(name)"
        >
          {{ name }}</button
        ><a class="s-quick-link" :href="quickShopURL">快速小程序</a>
      </nav>
      <main>
        <section
          v-if="view === 'home' && category === '全部商品' && !search"
          class="s-hero"
          aria-labelledby="store-hero-title"
        >
          <div class="hero-editorial">
            <h1 id="store-hero-title">{{ settings.name || '素序 SUXU' }}</h1>
            <p>布包、首饰和日常小物。</p>
            <button class="s-text-link hero-action" @click="goCollection()">
              浏览商品 <Icon name="arrow" :size="19" />
            </button>
          </div>
          <div class="hero-media">
            <img
              class="hero-photograph"
              src="/images/hero.jpg"
              alt="帆布包、戒指和挂件"
              fetchpriority="high"
            />
          </div>
        </section>
        <section
          v-if="view === 'home' && category === '全部商品' && !search && categoryInfo.length"
          class="s-categories s-container"
        >
          <div class="section-intro"><h2>商品分类</h2></div>
          <div class="category-grid">
            <button
              v-for="c in categoryInfo"
              :key="c.name"
              class="category-tile"
              @click="goCollection(c.name)"
            >
              <div class="category-photo">
                <img :src="mediaThumbnail(c.image)" :alt="c.name" loading="lazy" decoding="async" />
              </div>
              <div class="category-caption">
                <span>{{ c.name }}</span
                ><Icon name="arrow" :size="19" />
              </div>
            </button>
          </div>
        </section>
        <section ref="collection" class="s-collection s-container" id="collection">
          <div class="collection-heading">
            <div>
              <h2>{{ category }}</h2>
            </div>
            <span class="collection-count">{{ visible.length }} 件商品</span>
          </div>
          <div class="collection-toolbar">
            <div v-if="categories.length > 1" class="collection-tabs">
              <button
                v-for="c in categories"
                :key="c"
                :class="{ active: category === c }"
                @click="category = c"
              >
                {{ c }}
              </button>
            </div>
            <fieldset class="collection-sort">
              <legend class="s-visually-hidden">商品排序</legend>
              <label
                v-for="option in [
                  { value: 'curated', text: '精选' },
                  { value: 'low', text: '价格升序' },
                  { value: 'high', text: '价格降序' }
                ]"
                :key="option.value"
              >
                <input v-model="sort" type="radio" name="product-sort" :value="option.value" /><span>{{
                  option.text
                }}</span>
              </label>
            </fieldset>
          </div>
          <div v-if="search" class="search-context">
            “{{ search }}” 的搜索结果
            <button @click="search = ''">清除 <Icon name="close" :size="12" /></button>
          </div>
          <div class="s-product-grid">
            <article v-for="p in visible" :key="p.id" class="s-product">
              <div class="s-product-picture">
                <button class="product-open" :aria-label="'查看' + p.name" @click="openProduct(p)">
                  <img :src="mediaThumbnail(p.image)" :alt="p.name" loading="lazy" decoding="async" /><span class="quick-view"
                    >探索商品 <Icon name="arrow" :size="17"
                  /></span></button
                ><button
                  class="s-favorite"
                  :class="{ saved: bagProducts.has(p.id) }"
                  :aria-label="(bagProducts.has(p.id) ? '管理购物袋中的' : '加入购物袋 ') + p.name"
                  :aria-pressed="bagProducts.has(p.id)"
                  @click="bagHeart(p)"
                >
                  <Icon name="heart" :size="18" /></button
                ><span v-if="!p.available || p.stock < 1" class="out-of-stock">暂时售罄</span>
              </div>
              <div class="s-product-info">
                <span class="product-english">{{ p.english }}</span
                ><button @click="openProduct(p)">
                  <h3>{{ p.name }}</h3>
                </button>
                <p>{{ p.description }}</p>
                <div class="s-product-price">
                  <span>¥ {{ money(p.price) }}</span
                  ><span class="product-color-count">{{ p.colors?.length || 1 }} 色可选</span>
                </div>
              </div>
            </article>
          </div>
          <div v-if="!visible.length" class="s-empty">
            <Icon name="search" :size="32" />
            <h3>没有找到商品</h3>
            <p>试试其他关键词或分类。</p>
            <button class="s-outline" @click="goCollection()">
              探索全部商品 <Icon name="arrow" :size="16" />
            </button>
          </div>
          <div class="collection-end">
            <button @click="showService('pickup')">预约选购说明 <Icon name="arrow" :size="15" /></button>
          </div>
        </section>
        <template v-if="view === 'home' && category === '全部商品' && !search">
          <section v-if="products.length && categories.includes('莫桑钻戒')" class="s-story s-container">
            <div class="story-image"><img src="/images/ring.jpg" alt="六爪莫桑石戒指" loading="lazy" /></div>
            <div class="story-copy">
              <h2>莫桑钻戒</h2>
              <p>查看款式、戒围和库存。</p>
              <button class="s-text-link" @click="goCollection('莫桑钻戒')">
                浏览戒指 <Icon name="arrow" :size="18" />
              </button>
            </div>
          </section>
        </template>
        <section class="s-services">
          <button @click="showService('pickup')">
            <Icon name="bag" :size="25" /><span>取货方式<small>自提或送货上门</small></span></button
          ><button @click="showService('care')">
            <Icon name="diamond" :size="25" /><span>材质与养护<small>清洁与保养说明</small></span>
          </button>
        </section>
      </main>
      <footer class="s-footer">
        <div class="footer-upper">
          <div class="footer-brand"><span>SUXU</span><small>素序 · 生活选物</small></div>
          <div class="footer-column">
            <h3>商品与店铺</h3>
            <button @click="showService('about')">关于素序</button
            ><button v-for="name in categories.slice(1)" :key="name" @click="goCollection(name)">
              {{ name }}系列</button
            ><a class="s-quick-link" :href="quickShopURL">快速小程序</a>
          </div>
          <div class="footer-column">
            <h3>客户关怀</h3>
            <button @click="openOrders()">我的账号与预约</button
            ><button @click="showService('care')">养护与售后</button>
          </div>
          <div class="footer-column footer-visit">
            <h3>相见于素序</h3>
            <span>{{ settings.location }}</span
            ><span>{{ settings.hours }}</span
            ><button @click="showService('pickup')">查看取货方式 <Icon name="arrow" :size="15" /></button
            ><span class="store-open"
              ><i :class="{ closed: !settings.open }"></i>{{ settings.open ? '接受预约' : '暂停预约' }}</span
            >
          </div>
        </div>
        <div class="footer-bottom">
          <span>© {{ year }} SUXU. ALL RIGHTS RESERVED.</span>
        </div>
      </footer>
      <nav class="mobile-bottom-nav" aria-label="快捷导航">
        <button :class="{ active: !overlay && view === 'home' && category === '全部商品' }" @click="home">
          <Icon name="diamond" :size="19" /><span>首页</span></button
        ><button :class="{ active: !overlay && category !== '全部商品' }" @click="goCollection()">
          <Icon name="menu" :size="19" /><span>系列</span></button
        ><button :class="{ active: overlay === 'orders' }" @click="openOrders()">
          <Icon name="user" :size="19" /><span>我的</span></button
        ><button :class="{ active: overlay === 'bag' }" @click="open('bag')">
          <span class="mobile-bag-icon"
            ><Icon name="bag" :size="19" /><i v-if="count">{{ count }}</i></span
          ><span>购物袋</span>
        </button>
      </nav>
    </template>
    <Transition name="veil"
      ><div
        v-if="overlay"
        class="s-overlay"
        :class="{ 'product-overlay': overlay === 'product' }"
        @click.self="close"
      >
        <section
          ref="sheet"
          class="s-sheet"
          :class="{
            's-product-sheet': overlay === 'product',
            's-center-sheet': ['service', 'success'].includes(overlay)
          }"
          role="dialog"
          aria-modal="true"
          :aria-label="
            {
              product: '商品详情',
              bag: checkout ? '填写预约' : '购物袋',
              search: '搜索商品',
              orders: '我的账号与预约',
              success: '预约详情',
              service: '客户服务',
              navigation: '系列导航'
            }[overlay]
          "
        >
          <button class="sheet-close icon-button" aria-label="关闭窗口" @click="close">
            <Icon name="close" :size="22" />
          </button>
          <template v-if="overlay === 'product' && selected"
            ><ProductGallery
              :key="JSON.stringify([selected.id, color])"
              :images="productImages(selected, color)"
              :name="selected.name"
            />
            <div class="detail-information">
              <span class="s-eyebrow">{{ selected.category }} / {{ selected.english }}</span>
              <div class="detail-title">
                <h2>{{ selected.name }}</h2>
                <button
                  class="icon-button"
                  :class="{ saved: detailInBag }"
                  :aria-label="(detailInBag ? '管理购物袋中的' : '加入购物袋 ') + selected.name"
                  :aria-pressed="detailInBag"
                  @click="bagHeart(selected)"
                >
                  <Icon name="heart" />
                </button>
              </div>
              <p class="detail-description">{{ selected.description }}</p>
              <strong class="detail-price">¥ {{ money(selected.price) }}</strong>
              <div class="detail-color">
                <span
                  >颜色 <b>{{ color || '请选择' }}</b></span
                >
                <div class="color-options">
                  <button
                    v-for="c in selected.colors"
                    :key="c"
                    :class="{ selected: color === c, 'is-soldout': colorStock(c) < 1 }"
                    @click="color = c"
                    :aria-label="'选择颜色' + c"
                    :aria-pressed="color === c"
                  >
                    <i
                      :style="{
                        background:
                          {
                            奶油白: '#e6dfcf',
                            燕麦色: '#cbb89a',
                            墨黑: '#282824',
                            银白色: 'linear-gradient(135deg,#fff,#a5a5a5,#fff)',
                            香槟金: 'linear-gradient(135deg,#e0c99e,#b99a62,#e8d7ad)',
                            象牙白: '#f1eadb',
                            苔绿: '#6f7d5b'
                          }[c] || '#c2b69f'
                      }"
                    ></i
                    ><span>{{ c }}</span>
                  </button>
                </div>
              </div>
              <div class="size-heading">
                <span
                  >尺寸 / 规格 <b v-if="variant">{{ variant }}</b></span
                >
              </div>
              <div class="variant-options">
                <button
                  v-for="v in selected.options"
                  :key="v"
                  :class="{ selected: variant === v, 'is-soldout': variantStock(v) < 1 }"
                  :aria-pressed="variant === v"
                  @click="variant = v"
                >
                  {{ v }}
                </button>
              </div>
              <div class="detail-quantity">
                <span>数量</span>
                <div class="s-stepper">
                  <button :disabled="quantity <= 1" aria-label="减少购买数量" @click="quantity--">
                    <Icon name="minus" :size="14" /></button
                  ><span>{{ quantity }}</span
                  ><button
                    :disabled="quantity >= Math.min(selectedSKU?.stock || 0, 50)"
                    aria-label="增加购买数量"
                    @click="quantity++"
                  >
                    <Icon name="plus" :size="14" />
                  </button>
                </div>
                <small :class="{ 'stock-urgent': selectedSKU?.stock > 0 && selectedSKU.stock <= 3 }">{{
                  !variant
                    ? '请选择规格'
                    : selectedSKU?.stock > 3
                    ? '可预约'
                    : selectedSKU?.stock > 0
                    ? `仅剩 ${selectedSKU.stock} 件`
                    : '此规格暂时售罄'
                }}</small>
              </div>
              <div class="detail-cta-group">
                <button
                  type="button"
                  class="s-outline detail-bag"
                  :disabled="
                    !selected.available || !selected.stock || (variant && !selectedSKU?.stock) || !settings.open
                  "
                  @click="addToBag"
                >
                  <Icon name="bag" :size="17" />加入购物袋
                </button>
                <button
                  class="s-primary detail-add"
                  :disabled="
                    !selected.available || !selected.stock || (variant && !selectedSKU?.stock) || !settings.open
                  "
                  @click="buyNow"
                >
                  {{
                    !selected.available || !selected.stock
                      ? '暂时售罄'
                      : !settings.open
                      ? '暂停预约'
                      : '立即购买'
                  }}
                  <Icon name="arrow" :size="19" />
                </button>
              </div>
              <p class="detail-assurance"><Icon name="check" :size="13" />支持自提和送货上门</p>
              <div class="detail-accordions">
                <div v-for="section in productSections" :key="section.key">
                  <button
                    type="button"
                    :aria-expanded="accordion === section.key"
                    @click="accordion = accordion === section.key ? '' : section.key"
                  >
                    {{ section.name }}<Icon :name="accordion === section.key ? 'minus' : 'plus'" :size="15" />
                  </button>
                  <p v-if="accordion === section.key">{{ section.text }}</p>
                </div>
              </div>
            </div></template
          >
          <template v-else-if="overlay === 'bag'">
            <div class="sheet-heading">
              <h2 data-checkout-heading tabindex="-1">
                {{ checkout ? '填写预约' : '我的购物袋' }} <span v-if="!checkout">({{ count }})</span>
              </h2>
              <p v-if="checkout">提交后由商家确认，取货时付款。</p>
            </div>
            <template v-if="count || checkout">
              <div v-if="!checkout" class="bag-scroll">
                <div
                  v-for="l in lines"
                  :key="l.key"
                  class="s-bag-line"
                  :class="{ 'is-checked': checkedKeys.has(l.key) }"
                >
                  <label class="bag-check">
                    <input
                      type="checkbox"
                      :checked="checkedKeys.has(l.key)"
                      :disabled="lineUnavailable(l) && !checkedKeys.has(l.key)"
                      :aria-label="'选择 ' + l.product.name + ' · ' + l.variant + ' · ' + l.color"
                      @change="toggleLine(l)"
                    />
                    <span aria-hidden="true"></span>
                  </label>
                  <button class="bag-line-image" @click="openProduct(l.product, l)">
                    <img
                      :src="mediaThumbnail(productImages(l.product, l.color)[0] || l.product.image)"
                      :alt="l.product.name"
                      loading="lazy"
                      decoding="async"
                    />
                  </button>
                  <div class="bag-line-description">
                    <small v-if="l.product.english">{{ l.product.english }}</small>
                    <h3>{{ l.product.name }}</h3>
                    <p>{{ l.color }} · {{ l.variant }}</p>
                    <strong>¥ {{ money(l.product.price) }}</strong>
                    <div class="bag-line-actions">
                      <div class="s-stepper">
                        <button :aria-label="'减少' + l.product.name" @click="changeQuantity(l, -1)">
                          <Icon name="minus" :size="13" />
                        </button>
                        <span>{{ l.quantity }}</span>
                        <button :aria-label="'增加' + l.product.name" @click="changeQuantity(l, 1)">
                          <Icon name="plus" :size="13" />
                        </button>
                      </div>
                      <button class="remove-line" @click="remove(l)">移除</button>
                    </div>
                    <span v-if="lineUnavailable(l)" class="s-danger"
                      >所选规格库存不足，请调整数量或移除。</span
                    >
                  </div>
                </div>
              </div>
              <div v-else class="bag-scroll checkout-information">
                <button class="checkout-back" type="button" :disabled="busy" @click="setCheckout(false)">
                  ← {{ directLine ? '返回商品' : '返回购物袋' }}
                </button>
                <ul v-if="checkoutLines.length" class="checkout-summary" aria-label="本次预约商品">
                  <li v-for="line in checkoutLines" :key="line.key">
                    <img
                      :src="mediaThumbnail(productImages(line.product, line.color)[0] || line.product.image)"
                      alt=""
                      loading="lazy"
                      decoding="async"
                    />
                    <span
                      >{{ line.product.name
                      }}<small>{{ line.variant }} · {{ line.color }} × {{ line.quantity }}</small></span
                    >
                    <strong>¥ {{ money(line.quantity * line.product.price) }}</strong>
                  </li>
                </ul>
                <p v-else-if="!canRetryOrder" class="s-danger" role="status">
                  所选商品已下架，请返回重新选择。
                </p>
                <fieldset class="checkout-form-fields" :disabled="busy || canRetryOrder">
                  <div v-if="account" class="checkout-account">
                    <div>
                      <strong>{{ account.name }}</strong
                      ><span>{{ account.number }}</span>
                    </div>
                    <button type="button" :disabled="busy" @click="openOrders(true)">编辑资料</button>
                  </div>
                  <button
                    v-else-if="accountSecure"
                    class="checkout-back"
                    type="button"
                    :disabled="busy"
                    @click="openOrders(true)"
                  >
                    登录后自动填写顾客资料
                  </button>
                  <div class="checkout-fields" :class="{ 'checkout-fields-single': account }">
                    <label v-if="!account"
                      >联系人称呼 <span>*</span
                      ><input
                        v-model="customer"
                        name="customer"
                        maxlength="30"
                        placeholder="请填写称呼"
                        autocomplete="name"
                        aria-required="true"
                        :aria-invalid="checkoutError?.field === 'customer'"
                        :aria-describedby="
                          checkoutError?.field === 'customer' ? 'checkout-customer-error' : undefined
                        "
                      />
                      <small
                        v-if="checkoutError?.field === 'customer'"
                        id="checkout-customer-error"
                        class="checkout-field-error"
                        role="alert"
                        >{{ checkoutError.message }}</small
                      >
                    </label>
                    <label
                      >微信号 <span>*</span>
                      <input
                        v-model.trim="contact"
                        name="wechat"
                        maxlength="20"
                        placeholder="请输入微信号"
                        autocomplete="off"
                        autocapitalize="none"
                        spellcheck="false"
                        aria-required="true"
                        :aria-invalid="checkoutError?.field === 'wechat'"
                        :aria-describedby="
                          checkoutError?.field === 'wechat'
                            ? 'checkout-wechat-error checkout-wechat-hint'
                            : 'checkout-wechat-hint'
                        "
                      />
                      <small
                        v-if="checkoutError?.field === 'wechat'"
                        id="checkout-wechat-error"
                        class="checkout-field-error"
                        role="alert"
                        >{{ checkoutError.message }}</small
                      >
                      <small id="checkout-wechat-hint" class="checkout-wechat-hint"
                        >提交预约后，请留意并通过商家的微信好友申请，以便确认取货。</small
                      >
                    </label>
                  </div>
                  <fieldset class="fulfillment-options">
                    <legend>取货方式</legend>
                    <label
                      ><input v-model="fulfillment" type="radio" name="fulfillment" value="pickup" /><span
                        >自提</span
                      ></label
                    >
                    <label
                      ><input v-model="fulfillment" type="radio" name="fulfillment" value="delivery" /><span
                        >送货上门
                        <small>{{ deliveryRate ? '+¥ ' + money(deliveryRate) : '免配送费' }}</small></span
                      ></label
                    >
                  </fieldset>
                  <fieldset v-if="fulfillment === 'pickup'" class="pickup-options">
                    <legend>自提时间</legend>
                    <label v-for="option in pickupOptions" :key="option">
                      <input v-model="pickup" name="pickup-time" type="radio" :value="option" />
                      <span>{{ option }}</span>
                    </label>
                  </fieldset>
                  <label v-else
                    >配送地址 <span>*</span>
                    <input
                      v-model="address"
                      name="address"
                      maxlength="100"
                      placeholder="例如 3 栋 508 寝室"
                      autocomplete="street-address"
                      aria-required="true"
                      :aria-invalid="checkoutError?.field === 'address'"
                      :aria-describedby="
                        checkoutError?.field === 'address' ? 'checkout-address-error' : undefined
                      "
                    />
                    <small
                      v-if="checkoutError?.field === 'address'"
                      id="checkout-address-error"
                      class="checkout-field-error"
                      role="alert"
                      >{{ checkoutError.message }}</small
                    >
                  </label>
                  <label
                    >给主理人留言 <small>选填</small
                    ><textarea
                      v-model="note"
                      maxlength="180"
                      rows="2"
                      placeholder="尺寸咨询或其他需求"
                    ></textarea>
                  </label>
                </fieldset>
              </div>
            </template>
            <div v-else class="s-empty bag-empty">
              <Icon name="bag" :size="37" />
              <h3>购物袋是空的</h3>
              <button class="s-outline" @click="goCollection()">
                浏览商品 <Icon name="arrow" :size="17" />
              </button>
            </div>
            <section v-if="!checkout && legacySaved.length" class="legacy-saved">
              <h3>之前收藏的商品</h3>
              <button v-for="p in legacySaved" :key="p.id" type="button" @click="openProduct(p)">
                <img :src="p.image" :alt="p.name" /><span
                  >{{ p.name }}<small>选好规格后点爱心加入购物袋</small></span
                ><Icon name="arrow" :size="16" />
              </button>
            </section>
            <div
              v-if="count || checkout"
              class="bag-checkout"
              :class="{ 'is-checkout': checkout }"
              v-loading="busy"
              element-loading-background="rgba(255,254,250,0.8)"
            >
              <div v-if="checkout && deliveryFee" class="bag-subtotal delivery-fee">
                <span>配送费</span><span>¥ {{ money(deliveryFee) }}</span>
              </div>
              <div class="bag-subtotal" :class="{ 'with-bag-select': !checkout }">
                <label v-if="!checkout" class="bag-check bag-check-all">
                  <input
                    type="checkbox"
                    :checked="allChecked"
                    :indeterminate.prop="someChecked"
                    :disabled="!eligibleLines.length"
                    @change="toggleAll"
                  />
                  <span aria-hidden="true"></span>全选
                </label>
                <span aria-live="polite"
                  >{{ checkout ? '合计' : '已选小计' }} <small>{{ checkoutCount }} 件商品</small></span
                >
                <strong>¥ {{ money(checkout ? total : subtotal) }}</strong>
              </div>
              <template v-if="checkout">
                <div v-if="canRetryOrder" class="checkout-retry" role="status">
                  <span>上次提交未收到确认，可以用原信息重试。</span>
                  <button type="button" class="retry-discard" :disabled="busy" @click="discardRetry">
                    修改信息重新填写
                  </button>
                </div>
                <label v-else class="consent-checkbox"
                  ><input
                    v-model="consent"
                    name="consent"
                    type="checkbox"
                    :aria-describedby="
                      checkoutError?.field === 'consent' ? 'checkout-consent-error' : undefined
                    "
                  /><span>{{
                    fulfillment === 'delivery' ? '我已确认配送地址和费用。' : '我已确认自提安排。'
                  }}</span></label
                >
                <p
                  v-if="checkoutError?.field === 'consent'"
                  id="checkout-consent-error"
                  class="checkout-field-error"
                  role="alert"
                >
                  {{ checkoutError.message }}
                </p>
                <button
                  class="s-primary"
                  :disabled="
                    busy ||
                    (!canRetryOrder && (unavailable || !settings.open || !checkoutCount || checkoutTooLarge))
                  "
                  @click="submit"
                >
                  {{
                    busy
                      ? '正在提交预约…'
                      : canRetryOrder
                      ? '重试原预约'
                      : !settings.open
                      ? '店铺暂停预约'
                      : unavailable || !checkoutCount
                      ? '请重新选择可购商品'
                      : '提交预约'
                  }}
                  <Icon name="arrow" :size="18" />
                </button>
                <small class="no-charge-note">提交预约不会在线扣款</small>
              </template>
              <button
                v-else
                class="s-primary"
                :disabled="unavailable || !settings.open || !checkoutCount || checkoutTooLarge"
                @click="setCheckout(true)"
              >
                {{
                  !settings.open
                    ? '店铺暂停预约'
                    : checkoutTooLarge
                    ? '单次最多结算 30 个规格'
                    : unavailable
                    ? '请调整所选商品'
                    : !checkoutCount
                    ? '请勾选商品'
                    : '继续填写预约'
                }}
                <Icon name="arrow" :size="18" />
              </button>
            </div>
          </template>
          <template v-else-if="overlay === 'search'"
            ><div class="sheet-heading"><h2>搜索商品</h2></div>
            <form class="s-search-form" @submit.prevent="runSearch">
              <Icon name="search" :size="21" /><input
                ref="searchInput"
                v-model="search"
                placeholder="搜索商品名称"
                aria-label="搜索商品"
              /><button type="submit" aria-label="查看搜索结果"><Icon name="arrow" /></button>
            </form>
            <div v-if="categories.length > 1" class="search-suggestions">
              <span>商品分类</span
              ><button v-for="name in categories.slice(1)" :key="name" @click="goCollection(name)">
                <span>{{ name }}</span
                ><Icon name="arrow" :size="18" />
              </button></div
          ></template>
          <template v-else-if="overlay === 'navigation'"
            ><div class="sheet-heading"><h2>探索素序</h2></div>
            <div class="navigation-links">
              <button @click="home">首页 <Icon name="arrow" /></button
              ><button v-for="name in categories.slice(1)" :key="name" @click="goCollection(name)">
                {{ name }}<Icon name="arrow" /></button
              ><a class="s-quick-link" :href="quickShopURL">快速小程序</a>
            </div>
            <div class="navigation-bottom">{{ settings.location }}<br />{{ settings.hours }}</div></template
          >
          <template v-else-if="overlay === 'orders'">
            <div class="sheet-heading">
              <h2>我的账号与预约</h2>
              <button v-if="returnToCheckout" class="checkout-back" type="button" @click="returnToBag">
                ← 返回预约
              </button>
            </div>
            <CustomerAccount
              :account="account"
              :secure="accountSecure"
              :loading="accountLoading"
              :error="authError"
              @authenticate="signIn"
              @save="saveAccount"
              @logout="logout"
            />
            <section class="account-orders" aria-label="我的预约">
              <h3>{{ account ? '我的预约' : '本机预约' }}</h3>
              <p v-if="historyLoading">正在读取预约…</p>
              <div v-else-if="historyError" role="alert">
                <p class="s-danger">{{ historyError }}</p>
                <button class="s-outline" @click="loadOrders">重试</button>
              </div>
              <p v-if="!historyLoading && !historyError && !historyData.length">暂无预约。</p>
              <div v-if="historyData.length" class="customer-order-list">
                <button v-for="o in historyData" :key="o.id" @click="track(o)">
                  <div class="customer-order-heading">
                    <span>{{ o.number }}</span
                    ><b :class="o.status">{{ orderStatus(o) }}</b>
                  </div>
                  <div class="customer-order-images">
                    <img v-for="(i, n) in o.items.slice(0, 3)" :key="n" :src="i.image" :alt="i.name" />
                  </div>
                  <span class="customer-order-foot"
                    >{{ new Date(o.createdAt).toLocaleDateString('zh-CN')
                    }}<strong>¥ {{ money(o.total) }} <Icon name="chevron" :size="15" /></strong
                  ></span>
                </button>
              </div>
            </section>
          </template>
          <template v-else-if="overlay === 'success' && current"
            ><div class="success-symbol">
              <Icon :name="current.status === 'cancelled' ? 'close' : 'check'" :size="26" />
            </div>
            <h2 class="success-title">
              {{
                current.status === 'ready'
                  ? '商品已备妥'
                  : current.status === 'completed'
                  ? '预约已完成'
                  : current.status === 'cancelled'
                  ? '预约已取消'
                  : '预约已提交'
              }}
            </h2>
            <p class="success-subtitle">
              {{ orderStatus(current) }} ·
              {{
                current.paid ? '已确认收款' : current.fulfillment === 'delivery' ? '待线下付款' : '到店付款'
              }}
            </p>
            <div class="reservation-id">
              <span>预约号</span>
              <div class="reservation-id-row">
                <strong>{{ current.number }}</strong>
                <button
                  type="button"
                  class="copy-number-btn"
                  @click="copyText(current.number, '预约号')"
                >
                  复制预约号
                </button>
              </div>
              <small v-if="current.customerNumber">顾客编号 {{ current.customerNumber }}</small>
            </div>
            <div v-if="current.status !== 'cancelled'" class="reservation-steps">
              <span
                v-for="(s, i) in ['pending', 'confirmed', 'ready', 'completed']"
                :key="s"
                :class="{ done: ['pending', 'confirmed', 'ready', 'completed'].indexOf(current.status) >= i }"
                ><i>{{ i + 1 }}</i
                >{{
                  [
                    '预约提交',
                    '确认备货',
                    current.fulfillment === 'delivery' ? '送货上门' : '到店自提',
                    '完成'
                  ][i]
                }}</span
              >
            </div>
            <div class="success-items">
              <div v-for="(i, n) in current.items" :key="n">
                <img :src="i.image" :alt="i.name" />
                <div>
                  <h3>{{ i.name }}</h3>
                  <p>{{ i.color }} · {{ i.variant }} × {{ i.quantity }}</p>
                </div>
                <span>¥ {{ money(i.price * i.quantity) }}</span>
              </div>
            </div>
            <div v-if="current.deliveryFee" class="success-total delivery-fee">
              <span>配送费</span><span>¥ {{ money(current.deliveryFee) }}</span>
            </div>
            <div class="success-total">
              <span>合计</span><strong>¥ {{ money(current.total) }}</strong>
            </div>
            <div class="pickup-info">
              <Icon name="pin" :size="17" />
              <div v-if="current.fulfillment === 'delivery'">
                <strong>送货上门</strong>
                <p>{{ current.address }}</p>
              </div>
              <div v-else>
                <strong>{{ settings.location || '自提' }}</strong>
                <p>{{ [settings.hours, current.pickup].filter(Boolean).join(' · ') }}</p>
              </div>
            </div>
            <p v-if="current.note" class="reservation-note">留言：{{ current.note }}</p>
            <div class="success-actions">
              <button class="s-primary" @click="close">继续浏览 <Icon name="arrow" :size="18" /></button>
              <div class="success-secondary-actions">
                <button type="button" class="s-outline" @click="openOrders()">查看我的预约</button>
                <button
                  v-if="current.status === 'pending' && !current.paid"
                  type="button"
                  class="s-outline s-cancel-btn"
                  :disabled="cancelling"
                  @click="cancelOrder(current)"
                >
                  {{ cancelling ? '正在取消…' : '取消预约' }}
                </button>
              </div>
            </div></template
          >
          <template v-else-if="overlay === 'service'"
            ><div class="service-illustration">
              <Icon
                :name="service === 'pickup' ? 'bag' : service === 'care' ? 'diamond' : 'leaf'"
                :size="42"
              />
            </div>
            <h2 class="service-title">{{ serviceContent[service].title }}</h2>
            <p class="service-body">{{ serviceContent[service].text }}</p>
            <div class="service-location">
              <Icon name="pin" :size="17" /><span
                >{{ settings.location }}<small>{{ settings.hours }}</small></span
              >
            </div>
            <button class="s-outline" @click="close">回到我的心选 <Icon name="arrow" :size="17" /></button
          ></template>
        </section></div
    ></Transition>
    <Transition name="toast"
      ><div v-if="toast" class="s-toast" role="status">
        <Icon name="check" :size="16" />{{ toast }}
      </div></Transition
    >
  </div>
</template>
